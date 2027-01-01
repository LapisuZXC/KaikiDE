package theme_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestOdditiesAreAThemesChoice(t *testing.T) {
	t.Parallel()
	svc := themesDir(t, map[string]string{
		"odd":   `{"oddities":true,` + duskColors + `}`,
		"plain": `{` + duskColors + `}`,
		"child": `{"extends":"odd","label":"Mine"}`,
		"calm":  `{"extends":"odd","oddities":false}`,
	})
	for id, want := range map[string]bool{"odd": true, "plain": false, "child": true, "calm": false} {
		if got, err := svc.Load(id); err != nil || got.Oddities != want {
			t.Errorf("%s: oddities %v, %v; want %v", id, got.Oddities, err, want)
		}
	}
}

// A copy installed before the theme had either field is not the user's work.
func TestImportAddsOddities(t *testing.T) {
	for name, installed := range map[string]string{
		"without both":      `{` + duskColors + `}`,
		"with its reading":  `{` + duskColors + `,` + duskReading + `}`,
		"with its oddities": `{"oddities":true,` + duskColors + `}`,
	} {
		env := newThemeBundle(t, `{"id":"dusk","oddities":true,`+duskColors+`,`+duskReading+`}`, nil)
		if err := os.MkdirAll(filepath.Dir(env.themeFile("dusk")), 0o750); err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, env.themeFile("dusk"), installed)
		if rep := env.mustImport(t, theme.ImportOptions{}); !rep.Updated || rep.Overwritten {
			t.Errorf("%s: report = %+v, want updated", name, rep)
		}
		if got, err := env.svc.Load("dusk"); err != nil || !got.Oddities {
			t.Errorf("%s: oddities = %v, %v", name, got.Oddities, err)
		}
	}
}
