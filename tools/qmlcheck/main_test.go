package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const source = `Item {
    Text { text: "怪奇"; color: kaiki.fg }
    Text { color: kaikii.fg }
    Text { width: 3 }
    Text { width: 4 }
    Text { color: outer.fg }
}
`

func warningAt(id string, line, column int) warning {
	return warning{ID: id, Line: line, Column: column, Message: "message of " + id}
}

func reportOf(ws ...warning) report {
	return report{Files: []fileReport{{Filename: "shell/A.qml", Warnings: ws}}}
}

func collect(t *testing.T, r report) []finding {
	t.Helper()
	got, err := findings(r, func(string) ([]byte, error) { return []byte(source), nil })
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFindingIsNamedByTheSourceNotTheLine(t *testing.T) {
	got := collect(t, reportOf(warningAt("unqualified", 2, 31)))
	want := key{File: "shell/A.qml", Category: "unqualified", Name: "kaiki"}
	if len(got) != 1 || got[0].key != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestIDOfAnOuterComponentIsNoFinding(t *testing.T) {
	w := warningAt("unqualified", 6, 19)
	w.Suggestions = []suggestion{{Message: `Set "pragma ComponentBehavior: Bound" in order to use IDs`}}
	if got := collect(t, reportOf(w)); len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}

func TestOnlyNewFindingsFail(t *testing.T) {
	known := count(collect(t, reportOf(warningAt("unqualified", 2, 31), warningAt("layout", 4, 12))))
	cases := map[string]struct {
		now       []warning
		fresh     int
		wantFixed int
	}{
		"the same":              {[]warning{warningAt("unqualified", 2, 31), warningAt("layout", 4, 12)}, 0, 0},
		"moved to another line": {[]warning{warningAt("unqualified", 2, 31), warningAt("layout", 5, 12)}, 0, 0},
		"a mistyped name":       {[]warning{warningAt("unqualified", 2, 31), warningAt("unqualified", 3, 19), warningAt("layout", 4, 12)}, 1, 0},
		"a known name again":    {[]warning{warningAt("unqualified", 2, 31), warningAt("unqualified", 2, 31), warningAt("layout", 4, 12)}, 0, 0},
		"one more of the rest":  {[]warning{warningAt("unqualified", 2, 31), warningAt("layout", 4, 12), warningAt("layout", 5, 12)}, 2, 0},
		"one fixed":             {[]warning{warningAt("unqualified", 2, 31)}, 0, 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			fresh, fixed := compare(collect(t, reportOf(c.now...)), known)
			if len(fresh) != c.fresh || fixed != c.wantFixed {
				t.Errorf("fresh %d, fixed %d; want %d, %d", len(fresh), fixed, c.fresh, c.wantFixed)
			}
		})
	}
}

func TestBaselineSurvivesARoundTrip(t *testing.T) {
	known := count(collect(t, reportOf(warningAt("unqualified", 2, 31), warningAt("layout", 4, 12), warningAt("layout", 5, 12))))
	got, err := parseBaseline(formatBaseline(known))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[key{"shell/A.qml", "layout", "width"}] != 2 {
		t.Fatalf("got %v, want %v", got, known)
	}
	if _, err := parseBaseline([]byte("shell/A.qml layout width many\n")); err == nil {
		t.Error("a broken line was accepted")
	}
}

// fakeQt lays out a Qt whose qmllint prints out, with or without Quickshell.
func fakeQt(t *testing.T, out string, quickshell bool) string {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "bin", "qmllint")
	for _, dir := range []string{"bin", "qml/Quickshell"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if quickshell {
		if err := os.WriteFile(filepath.Join(root, "qml/Quickshell/qmldir"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := "#!/bin/sh\ncat <<'EOF'\n" + out + "\nEOF\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake has to be executable.
		t.Fatal(err)
	}
	return bin
}

func TestRunWithoutQuickshellSkipsUnlessRequired(t *testing.T) {
	for name, bin := range map[string]string{
		"no qmllint":    filepath.Join(t.TempDir(), "qmllint"),
		"no Quickshell": fakeQt(t, "{}", false),
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			if err := run(&out, options{qmllint: bin}); err != nil || !strings.Contains(out.String(), "SKIPPED") {
				t.Errorf("err %v, output %q; want a visible skip", err, out.String())
			}
			if err := run(&out, options{qmllint: bin, require: true}); err == nil {
				t.Error("a required check was skipped")
			}
		})
	}
}

func TestSyntaxErrorNeverEntersTheBaseline(t *testing.T) {
	dir := t.TempDir()
	qml, baseline := filepath.Join(dir, "Bad.qml"), filepath.Join(dir, "baseline.txt")
	if err := os.WriteFile(qml, []byte("Item {\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := fakeQt(t, `{"files":[{"filename":"`+qml+`","success":false,"warnings":[{"id":"syntax","line":2,"column":1,"message":"Expected token"}]}]}`, true)
	o := options{qmllint: bin, baseline: baseline, files: []string{qml}, write: true}
	if err := run(&bytes.Buffer{}, o); err == nil {
		t.Error("a syntax error was accepted")
	}
	if _, err := os.Stat(baseline); err == nil {
		t.Error("the baseline was written")
	}
}
