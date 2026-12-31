package theme_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const (
	duskColors  = `"colors":{"bg0":"#101014","fg0":"#eeeeee","accent1":"#88aaff"}`
	duskReading = `"reading":{"text":"#F4F4F4","new":"#ffbbcc"}`
)

func themesDir(t *testing.T, themes map[string]string) *theme.Service {
	t.Helper()
	dir := t.TempDir()
	for id, body := range themes {
		if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return theme.New(theme.Deps{UserThemesDir: dir, StateFile: filepath.Join(t.TempDir(), "state.json")})
}

func TestReadingColors(t *testing.T) {
	t.Parallel()
	svc := themesDir(t, map[string]string{
		"dusk":    `{` + duskColors + `,` + duskReading + `}`,
		"plain":   `{` + duskColors + `}`,
		"label":   `{"extends":"dusk","label":"Mine"}`,
		"repaint": `{"extends":"dusk","colors":{"bg0":"#ffffff","fg0":"#111111","accent1":"#224488"},"variant":"light"}`,
	})
	for id, want := range map[string]*theme.ReadingConfig{
		"dusk":  {Text: "#f4f4f4", New: "#ffbbcc"},
		"plain": nil,
		"label": {Text: "#f4f4f4", New: "#ffbbcc"},
		// Chosen for the parent's background, so they do not fit another one.
		"repaint": nil,
	} {
		got, err := svc.Load(id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if (got.Reading == nil) != (want == nil) || want != nil && *got.Reading != *want {
			t.Errorf("%s: %+v, want %+v", id, got.Reading, want)
		}
		raw, err := json.Marshal(got)
		if err != nil || strings.Contains(string(raw), `"reading"`) != (want != nil) {
			t.Errorf("%s: JSON %s %v", id, raw, err)
		}
	}
}

func TestReadingColorsMustBeColors(t *testing.T) {
	t.Parallel()
	svc := themesDir(t, map[string]string{"dusk": `{` + duskColors + `,"reading":{"due":"red; }"}}`})
	if _, err := svc.Load("dusk"); !errors.Is(err, theme.ErrInvalidTheme) || !strings.Contains(err.Error(), "reading.due") {
		t.Errorf("err = %v", err)
	}
}

// A copy imported before the theme had reading colors, or by a KaikiDE that did
// not know them, is not the user's work.
func TestImportAddsReadingColors(t *testing.T) {
	env := newThemeBundle(t, `{"id":"dusk",`+duskColors+`,`+duskReading+`}`, nil)
	if err := os.MkdirAll(filepath.Dir(env.themeFile("dusk")), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, env.themeFile("dusk"), `{`+duskColors+`}`)
	if rep := env.mustImport(t, theme.ImportOptions{}); !rep.Updated || rep.Overwritten {
		t.Fatalf("report = %+v, want updated", rep)
	}
	got, err := env.svc.Load("dusk")
	if err != nil || got.Reading == nil || got.Reading.New != "#ffbbcc" {
		t.Errorf("reading = %+v, %v", got.Reading, err)
	}

	writeJSONFile(t, env.themeFile("dusk"), `{"label":"Mine",`+duskColors+`}`)
	if _, err := env.svc.Import(t.Context(), env.pack, theme.ImportOptions{}); !errors.Is(err, theme.ErrAlreadyExists) {
		t.Errorf("an edited theme: %v", err)
	}
}
