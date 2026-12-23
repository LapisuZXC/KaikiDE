package calendar

import (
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

// DiscoverVaults lists the vaults the notes can live in: Local first, then
// every Obsidian vault, the one open in Obsidian ahead of the others.
//
// Listing an Obsidian vault is not using it. Which one is used is ActiveVault's
// decision, and it is Local until the user picks another.
func (s *Service) DiscoverVaults() []Vault {
	var vaults []Vault
	if s.deps.DataDir != "" {
		vaults = append(vaults, Vault{
			Name:        localVaultName,
			Source:      SourceLocal,
			Path:        filepath.Join(s.deps.DataDir, "calendar"),
			DailyFolder: "daily_notes",
		})
	}
	obsidian := s.readObsidianVaults()
	slices.SortFunc(obsidian, func(a, b Vault) int {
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
	return append(vaults, obsidian...)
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
		folder, format := readDailyNotesSettings(vp)
		out = append(out, Vault{
			Name:        filepath.Base(vp),
			Source:      SourceObsidian,
			Path:        vp,
			DailyFolder: folder,
			DailyFormat: format,
			IsOpen:      entry.Open,
		})
	}
	return out
}

// readDailyNotesSettings reads where the vault's Daily Notes plugin keeps its
// notes and how it names them.
func readDailyNotesSettings(vaultPath string) (folder, format string) {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(vaultPath, ".obsidian", "daily-notes.json")))
	if err != nil {
		return "daily_notes", ""
	}
	var dn struct {
		Folder string `json:"folder"`
		Format any    `json:"format"`
	}
	if err := json.Unmarshal(raw, &dn); err != nil {
		return "daily_notes", ""
	}
	format, _ = dn.Format.(string)
	folder = strings.Trim(strings.TrimSpace(dn.Folder), "/")
	if folder != "" && !isSafeRelativeFolder(folder) {
		folder = "daily_notes"
	}
	return folder, format
}

// ActiveVault returns the vault the notes live in alongside all available vaults.
//
// That is Local unless the user chose Obsidian (see source); an Obsidian vault
// that is no longer there falls back to Local too, not to another vault the
// user never picked.
func (s *Service) ActiveVault() (Vault, []Vault, error) {
	vaults := s.DiscoverVaults()
	if len(vaults) == 0 {
		return Vault{}, []Vault{}, fmt.Errorf("%w: no calendar vaults available", ErrInvalidVault)
	}
	prefs, err := s.loadPrefs()
	if err != nil {
		return Vault{}, vaults, err
	}
	src, err := s.source(prefs, vaults)
	if err != nil {
		return Vault{}, vaults, err
	}
	if src == SourceObsidian {
		if v, ok := pickObsidianVault(vaults, prefs.ActiveVault); ok {
			return v, vaults, nil
		}
	}
	return vaults[0], vaults, nil
}

// pickObsidianVault finds the Obsidian vault called name. Without a name, which
// only a hand-written "source": "obsidian" leaves, it takes the first one: the
// vault open in Obsidian.
func pickObsidianVault(vaults []Vault, name string) (Vault, bool) {
	for _, v := range vaults {
		if v.Source == SourceObsidian && (name == "" || v.Name == name) {
			return v, true
		}
	}
	return Vault{}, false
}

// SetActiveVault verifies vault existence and atomically persists the choice:
// the vault's name in the state file and its source in the settings file.
// Picking an Obsidian vault here is the user's consent to read and write it.
func (s *Service) SetActiveVault(name string) (Vault, error) {
	s.noteMu.Lock()
	defer s.noteMu.Unlock()

	// The first match wins, so "Local" always means the built-in vault, also
	// beside an Obsidian vault of that name.
	for _, v := range s.DiscoverVaults() {
		if v.Name != name {
			continue
		}
		if err := s.saveChoice(v); err != nil {
			return Vault{}, err
		}
		return v, nil
	}
	return Vault{}, fmt.Errorf("%w: %q not found", ErrInvalidVault, name)
}

// saveChoice writes the two files in the order that keeps a concurrent
// ActiveVault away from a vault nobody chose: the name is in place before the
// source says "obsidian", and the source says "local" before the name changes.
func (s *Service) saveChoice(v Vault) error {
	// Checked first, so a settings file that does not parse stops the change
	// before the state file is touched.
	if _, _, err := s.loadSettings(); err != nil {
		return err
	}
	prefs := calendarPrefs{ActiveVault: v.Name}
	if v.Source == SourceLocal {
		if err := s.saveSource(v.Source); err != nil {
			return err
		}
		return s.savePrefs(prefs)
	}
	if err := s.savePrefs(prefs); err != nil {
		return err
	}
	return s.saveSource(v.Source)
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
//
// The note is named as the vault's DailyFormat says, or YYYY-MM-DD without a
// format kaiki can follow. A YYYY-MM-DD note that is already there keeps the
// day whatever the format: kaiki made such notes before it read the format,
// and their tasks must not vanish.
func DailyNotePath(v Vault, day string) (string, error) {
	date, err := parseISODate(day)
	if err != nil {
		return "", err
	}
	dir, err := DailyFolderPath(v)
	if err != nil {
		return "", err
	}
	isoPath, err := safeNotePath(v, dir, day)
	if err != nil {
		return "", err
	}
	name, ok := dailyNoteName(v.DailyFormat, date)
	if !ok {
		return isoPath, nil
	}
	if _, err := os.Stat(isoPath); err == nil {
		return isoPath, nil
	}
	return safeNotePath(v, dir, name)
}

func safeNotePath(v Vault, dir, name string) (string, error) {
	full := filepath.Join(dir, name+".md")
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
