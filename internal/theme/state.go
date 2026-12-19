package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/google/renameio/v2"
)

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}
	return renameio.WriteFile(path, data, 0o600)
}

// CurrentID returns the active theme ID from state.json, else default_theme
// from theme.json (a fresh install or a new machine), else the first theme.
func (s *Service) CurrentID() (string, error) {
	ids, err := s.DiscoverIDs()
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("%w: no themes available", ErrNotFound)
	}
	st := s.LoadState()
	if st.Theme != "" && slices.Contains(ids, st.Theme) {
		return st.Theme, nil
	}
	if def := s.LoadSettings().DefaultTheme; def != "" && slices.Contains(ids, def) {
		return def, nil
	}
	return ids[0], nil
}

// ResolveTargetID expands "next", "prev", empty string (current), or an explicit theme ID.
func (s *Service) ResolveTargetID(target string) (string, error) {
	ids, err := s.DiscoverIDs()
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("%w: no themes available", ErrNotFound)
	}
	if target == "" {
		return s.CurrentID()
	}
	if target != "next" && target != "prev" {
		if !slices.Contains(ids, target) {
			return "", fmt.Errorf("%w: %q", ErrNotFound, target)
		}
		return target, nil
	}
	cur, err := s.CurrentID()
	if err != nil {
		return "", err
	}
	idx := slices.Index(ids, cur)
	step := 1
	if target == "prev" {
		step = -1
	}
	nextIdx := (idx + step + len(ids)) % len(ids)
	return ids[nextIdx], nil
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
