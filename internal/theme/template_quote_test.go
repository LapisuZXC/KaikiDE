package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// Nerd Font icons live in the Private Use Area. Go's %q writes them as \U000f0594,
// which Lua rejects ("invalid escape sequence"), so kaiki_palette.lua failed to load
// and Neovim fell back to another colorscheme. Quoted values must keep such runes
// as raw UTF-8 and escape only what the target languages need.
func TestTemplateQuoteKeepsNerdGlyphsRaw(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	userThemes := filepath.Join(cfgDir, "kaiki", "themes")
	for _, d := range []string{userThemes, filepath.Join(cfgDir, "nvim", "lua", "plugins")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	glyph := "\U000f0594"
	writeJSONFile(t, filepath.Join(userThemes, "glyph.json"), `{
		"extends": "kage",
		"label": "Say \"boo\" \\ now",
		"icon_glyph": "`+glyph+`"
	}`)
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:       home,
		ConfigDir:     cfgDir,
		DataDir:       filepath.Join(home, ".local", "share", "kaiki"),
		StateFile:     filepath.Join(home, ".cache", "kaiki", "state.json"),
		UserThemesDir: userThemes,
		LookPath: func(bin string) (string, error) {
			if bin == "nvim" {
				return "/usr/bin/nvim", nil
			}
			return "", os.ErrNotExist
		},
	})
	rep, err := svc.Apply(context.Background(), "glyph", theme.ApplyOptions{NoNotify: true})
	if err != nil || rep.Failed != 0 {
		t.Fatalf("Apply = (%+v, %v)", rep, err)
	}
	pal := readFileStr(t, filepath.Join(cfgDir, "nvim", "lua", "kaiki_palette.lua"))
	if strings.Contains(pal, `\U`) || strings.Contains(pal, `\u`) {
		t.Errorf("palette has an escape Lua cannot read:\n%s", pal)
	}
	for _, want := range []string{
		`icon_glyph = "` + glyph + `"`,
		`label = "Say \"boo\" \\ now"`,
	} {
		if !strings.Contains(pal, want) {
			t.Errorf("palette missing %s:\n%s", want, pal)
		}
	}
}
