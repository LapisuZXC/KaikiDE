package calendar

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Where the calendar keeps its notes ("source" in ~/.config/kaiki/calendar.json).
const (
	SourceLocal    = "local"
	SourceObsidian = "obsidian"
)

const localVaultName = "Local"

// The keys of the settings file.
const (
	settingSource       = "source"
	settingReminderLead = "reminder_lead_min"
)

// source returns the user's choice between Local and Obsidian.
//
// It is a setting of its own, not something read off Obsidian's vault list,
// because having Obsidian installed is not a request to have daily notes
// written into a vault. Without the setting the answer is Local, with one
// exception: before the setting existed, the state file named the vault in
// use. A user whose state names a real Obsidian vault already made the choice,
// so it is kept and written through to the setting.
func (s *Service) source(prefs calendarPrefs, vaults []Vault) (string, error) {
	settings, found, err := s.loadSettings()
	if err != nil {
		return "", err
	}
	if found {
		return sourceOf(settings)
	}
	if prefs.ActiveVault == "" {
		return SourceLocal, nil
	}
	if _, ok := pickObsidianVault(vaults, prefs.ActiveVault); !ok {
		return SourceLocal, nil
	}
	// A failed write is not worth failing the read for: the state file still
	// names the vault, so the next call tries again.
	_ = s.saveSource(SourceObsidian)
	return SourceObsidian, nil
}

func sourceOf(settings map[string]json.RawMessage) (string, error) {
	raw, ok := settings[settingSource]
	if !ok {
		return SourceLocal, nil
	}
	var src string
	if err := json.Unmarshal(raw, &src); err != nil || (src != SourceLocal && src != SourceObsidian) {
		return "", fmt.Errorf("%w: calendar.json: source is %s (want %q or %q)", ErrInvalidState, raw, SourceLocal, SourceObsidian)
	}
	return src, nil
}

// loadSettings reads the settings file as a map, so that a save can keep keys
// this version does not know.
func (s *Service) loadSettings() (settings map[string]json.RawMessage, found bool, err error) {
	path := s.settingsPath()
	if path == "" {
		return nil, false, nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read calendar settings: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false, fmt.Errorf("%w: %s must contain a JSON object", ErrInvalidState, path)
	}
	if err := json.Unmarshal(trimmed, &settings); err != nil {
		return nil, false, fmt.Errorf("%w: parse %s: %w", ErrInvalidState, path, err)
	}
	if _, err := sourceOf(settings); err != nil {
		return nil, false, err
	}
	return settings, true, nil
}

func (s *Service) saveSource(src string) error {
	return s.saveSetting(settingSource, json.RawMessage(`"`+src+`"`))
}

// saveSetting writes one key of the settings file and keeps every other key,
// also the ones this version does not know; a nil value removes the key. A
// value that is already there writes nothing, and a file that does not parse
// is an error, never something to write over. Every writer of the file is in
// this process when kaikid runs (the commands go through it), so a mutex is
// enough.
func (s *Service) saveSetting(key string, value json.RawMessage) error {
	path := s.settingsPath()
	if path == "" {
		return nil
	}
	// A read that settles the source writes here without the lock the
	// commands hold, so the read-change-write has one of its own.
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	settings, _, err := s.loadSettings()
	if err != nil {
		return err
	}
	if cur, ok := settings[key]; ok == (value != nil) && bytes.Equal(bytes.TrimSpace(cur), value) {
		return nil
	}
	if settings == nil {
		settings = make(map[string]json.RawMessage)
	}
	settings[key] = value
	if value == nil {
		delete(settings, key)
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal calendar settings: %w", err)
	}
	return writeFileAtomic(path, append(raw, '\n'))
}

// calendarPrefs is the state file: the name of the vault last picked.
type calendarPrefs struct {
	ActiveVault string `json:"active_vault"`
}

func (s *Service) loadPrefs() (calendarPrefs, error) {
	path := s.calendarStatePath()
	if path == "" {
		return calendarPrefs{}, nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return calendarPrefs{}, nil
		}
		return calendarPrefs{}, fmt.Errorf("read calendar prefs: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return calendarPrefs{}, fmt.Errorf("%w: %s must contain a JSON object", ErrInvalidState, path)
	}
	var p calendarPrefs
	if err := json.Unmarshal(trimmed, &p); err != nil {
		return calendarPrefs{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidState, path, err)
	}
	return p, nil
}

func (s *Service) savePrefs(p calendarPrefs) error {
	path := s.calendarStatePath()
	if path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal calendar prefs: %w", err)
	}
	return writeFileAtomic(path, append(raw, '\n'))
}
