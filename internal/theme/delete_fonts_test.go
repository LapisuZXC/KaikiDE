package theme_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// A font a bundle brought stays while another theme names its family: in its
// own file, or through fonts.json.
func TestDeleteKeepsAFontAnotherThemeUses(t *testing.T) {
	t.Parallel()
	const ttf = "\x00\x01\x00\x00"
	tests := []struct {
		name     string
		override string // UI font fonts.json gives another theme
		themeUI  string // UI font of a user theme
		system   bool   // the family is installed outside KaikiDE too
		fallback string
		wantKept bool
	}{
		{name: "nobody uses it"},
		{name: "fonts.json names it", override: "foo sans", wantKept: true},
		{name: "a theme file names it", themeUI: "Foo Sans", wantKept: true},
		{name: "a theme falls back to it", fallback: "Foo Sans", wantKept: true},
		{name: "another file has the family", override: "Foo Sans", system: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			cfgDir := filepath.Join(home, ".config")
			fontFile := filepath.Join(home, ".local", "share", "fonts", "kaiki", "FooSans.ttf")
			mustWriteThemeFile(t, filepath.Join(cfgDir, "kaiki", "themes", "other.json"),
				`{"colors":{"bg0":"#0e0d12","accent1":"#c4b5dc"},"fonts":{"ui":"`+tt.themeUI+`","fallback":["`+fallbackFont(tt.fallback)+`"]}}`)
			runner := &fakeFontRunner{
				fcList:  "Foo Sans\t0\t" + fontFile + "\n",
				fcQuery: map[string]string{"FooSans.ttf": "Foo Sans\t0\n"},
			}
			if tt.system {
				runner.fcList += "Foo Sans\t0\t/usr/share/fonts/FooSans.otf\n"
			}
			svc := newWithBaseThemes(t, theme.Deps{
				HomeDir:  home,
				LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
				Runner:   runner,
			})
			ctx := context.Background()
			arc := writeSyntheticTarGz(t, []tarEntrySpec{
				{name: "theme.json", body: `{"id":"alpha","colors":{"bg0":"#0a0d16","accent1":"#4ff0e5"},"fonts":{"ui":"Foo Sans"}}`},
				{name: "fonts/FooSans.ttf", body: ttf + "foo"},
			})
			if _, err := svc.Import(ctx, arc, theme.ImportOptions{}); err != nil {
				t.Fatal(err)
			}
			if tt.override != "" {
				if _, err := svc.ApplyFonts(ctx, "yomi", theme.FontConfig{UI: tt.override}, theme.FontsReset{}); err != nil {
					t.Fatal(err)
				}
			}
			rep, err := svc.Delete("alpha", theme.DeleteOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if kept := pathExistsForTest(fontFile); kept != tt.wantKept || (rep.RemovedFonts == 0) != tt.wantKept {
				t.Errorf("kept = %v, removed_fonts = %d, want kept = %v", kept, rep.RemovedFonts, tt.wantKept)
			}
		})
	}
}

func fallbackFont(name string) string {
	if name == "" {
		return "Noto Sans"
	}
	return name
}
