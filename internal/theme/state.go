package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
)

func writeFileAtomic(path string, data []byte) error {
	return atomicfile.Write(path, data, 0o600)
}

// CurrentID returns the active theme ID from state.json, else default_theme
// from theme.json (a fresh install or a new machine), else the first usable theme.
func (s *Service) CurrentID() (string, error) {
	all, err := s.loadAllRaw()
	if err != nil {
		return "", err
	}
	return s.currentID(all)
}

func (s *Service) currentID(all rawThemes) (string, error) {
	ids := all.ids()
	if len(ids) == 0 {
		return "", fmt.Errorf("%w: no themes available", ErrNotFound)
	}
	// A selected theme whose file broke stays selected: moving to another
	// theme because of a typo would lose the user's choice.
	if st := s.LoadState(); st.Theme != "" && slices.Contains(ids, st.Theme) {
		return st.Theme, nil
	}
	if def := s.LoadSettings().DefaultTheme; def != "" && slices.Contains(ids, def) {
		return def, nil
	}
	if i := slices.IndexFunc(ids, all.usable); i >= 0 {
		return ids[i], nil
	}
	return ids[0], nil
}

// ResolveTargetID expands "next", "prev", empty string (current), or an explicit theme ID.
func (s *Service) ResolveTargetID(target string) (string, error) {
	all, err := s.loadAllRaw()
	if err != nil {
		return "", err
	}
	cur, err := s.currentID(all)
	if err != nil {
		return "", err
	}
	switch target {
	case "":
		return cur, nil
	case "next":
		return stepUsable(all, cur, 1), nil
	case "prev":
		return stepUsable(all, cur, -1), nil
	}
	if err := all.broken[target]; err != nil {
		return "", err
	}
	if _, ok := all.themes[target]; !ok {
		return "", fmt.Errorf("%w: %q", ErrNotFound, target)
	}
	return target, nil
}

// stepUsable walks from cur to the nearest theme that can be applied. Stopping
// at a broken one would leave next and prev stuck in front of it.
func stepUsable(all rawThemes, cur string, step int) string {
	ids := all.ids()
	idx := slices.Index(ids, cur)
	for i := 1; i < len(ids); i++ {
		next := ids[(idx+step*i+len(ids)*i)%len(ids)]
		if all.usable(next) {
			return next
		}
	}
	return cur
}

// LoadSettings reads theme.json; a missing or broken file means no settings,
// because a typo in a settings file must not keep the desktop from starting.
func (s *Service) LoadSettings() Settings {
	if s.deps.SettingsFile == "" {
		return Settings{}
	}
	raw, err := os.ReadFile(filepath.Clean(s.deps.SettingsFile))
	if err != nil {
		return Settings{}
	}
	var st Settings
	if err := json.Unmarshal(raw, &st); err != nil {
		return Settings{}
	}
	return st
}

// LoadState reads state.json (returns an empty State without error when missing).
func (s *Service) LoadState() State {
	if s.deps.StateFile == "" {
		return State{}
	}
	raw, err := os.ReadFile(filepath.Clean(s.deps.StateFile))
	if err != nil {
		return State{}
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}
	}
	return st
}

// SaveState atomically writes state.json.
func (s *Service) SaveState(st State) error {
	if s.deps.StateFile == "" {
		return nil
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	return writeFileAtomic(s.deps.StateFile, append(raw, '\n'))
}
