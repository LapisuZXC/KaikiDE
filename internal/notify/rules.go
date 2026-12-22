package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrBadRule is a rule in notifications.json kaikid cannot follow.
var ErrBadRule = errors.New("bad notification rule")

// Rule is what the user chose for one app. Critical notifications break
// through every rule, as they break through Do Not Disturb.
type Rule struct {
	// Mute sends the app's notifications to the hub already read: no popup,
	// no sound, no count on the bell, and none on disk.
	Mute bool
	// Popup false keeps them off the screen but on the bell.
	Popup bool
	// Sound is a sound theme name (message-new-instant) or an absolute path,
	// played for each new notification; empty is silence.
	Sound string
}

// DefaultRule is an app without a rule.
func DefaultRule() Rule { return Rule{Popup: true} }

// ruleWire is the file form: "popup" is left out when true, so a hand-written
// rule says only what differs.
type ruleWire struct {
	Mute  bool   `json:"mute,omitempty"`
	Popup *bool  `json:"popup,omitempty"`
	Sound string `json:"sound,omitempty"`
}

// MarshalJSON writes the file form.
func (r Rule) MarshalJSON() ([]byte, error) {
	w := ruleWire{Mute: r.Mute, Sound: r.Sound}
	if !r.Popup {
		w.Popup = &r.Popup
	}
	return json.Marshal(w)
}

// UnmarshalJSON reads the file form.
func (r *Rule) UnmarshalJSON(raw []byte) error {
	var w ruleWire
	if err := json.Unmarshal(raw, &w); err != nil {
		return err
	}
	*r = Rule{Mute: w.Mute, Popup: w.Popup == nil || *w.Popup, Sound: w.Sound}
	return nil
}

// Rules maps an app key (lowercase desktop entry, else app name) to its rule.
type Rules map[string]Rule

var soundName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ValidSound reports whether s is a sound kaikid can play: empty, a theme
// name, or an absolute path.
func ValidSound(s string) bool {
	if s == "" || soundName.MatchString(s) {
		return true
	}
	return filepath.IsAbs(s) && filepath.Clean(s) == s
}

// ParseRules reads the "rules" key of notifications.json; nothing there is no
// rules.
func ParseRules(raw json.RawMessage) (Rules, error) {
	rules := Rules{}
	if len(raw) == 0 || string(raw) == "null" {
		return rules, nil
	}
	var in map[string]Rule
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadRule, err)
	}
	for app, r := range in {
		key := strings.ToLower(strings.TrimSpace(app))
		if key == "" {
			return nil, fmt.Errorf("%w: a rule without an app", ErrBadRule)
		}
		if !ValidSound(r.Sound) {
			return nil, fmt.Errorf("%w: %s: sound %q is neither a sound name nor an absolute path", ErrBadRule, key, r.Sound)
		}
		rules[key] = r
	}
	return rules, nil
}

// SetRules replaces the rules; they apply to notifications from now on.
func (s *Store) SetRules(rules Rules) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules = maps.Clone(rules)
}

// ruleFor returns the app's rule; the caller holds the lock.
func (s *Store) ruleFor(app string) Rule {
	if r, ok := s.rules[app]; ok {
		return r
	}
	return DefaultRule()
}
