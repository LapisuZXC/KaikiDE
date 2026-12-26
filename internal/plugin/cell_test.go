package plugin_test

import (
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

func TestParseCellMakesALineSafeForTheBar(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		line string
		want plugin.Cell
	}{
		"plain":           {`{"text": "日本", "tooltip": "a\nb", "class": "new"}`, plugin.Cell{Text: "日本", Tooltip: "a\nb", Class: "new"}},
		"markup":          {`{"text": "<b>R&D</b>"}`, plugin.Cell{Text: "&lt;b&gt;R&amp;D&lt;/b&gt;"}},
		"control":         {`{"text": "a\u001b[2K\u202eb\nc"}`, plugin.Cell{Text: "a[2Kb c"}},
		"class with junk": {`{"text": "a", "class": "x y{}"}`, plugin.Cell{Text: "a"}},
		"unknown key":     {`{"text": "a", "percentage": 4}`, plugin.Cell{Text: "a"}},
	}
	for name, c := range cases {
		if got, err := plugin.ParseCell([]byte(c.line)); err != nil || got != c.want {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, c.want)
		}
	}
	for _, bad := range []string{``, `hello`, `null`, `["a"]`, `{"text": 4}`} {
		if got, err := plugin.ParseCell([]byte(bad)); err == nil {
			t.Errorf("%q is taken as %+v", bad, got)
		}
	}
}

func TestParseCellCutsLongTextBeforeItEscapes(t *testing.T) {
	t.Parallel()
	got, err := plugin.ParseCell([]byte(`{"text": "` + strings.Repeat("&", 500) + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got.Text, "&amp;"); n == 0 || n > 60 || strings.ReplaceAll(strings.TrimSuffix(got.Text, "…"), "&amp;", "") != "" {
		t.Errorf("text = %q", got.Text)
	}
}
