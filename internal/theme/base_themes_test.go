package theme_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// newWithBaseThemes is theme.New on a machine that has imported shiro and yomi,
// for tests that need a second or a light theme.
func newWithBaseThemes(t *testing.T, deps theme.Deps) *theme.Service {
	t.Helper()
	if deps.UserThemesDir == "" && deps.ConfigDir == "" && deps.HomeDir == "" {
		deps.UserThemesDir = t.TempDir()
	}
	dir := deps.UserThemesDir
	if dir == "" {
		config := deps.ConfigDir
		if config == "" {
			config = filepath.Join(deps.HomeDir, ".config")
		}
		dir = filepath.Join(config, "kaiki", "themes")
	}
	for _, id := range []string{"shiro", "yomi"} {
		path := filepath.Join(dir, id+".json")
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		raw, err := configs.Moved.ReadFile("moved/themes/" + id + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return theme.New(deps)
}
