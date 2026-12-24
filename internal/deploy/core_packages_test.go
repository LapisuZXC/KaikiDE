package deploy_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestCorePackagesFollowThePKGBUILD(t *testing.T) {
	t.Parallel()
	var want []string
	in := false
	for line := range strings.Lines(readStr(t, filepath.Join("..", "..", "packaging", "PKGBUILD"))) {
		line = strings.TrimSpace(line)
		switch {
		case line == "depends=(" || line == "optdepends=(":
			in = true
		case line == ")":
			in = false
		case in:
			name, _, _ := strings.Cut(strings.Trim(line, "'"), ":")
			want = append(want, name)
		}
	}
	if got := deploy.CorePackages(); len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("core packages = %q\nPKGBUILD has %q", got, want)
	}
}
