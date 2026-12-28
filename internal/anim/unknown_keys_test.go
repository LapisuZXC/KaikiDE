package anim_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
)

// Every theme switch saves anim.json, so it must not cost the keys of a newer
// KaikiDE.
func TestSaveConfigKeepsUnknownKeys(t *testing.T) {
	t.Parallel()
	cfgDir := t.TempDir()
	svc := anim.New(anim.Deps{ConfigDir: cfgDir})
	path := svc.ConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"speed":"fast","future":1,"themes":{"kage":{"speed":"fast","bounce":2},"yomi":{"speed":"fast"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveThemeOverride("yomi"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"future"`, `"bounce"`, `"kage"`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("anim.json lost %s:\n%s", key, raw)
		}
	}
	if strings.Contains(string(raw), `"yomi"`) {
		t.Errorf("the removed theme is still there:\n%s", raw)
	}
}
