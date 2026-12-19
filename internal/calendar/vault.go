package calendar

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type calendarPrefs struct {
	ActiveVault string `json:"active_vault"`
}

// DiscoverVaults returns detected Obsidian vaults or a local fallback directory on clean Arch.
func (s *Service) DiscoverVaults() []Vault {
	vaults := s.readObsidianVaults()
	if len(vaults) == 0 && s.deps.DataDir != "" {
		fallback := filepath.Join(s.deps.DataDir, "calendar")
		vaults = append(vaults, Vault{
			Name:        "Local",
			Path:        fallback,
			DailyFolder: "daily_notes",
			IsOpen:      true,
		})
	}
	slices.SortFunc(vaults, func(a, b Vault) int {
		if a.IsOpen != b.IsOpen {
			if a.IsOpen {
				return -1
			}
			return 1
		}
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Path, b.Path),
		)
	})
	return vaults
}

func (s *Service) readObsidianVaults() []Vault {
	if s.deps.ConfigDir == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(s.deps.ConfigDir, "obsidian", "obsidian.json")))
	if err != nil {
		return nil
	}
	var cfg struct {
		Vaults map[string]struct {
			Path string `json:"path"`
			Open bool   `json:"open"`
		} `json:"vaults"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil
	}
	out := make([]Vault, 0, len(cfg.Vaults))
	for _, entry := range cfg.Vaults {
		vp := filepath.Clean(entry.Path)
		info, statErr := os.Stat(vp)
		if entry.Path == "" || statErr != nil || !info.IsDir() {
			continue
		}
		out = append(out, Vault{
			Name:        filepath.Base(vp),
			Path:        vp,
			DailyFolder: readDailyNotesFolder(vp),
			IsOpen:      entry.Open,
		})
	}
	return out
}

func readDailyNotesFolder(vaultPath string) string {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(vaultPath, ".obsidian", "daily-notes.json")))
	if err != nil {
		return "daily_notes"
	}
	var dn struct {
		Folder string `json:"folder"`
	}
	if err := json.Unmarshal(raw, &dn); err != nil {
		return "daily_notes"
	}
	folder := strings.Trim(strings.TrimSpace(dn.Folder), "/")
	if folder == "" {
		return ""
	}
	if !isSafeRelativeFolder(folder) {
		return "daily_notes"
	}
	return folder
}

// ActiveVault returns the selected active vault alongside all available vaults.
func (s *Service) ActiveVault() (Vault, []Vault, error) {
	vaults := s.DiscoverVaults()
	if len(vaults) == 0 {
		return Vault{}, []Vault{}, fmt.Errorf("%w: no calendar vaults available", ErrInvalidVault)
	}
	prefs, err := s.loadPrefs()
	if err != nil {
		return Vault{}, vaults, err
	}
	if prefs.ActiveVault != "" {
		for _, v := range vaults {
			if v.Name == prefs.ActiveVault {
				return v, vaults, nil
			}
		}
	}
	return vaults[0], vaults, nil
}

// SetActiveVault verifies vault existence and atomically persists its name.
func (s *Service) SetActiveVault(name string) (Vault, error) {
	s.noteMu.Lock()
	defer s.noteMu.Unlock()

	vaults := s.DiscoverVaults()
	for _, v := range vaults {
		if v.Name == name {
			if err := s.savePrefs(calendarPrefs{ActiveVault: name}); err != nil {
				return Vault{}, err
			}
			return v, nil
		}
	}
	return Vault{}, fmt.Errorf("%w: %q not found", ErrInvalidVault, name)
}

// ActiveDailyDir returns the validated Daily Notes directory of the active vault (for platform/watch).
func (s *Service) ActiveDailyDir() (string, error) {
	v, _, err := s.ActiveVault()
	if err != nil {
		return "", err
	}
	return DailyFolderPath(v)
}

// DailyFolderPath returns the absolute Daily Notes folder path with _private, traversal, and symlink guards.
func DailyFolderPath(v Vault) (string, error) {
	if v.Path == "" {
		return "", fmt.Errorf("%w: empty vault path", ErrInvalidVault)
	}
	base := filepath.Clean(v.Path)
	if v.DailyFolder == "" {
		return base, nil
	}
	if !isSafeRelativeFolder(v.DailyFolder) {
		return "", fmt.Errorf("%w: forbidden daily_folder %q", ErrUnsafePath, v.DailyFolder)
	}
	full := filepath.Join(base, v.DailyFolder)
	if err := verifySafeContainedPath(base, full); err != nil {
		return "", err
	}
	return full, nil
}

// DailyNotePath validates YYYY-MM-DD and returns a safe file path within the vault (including symlink checks).
func DailyNotePath(v Vault, day string) (string, error) {
	if _, err := parseISODate(day); err != nil {
		return "", err
	}
	dir, err := DailyFolderPath(v)
	if err != nil {
		return "", err
	}
	full := filepath.Join(dir, day+".md")
	if err := verifySafeContainedPath(filepath.Clean(v.Path), full); err != nil {
		return "", err
	}
	return full, nil
}

func verifySafeContainedPath(root, target string) error {
	if !isContainedWithin(root, target) {
		return fmt.Errorf("%w: %q escapes vault root or touches _private", ErrUnsafePath, target)
	}
	resolvedRoot, err := resolveDeepestSymlinks(root)
	if err != nil {
		return fmt.Errorf("%w: resolve vault root: %w", ErrUnsafePath, err)
	}
	resolvedTarget, err := resolveDeepestSymlinks(target)
	if err != nil {
		return fmt.Errorf("%w: resolve target path: %w", ErrUnsafePath, err)
	}
	if !isContainedWithin(resolvedRoot, resolvedTarget) {
		return fmt.Errorf("%w: symlink %q escapes vault root or touches _private", ErrUnsafePath, target)
	}
	return nil
}

// resolveDeepestSymlinks resolves symlinks on the deepest existing path ancestor,
// preserving trailing non-existent segments (for uncreated daily notes).
func resolveDeepestSymlinks(path string) (string, error) {
	clean := filepath.Clean(path)
	var tail []string
	cur := clean
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			slices.Reverse(tail)
			return filepath.Join(append([]string{resolved}, tail...)...), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if fi, lerr := os.Lstat(cur); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: dangling symlink %q", ErrUnsafePath, cur)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func parseISODate(day string) (time.Time, error) {
	if len(day) != 10 {
		return time.Time{}, fmt.Errorf("%w: %q (want YYYY-MM-DD)", ErrInvalidDate, day)
	}
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %q: %w", ErrInvalidDate, day, err)
	}
	return t, nil
}

func isSafeRelativeFolder(folder string) bool {
	if filepath.IsAbs(folder) || strings.Contains(folder, "\\") {
		return false
	}
	for _, seg := range strings.Split(folder, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.EqualFold(seg, "_private") {
			return false
		}
	}
	return true
}

func isContainedWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	for _, seg := range strings.Split(rel, string(filepath.Separator)) {
		if strings.EqualFold(seg, "_private") {
			return false
		}
	}
	return true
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
