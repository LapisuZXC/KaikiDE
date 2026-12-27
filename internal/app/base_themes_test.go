package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/configs"
)

// addBaseThemes puts shiro and yomi among the user's themes, as an import of
// kaiki-theme-base does, for tests that switch between themes.
func addBaseThemes(t *testing.T) {
	t.Helper()
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"shiro", "yomi"} {
		raw, err := configs.Moved.ReadFile("moved/themes/" + id + ".json")
		if err != nil {
			t.Fatal(err)
		}
		mustWriteAppFile(t, filepath.Join(config, "kaiki", "themes", id+".json"), string(raw))
	}
}
