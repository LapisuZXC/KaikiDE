package plugin_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

const liveManifest = `{"api": 2, "name": "OCR", "bar": [{"id": "last", "icon": "x", "stream": ["kaiki-ocr", "--follow"]}],
 "settings": [
  {"key": "language", "type": "choice", "title": "Language", "options": [{"value": "jpn", "title": "Japanese"}, {"value": "eng", "title": "English"}], "default": "jpn"},
  {"key": "vertical", "type": "switch", "title": "Vertical text", "default": false},
  {"key": "history", "type": "number", "title": "History", "min": 10, "max": 100, "step": 10, "default": 20},
  {"key": "deck", "type": "text", "title": "Deck", "default": "Mining"}]}`

func TestParseReadsALiveCellAndSettings(t *testing.T) {
	t.Parallel()
	m, err := plugin.Parse([]byte(liveManifest))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Bar) != 1 || len(m.Bar[0].Run) != 0 || strings.Join(m.Bar[0].Stream, " ") != "kaiki-ocr --follow" {
		t.Errorf("bar = %+v", m.Bar)
	}
	if len(m.Settings) != 4 || m.Settings[0].Options[1].Title != "English" || *m.Settings[2].Max != 100 {
		t.Errorf("settings = %+v", m.Settings)
	}
}

func TestParseRefusesSettingsThatCannotBeDrawnOrKept(t *testing.T) {
	t.Parallel()
	with := func(row string) string { return `{"api": 2, "name": "n", "settings": [` + row + `]}` }
	cases := map[string]struct{ raw, want string }{
		"settings in api 1":    {`{"api": 1, "name": "n", "settings": [{"key": "a", "type": "switch", "title": "A", "default": true}]}`, "api 2"},
		"stream in api 1":      {`{"api": 1, "name": "n", "bar": [{"id": "a", "icon": "x", "run": ["p"], "stream": ["p"]}]}`, "api 2"},
		"neither run nor feed": {`{"api": 2, "name": "n", "bar": [{"id": "a", "icon": "x"}]}`, "run"},
		"relative stream":      {`{"api": 2, "name": "n", "bar": [{"id": "a", "icon": "x", "stream": ["./p"]}]}`, "stream"},
		"key":                  {with(`{"key": "A b", "type": "switch", "title": "A", "default": true}`), "key"},
		"key twice":            {with(`{"key": "a", "type": "switch", "title": "A", "default": true},{"key": "a", "type": "switch", "title": "A", "default": true}`), "twice"},
		"type":                 {with(`{"key": "a", "type": "colour", "title": "A", "default": true}`), "type"},
		"no title":             {with(`{"key": "a", "type": "switch", "default": true}`), "title"},
		"no default":           {with(`{"key": "a", "type": "switch", "title": "A"}`), "default"},
		"default of a switch":  {with(`{"key": "a", "type": "switch", "title": "A", "default": "yes"}`), "default"},
		"options of a switch":  {with(`{"key": "a", "type": "switch", "title": "A", "default": true, "options": [{"value": "x", "title": "X"}]}`), "options"},
		"one option":           {with(`{"key": "a", "type": "choice", "title": "A", "default": "x", "options": [{"value": "x", "title": "X"}]}`), "options"},
		"default not offered":  {with(`{"key": "a", "type": "choice", "title": "A", "default": "z", "options": [{"value": "x", "title": "X"}, {"value": "y", "title": "Y"}]}`), "default"},
		"number without range": {with(`{"key": "a", "type": "number", "title": "A", "default": 1}`), "min"},
		"empty range":          {with(`{"key": "a", "type": "number", "title": "A", "default": 1, "min": 1, "max": 1}`), "min"},
		"fraction":             {with(`{"key": "a", "type": "number", "title": "A", "default": 1.5, "min": 1, "max": 3}`), "default"},
		"text control char":    {with(`{"key": "a", "type": "text", "title": "A", "default": "a\u001bb"}`), "default"},
		"unknown field":        {with(`{"key": "a", "type": "switch", "title": "A", "default": true, "exec": "x"}`), "unknown field"},
	}
	for name, c := range cases {
		if _, err := plugin.Parse([]byte(c.raw)); !errors.Is(err, plugin.ErrInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func liveStore(t *testing.T) plugin.Store {
	t.Helper()
	s := plugin.NewStore(t.TempDir())
	if err := os.MkdirAll(filepath.Join(s.Dir, "ocr"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "ocr", plugin.ManifestName), []byte(liveManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSettingsKeepOnlyWhatTheUserChanged(t *testing.T) {
	t.Parallel()
	s := liveStore(t)
	if err := s.SetValues("ocr", map[string]any{"language": "eng", "history": float64(40)}); err != nil {
		t.Fatal(err)
	}
	p, err := s.Find("ocr")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Values(p)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"language": "eng", "vertical": false, "history": float64(40), "deck": "Mining"}
	if !reflect.DeepEqual(got.All, want) || !reflect.DeepEqual(got.Changed, []string{"language", "history"}) {
		t.Errorf("values = %+v", got)
	}
	// The way back leaves no file.
	if err := s.SetValues("ocr", map[string]any{"language": nil, "history": nil}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.ValuesFile("ocr")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the empty file stays: %v", err)
	}
}

func TestSetValuesRefusesAllOfABadPatch(t *testing.T) {
	t.Parallel()
	s := liveStore(t)
	for name, patch := range map[string]map[string]any{
		"unknown key":  {"vertical": true, "nope": true},
		"wrong type":   {"vertical": "yes"},
		"out of range": {"vertical": true, "history": float64(500)},
		"not offered":  {"language": "fra"},
		"control char": {"deck": "a\nb"},
	} {
		if err := s.SetValues("ocr", patch); !errors.Is(err, plugin.ErrValue) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := os.Stat(s.ValuesFile("ocr")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused patch wrote a file: %v", err)
	}
	if err := s.SetValues("../ocr", nil); !errors.Is(err, plugin.ErrNotFound) {
		t.Errorf("a path as a name: %v", err)
	}
}

// An upgrade may drop a key or narrow a range. The plugin then runs with its
// default, and the user's value is still there for the version that takes it.
func TestValuesThatNoLongerFitGiveWayToTheDefault(t *testing.T) {
	t.Parallel()
	s := liveStore(t)
	if err := os.MkdirAll(filepath.Dir(s.ValuesFile("ocr")), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.ValuesFile("ocr"), []byte(`{"history": 5000, "old": 1, "vertical": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Find("ocr")
	got, err := s.Values(p)
	if err != nil || got.All["history"] != float64(20) || got.All["vertical"] != true || got.All["old"] != nil {
		t.Errorf("values = %+v, %v", got, err)
	}
	if err := s.SetValues("ocr", map[string]any{"deck": "X"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.ValuesFile("ocr"))
	if !strings.Contains(string(raw), "5000") || !strings.Contains(string(raw), `"old"`) {
		t.Errorf("lost what it does not use: %s", raw)
	}
}

func TestAnUnreadableValuesFileIsLeftAlone(t *testing.T) {
	t.Parallel()
	s := liveStore(t)
	_ = os.MkdirAll(filepath.Dir(s.ValuesFile("ocr")), 0o700)
	if err := os.WriteFile(s.ValuesFile("ocr"), []byte(`{"history": `), 0o600); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Find("ocr")
	got, err := s.Values(p)
	if err == nil || got.All["history"] != float64(20) {
		t.Errorf("values = %+v, %v; want the defaults and an error", got, err)
	}
	if err := s.SetValues("ocr", map[string]any{"vertical": true}); err == nil {
		t.Error("a broken file was overwritten")
	}
}
