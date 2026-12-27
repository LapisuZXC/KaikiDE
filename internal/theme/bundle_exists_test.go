package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// A bundle's file name need not match the theme inside it: an export of the
// built-in Kage saved as "picked.tar.gz" still carries id "kage". The refusal
// must lead with that id and say where the existing copy lives, because the
// theme panel shows the message on one line and users read only its start.
func TestImportCollisionNamesThemeAndExistingCopy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		bundleID   string
		userTheme  bool
		wantPrefix string
		wantWhere  func(cfgDir string) string
	}{
		{
			name:       "built-in theme",
			bundleID:   "kage",
			wantPrefix: `theme "kage" already exists`,
			wantWhere:  func(string) string { return "built-in" },
		},
		{
			name:       "user theme",
			bundleID:   "mine",
			userTheme:  true,
			wantPrefix: `theme "mine" already exists`,
			wantWhere: func(cfgDir string) string {
				return filepath.Join(cfgDir, "kaiki", "themes", "mine.json")
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			cfgDir := filepath.Join(home, ".config")
			themesDir := filepath.Join(cfgDir, "kaiki", "themes")
			if err := os.MkdirAll(themesDir, 0o750); err != nil {
				t.Fatal(err)
			}
			if tc.userTheme {
				writeJSONFile(t, filepath.Join(themesDir, "mine.json"), `{"extends": "kage", "label": "Mine"}`)
			}
			bundle := filepath.Join(t.TempDir(), "picked")
			if err := os.MkdirAll(bundle, 0o750); err != nil {
				t.Fatal(err)
			}
			writeJSONFile(t, filepath.Join(bundle, "theme.json"), `{"id": "`+tc.bundleID+`", "label": "Picked", "colors": {"bg0": "#101114", "accent1": "#5ce1e6"}}`)

			svc := newWithBaseThemes(t, theme.Deps{
				HomeDir:  home,
				LookPath: func(string) (string, error) { return "", os.ErrNotExist },
			})
			_, err := svc.Import(context.Background(), bundle, theme.ImportOptions{})
			if !errors.Is(err, theme.ErrAlreadyExists) {
				t.Fatalf("Import err = %v, want ErrAlreadyExists", err)
			}
			msg := err.Error()
			if !strings.HasPrefix(msg, tc.wantPrefix) {
				t.Errorf("message %q does not start with %q", msg, tc.wantPrefix)
			}
			if where := tc.wantWhere(cfgDir); !strings.Contains(msg, where) {
				t.Errorf("message %q does not say where the existing copy is (%q)", msg, where)
			}
			if !strings.Contains(msg, "picked") {
				t.Errorf("message %q does not name the bundle", msg)
			}
		})
	}
}
