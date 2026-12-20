package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Limits keep a pack's self-description to what fits one line of the plan.
const (
	maxPackNameLen    = 64
	maxPackDescLen    = 200
	maxPackVersionLen = 32
	maxPackURLLen     = 200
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
			return fmt.Errorf("%w: pack.yaml %s is longer than %d bytes", ErrInvalidPack, f.key, f.limit)
		}
		if strings.ContainsFunc(f.value, unicode.IsControl) {
			return fmt.Errorf("%w: pack.yaml %s contains a control character", ErrInvalidPack, f.key)
		}
	}
	if m.Homepage != "" && !strings.HasPrefix(m.Homepage, "https://") && !strings.HasPrefix(m.Homepage, "http://") {
		return fmt.Errorf("%w: pack.yaml homepage must be an http(s) URL", ErrInvalidPack)
	}
	return nil
}

func describePack(rep *PackReport, m PackManifest) {
	if name := strings.TrimSpace(m.Name); name != "" {
		rep.PackName = name
	}
	rep.Description = strings.TrimSpace(m.Description)
	rep.PackVersion = strings.TrimSpace(m.PackVersion)
	rep.Homepage = strings.TrimSpace(m.Homepage)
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
		return parsePackageList(string(raw))
	}
	return nil, nil
}

func parsePackageList(raw string) ([]string, error) {
	seen := make(map[string]bool)
	var pkgs []string
	for line := range strings.SplitSeq(raw, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		name := strings.TrimSpace(line)
		if name == "" || seen[name] {
			continue
		}
		if !isArchPackageName(name) {
			return nil, fmt.Errorf("%w: packages/pkg_user.lst: %q is not a package name", ErrInvalidPack, name)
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
