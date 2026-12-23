package calendar

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ErrInvalidSetting is a settings change the caller got wrong: a value out of
// range, a key that cannot be reset, or nothing to change.
var ErrInvalidSetting = errors.New("invalid calendar setting")

const (
	defaultReminderLeadMin = 10
	// A lead of 0 switches the early reminder off; the one at the start stays.
	minReminderLeadMin = 0
	maxReminderLeadMin = 120
)

// Range is what a number setting accepts and what it is when unset.
type Range struct {
	Min     int `json:"min"`
	Max     int `json:"max"`
	Default int `json:"default"`
}

// SettingsStatus is what a settings surface shows for the calendar: the values
// in effect, and the range of every number it can change, the pomodoro lengths
// included (their values are part of the pomodoro state).
type SettingsStatus struct {
	// Source is the "source" setting, which can name Obsidian while the notes
	// are in Local: when the vault that was picked is gone.
	Source          string           `json:"source"`
	ReminderLeadMin int              `json:"reminder_lead_min"`
	Ranges          map[string]Range `json:"ranges"`
}

// SettingsPatch changes the settings this file owns besides the source, which
// SetActiveVault writes. A nil field stays as it is.
type SettingsPatch struct {
	ReminderLeadMin *int `json:"reminder_lead_min,omitempty"`
	// Reset names settings to take out of the file, back to their defaults.
	Reset []string `json:"reset,omitempty"`
}

// Check reports what is wrong with the patch, before anything is read or
// written.
func (p SettingsPatch) Check() error {
	if p.ReminderLeadMin == nil && len(p.Reset) == 0 {
		return fmt.Errorf("%w: nothing to change", ErrInvalidSetting)
	}
	for _, key := range p.Reset {
		if key != settingReminderLead {
			return fmt.Errorf("%w: %q cannot be reset (only %q)", ErrInvalidSetting, key, settingReminderLead)
		}
		if p.ReminderLeadMin != nil {
			return fmt.Errorf("%w: %q is both set and reset", ErrInvalidSetting, key)
		}
	}
	if p.ReminderLeadMin != nil && !validReminderLead(*p.ReminderLeadMin) {
		return fmt.Errorf("%w: reminder_lead_min is %d (want %d..%d)", ErrInvalidSetting, *p.ReminderLeadMin, minReminderLeadMin, maxReminderLeadMin)
	}
	return nil
}

func validReminderLead(v int) bool { return v >= minReminderLeadMin && v <= maxReminderLeadMin }

func reminderLeadOf(settings map[string]json.RawMessage) (int, error) {
	raw, ok := settings[settingReminderLead]
	if !ok {
		return defaultReminderLeadMin, nil
	}
	var lead int
	if err := json.Unmarshal(raw, &lead); err != nil || !validReminderLead(lead) {
		return 0, fmt.Errorf("%w: calendar.json: %s is %s (want %d..%d)", ErrInvalidState, settingReminderLead, raw, minReminderLeadMin, maxReminderLeadMin)
	}
	return lead, nil
}

// reminderLead is how many minutes before an event its early reminder is due.
func (s *Service) reminderLead() (int, error) {
	settings, _, err := s.loadSettings()
	if err != nil {
		return 0, err
	}
	return reminderLeadOf(settings)
}

// Settings reads the settings file; like every read here it follows a hand
// edit at once.
func (s *Service) Settings() (SettingsStatus, error) {
	prefs, err := s.loadPrefs()
	if err != nil {
		return SettingsStatus{}, err
	}
	src, err := s.source(prefs, s.DiscoverVaults())
	if err != nil {
		return SettingsStatus{}, err
	}
	lead, err := s.reminderLead()
	if err != nil {
		return SettingsStatus{}, err
	}
	return SettingsStatus{
		Source:          src,
		ReminderLeadMin: lead,
		Ranges: map[string]Range{
			settingReminderLead: {Min: minReminderLeadMin, Max: maxReminderLeadMin, Default: defaultReminderLeadMin},
			"focus_min":         {Min: minPresetMin, Max: maxPresetMin, Default: defaultFocusMin},
			"break_min":         {Min: minPresetMin, Max: maxPresetMin, Default: defaultBreakMin},
		},
	}, nil
}

// PatchSettings writes the patch into the settings file and returns the new
// settings. The value already in effect is not written, so a default stays out
// of the file and follows a later change of the default.
func (s *Service) PatchSettings(p SettingsPatch) (SettingsStatus, error) {
	if err := p.Check(); err != nil {
		return SettingsStatus{}, err
	}
	// The lock SetActiveVault holds while it writes the same file.
	s.noteMu.Lock()
	defer s.noteMu.Unlock()

	// Read first: it settles the source of a user who picked a vault before
	// that setting existed, which a file created here would otherwise hide.
	before, err := s.Settings()
	if err != nil {
		return SettingsStatus{}, err
	}
	// That write is best effort in a read; here it must be in the file before
	// another key creates it.
	if before.Source == SourceObsidian {
		if err := s.saveSource(SourceObsidian); err != nil {
			return SettingsStatus{}, err
		}
	}
	cur := before.ReminderLeadMin
	switch {
	case len(p.Reset) > 0:
		err = s.saveSetting(settingReminderLead, nil)
	case *p.ReminderLeadMin != cur:
		raw, _ := json.Marshal(*p.ReminderLeadMin)
		err = s.saveSetting(settingReminderLead, raw)
	}
	if err != nil {
		return SettingsStatus{}, err
	}
	return s.Settings()
}
