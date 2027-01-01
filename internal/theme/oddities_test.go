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

// The published base themes may lag behind the copies this release carries, and
// an import of them must neither fail nor take the newer field away.
func TestImportOfAnOlderBundleKeepsOddities(t *testing.T) {
	env := newThemeBundle(t, `{"id":"dusk",`+duskColors+`}`, nil)
	if err := os.MkdirAll(filepath.Dir(env.themeFile("dusk")), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, env.themeFile("dusk"), `{"oddities":true,`+duskColors+`}`)
	if rep := env.mustImport(t, theme.ImportOptions{}); !rep.Kept || rep.Updated {
		t.Errorf("report = %+v, want the installed one kept", rep)
	}
	if got, err := env.svc.Load("dusk"); err != nil || !got.Oddities {
		t.Errorf("oddities = %v, %v; want them kept", got.Oddities, err)
	}
}

func TestExportCarriesOddities(t *testing.T) {
	svc := themesDir(t, map[string]string{"odd": `{"oddities":true,` + duskColors + `}`})
	env := newThemeBundle(t, `{"id":"dusk",`+duskColors+`}`, nil)
	env.pack = filepath.Join(t.TempDir(), "odd.tar.gz")
	if _, err := svc.Export(context.Background(), "odd", env.pack, theme.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	env.mustImport(t, theme.ImportOptions{})
	if got, err := env.svc.Load("odd"); err != nil || !got.Oddities {
		t.Errorf("after export and import: oddities = %v, %v", got.Oddities, err)
	}
}

func TestOfYomiAnEyeWatchesYou(t *testing.T) {
	t.Parallel()
	if !strings.Contains(movedFile(t, "themes/yomi.json"), `"oddities": true`) {
		t.Error("the Yomi that comes with an upgrade allows no oddities")
	}
}

// A field the former Yomi did not have was written by the user.
func TestImportLeavesOdditiesOfTheUserAlone(t *testing.T) {
	env := formerYomi(t, strings.Replace(movedFile(t, "former/yomi.json"), "{", `{"oddities":false,`, 1))
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); !errors.Is(err, theme.ErrAlreadyExists) {
		t.Fatalf("err = %v, want ErrAlreadyExists", err)
	}
}

func TestImportJoinsTheFieldsEachSideLacks(t *testing.T) {
	env := newThemeBundle(t, `{"id":"dusk",`+duskColors+`,`+duskReading+`}`, nil)
	if err := os.MkdirAll(filepath.Dir(env.themeFile("dusk")), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, env.themeFile("dusk"), `{"oddities":true,`+duskColors+`}`)
	if rep := env.mustImport(t, theme.ImportOptions{}); !rep.Updated {
		t.Errorf("report = %+v, want updated", rep)
	}
	if got, err := env.svc.Load("dusk"); err != nil || !got.Oddities || got.Reading == nil {
		t.Errorf("oddities %v, reading %v, %v; want both", got.Oddities, got.Reading, err)
	}
}
