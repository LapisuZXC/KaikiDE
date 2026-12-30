package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// ui.json and fonts.json may come from a newer KaikiDE: an edit keeps what this
// version cannot read, and a reset still removes what it can.
func TestThemeStoresKeepUnknownKeys(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	fontsFile := filepath.Join(env.cfgDir, "kaiki", "fonts.json")
	writeRawFile(t, env.uiFile, []byte(`{"future":1,"themes":{"kage":{"radius":9,"shade":"x"},"yomi":{"tint":2}}}`))
	writeRawFile(t, fontsFile, []byte(`{"future":1,"themes":{"kage":{"ui":"Inter","weight":600},"yomi":{"slant":3}}}`))
	ctx := context.Background()

	if _, err := env.svc.ApplyUI(ctx, "kage", theme.UIOverride{BorderWidth: intPtr(3)}, theme.UIReset{Fields: []string{"radius"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.ApplyFonts(ctx, "kage", theme.FontConfig{Mono: "Iosevka Nerd Font"}, theme.FontsReset{Fields: []string{"ui"}}); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]struct {
		kept []string
		gone string
	}{
		env.uiFile: {[]string{`"future"`, `"shade"`, `"tint"`, `"border_width": 3`}, `"radius"`},
		fontsFile:  {[]string{`"future"`, `"weight"`, `"slant"`, `"mono": "Iosevka Nerd Font"`}, `"ui"`},
	} {
		raw, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range want.kept {
			if !strings.Contains(string(raw), key) {
				t.Errorf("%s lost %s:\n%s", filepath.Base(file), key, raw)
			}
		}
		if strings.Contains(string(raw), want.gone) {
			t.Errorf("%s still has %s after its reset:\n%s", filepath.Base(file), want.gone, raw)
		}
	}
}
