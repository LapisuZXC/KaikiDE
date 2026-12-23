package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

// Limits keep a pack's self-description to what fits one line of the plan.
const (
	maxPackNameLen    = 64
	maxPackDescLen    = 200
	maxPackVersionLen = 32
	maxPackURLLen     = 200
	// Notes are counted in characters, so a note in Japanese gets the room
	// one in English does.
	maxPackNotes     = 5
	maxPackNoteRunes = 200
)

// validatePackMetadata checks the fields a pack uses to describe itself. A
// pack may come from any git repository and its text is printed in the plan
// the user agrees to, so a control character (an escape sequence could
// rewrite what the terminal shows) makes the pack invalid.
func validatePackMetadata(m PackManifest) error {
	fields := []struct {
		key, value string
		limit      int
	}{
		{"name", m.Name, maxPackNameLen},
		{"description", m.Description, maxPackDescLen},
		{"pack_version", m.PackVersion, maxPackVersionLen},
		{"homepage", m.Homepage, maxPackURLLen},
	}
	for _, f := range fields {
		if len(f.value) > f.limit {
			return fmt.Errorf("%w: pack.json %s is longer than %d bytes", ErrInvalidPack, f.key, f.limit)
		}
		if strings.ContainsFunc(f.value, unicode.IsControl) {
			return fmt.Errorf("%w: pack.json %s contains a control character", ErrInvalidPack, f.key)
		}
	}
	if m.Homepage != "" && !strings.HasPrefix(m.Homepage, "https://") && !strings.HasPrefix(m.Homepage, "http://") {
		return fmt.Errorf("%w: pack.json homepage must be an http(s) URL", ErrInvalidPack)
	}
	return validatePackNotes(m.Notes)
}

// validatePackNotes holds a pack's notes to the rule for plugin.json labels,
// which is stricter than the one for the fields above: a note is a whole
// line of the plan, so on top of control characters it may not carry
// invisible or bidirectional ones, nor padding that would make part of it
// look like a line kaiki printed.
func validatePackNotes(notes []string) error {
	if len(notes) > maxPackNotes {
		return fmt.Errorf("%w: pack.json has more than %d notes", ErrInvalidPack, maxPackNotes)
	}
	for i, note := range notes {
		key := fmt.Sprintf("pack.json notes[%d]", i)
		switch problem := plugin.LabelProblem(note); {
		case note == "":
			return fmt.Errorf("%w: %s is empty", ErrInvalidPack, key)
		case problem != "":
			return fmt.Errorf("%w: %s %s", ErrInvalidPack, key, problem)
		case strings.ContainsFunc(note, drawsNothing):
			return fmt.Errorf("%w: %s has a variation selector or a blank character", ErrInvalidPack, key)
		case utf8.RuneCountInString(note) > maxPackNoteRunes:
			return fmt.Errorf("%w: %s is longer than %d characters", ErrInvalidPack, key, maxPackNoteRunes)
		}
	}
	return nil
}

// drawsNothing reports code points the plugin.json check lets through and a
// note may not hold. A plugin icon needs variation selectors (an emoji is
// often written with one), so that check keeps them; a note is prose, and
// there they would only be bytes the user cannot see. The rest are marks and
// symbols that are blank by definition, so a run of them is padding.
func drawsNothing(r rune) bool {
	const (
		musicalNullNotehead = 0x1D159
		khitanFiller        = 0x16FE4
		hieroglyphMirror    = 0x13440
	)
	return unicode.Is(unicode.Variation_Selector, r) || r == musicalNullNotehead || r == khitanFiller || r == hieroglyphMirror
}

func describePack(rep *PackReport, m PackManifest) {
	if name := strings.TrimSpace(m.Name); name != "" {
		rep.PackName = name
	}
	rep.Description = strings.TrimSpace(m.Description)
	rep.PackVersion = strings.TrimSpace(m.PackVersion)
	rep.Homepage = strings.TrimSpace(m.Homepage)
	rep.PackNotes = m.Notes
}

// packPackages reads the package list the pack brings, with comments and
// blank lines dropped the way scripts/install.sh reads pkg_user.lst.
func packPackages(ops []packOp) ([]string, error) {
	for _, op := range ops {
		if op.name != "pkg-user-list" {
			continue
		}
		raw, err := os.ReadFile(filepath.Clean(op.src))
		if err != nil {
			return nil, fmt.Errorf("%w: read package list: %w", ErrInvalidPack, err)
		}
		return parsePackageList(string(raw), pkgUserListRel)
	}
	return nil, nil
}

const (
	pkgUserListRel = "packages/pkg_user.lst"
	pkgAURListRel  = "packages/pkg_aur.lst"
)

// planAURList reads packages/pkg_aur.lst and plans its merge into
// ~/.config/kaiki/pkg_aur.lst, next to pkg_user.lst. The names get a file of
// their own because pacman cannot install them: the plan prints them as a
// line for an AUR helper, scripts/install.sh hands them to one, and a pack
// exported from this machine still keeps them apart. A name in both lists
// would put it back on the pacman line, so that pack is invalid.
func (s *Service) planAURList(rootReal, strategyOverride string, rep *PackReport) ([]packOp, error) {
	src, ok, err := safePackFile(rootReal, filepath.Join(rootReal, filepath.FromSlash(pkgAURListRel)))
	if err != nil || !ok {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %w", ErrInvalidPack, pkgAURListRel, err)
	}
	aur, err := parsePackageList(string(raw), pkgAURListRel)
	if err != nil {
		return nil, err
	}
	for _, name := range aur {
		if slices.Contains(rep.Packages, name) {
			return nil, fmt.Errorf("%w: %s: %q is also in %s", ErrInvalidPack, pkgAURListRel, name, pkgUserListRel)
		}
	}
	rep.AURPackages = aur
	strategy := resolveOpStrategy(strategyOverride, packStrategyAdditive)
	return []packOp{{
		name:       "pkg-aur-list",
		module:     PackModulePackages,
		strategy:   strategy,
		src:        src,
		dst:        filepath.Join(s.deps.ConfigDir, "kaiki", "pkg_aur.lst"),
		mergeLines: strategy == packStrategyAdditive,
	}}, nil
}

// exportAURList is ~/.config/kaiki/pkg_aur.lst as a pack may carry it: the
// lines that name a package, minus the names pkg_user.lst holds too. Two
// packs, or a package that moved from the AUR to the repos, can leave a name
// in both files, and a pack with such a name is refused on apply. Nil when no
// name is left, so a list of comments does not make the export version 2.
func (s *Service) exportAURList() []byte {
	dir := filepath.Join(s.deps.ConfigDir, "kaiki")
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "pkg_aur.lst")))
	if err != nil {
		return nil
	}
	inRepoList := make(map[string]bool)
	// Without a pkg_user.lst no name can be in both.
	user, _ := os.ReadFile(filepath.Clean(filepath.Join(dir, "pkg_user.lst")))
	for line := range strings.SplitSeq(string(user), "\n") {
		inRepoList[packageLineName(line)] = true
	}
	var kept []string
	names := 0
	for line := range strings.SplitSeq(string(raw), "\n") {
		name := packageLineName(line)
		if name == "" {
			if strings.TrimSpace(line) != "" {
				kept = append(kept, line) // a comment
			}
			continue
		}
		if isArchPackageName(name) && !inRepoList[name] {
			kept = append(kept, line)
			names++
		}
	}
	if names == 0 {
		return nil
	}
	return []byte(strings.Join(kept, "\n") + "\n")
}

// packageLineName is the package a list line names, "" for a blank line or
// a comment.
func packageLineName(line string) string {
	if i := strings.IndexByte(line, '#'); i >= 0 {
		line = line[:i]
	}
	return strings.TrimSpace(line)
}

func parsePackageList(raw, rel string) ([]string, error) {
	seen := make(map[string]bool)
	var pkgs []string
	for line := range strings.SplitSeq(raw, "\n") {
		name := packageLineName(line)
		if name == "" || seen[name] {
			continue
		}
		if !isArchPackageName(name) {
			return nil, fmt.Errorf("%w: %s: %q is not a package name", ErrInvalidPack, rel, name)
		}
		seen[name] = true
		pkgs = append(pkgs, name)
	}
	return pkgs, nil
}

// isArchPackageName follows the pkgname rules of PKGBUILD(5): lowercase
// letters, digits and @._+-, not starting with a hyphen or a dot. The plan
// prints the names as a pacman command, so nothing else may reach it.
func isArchPackageName(name string) bool {
	if name[0] == '-' || name[0] == '.' {
		return false
	}
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || strings.ContainsRune("@._+-", r)
		if !ok {
			return false
		}
	}
	return true
}
