package hyprbinds_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/hyprbinds"
)

func indexOf(t *testing.T, files map[string]string) *hyprbinds.Index {
	t.Helper()
	dir := t.TempDir()
	var sources []hyprbinds.Source
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, hyprbinds.Source{Name: name, Path: path})
	}
	return hyprbinds.ReadIndex(sources, "SUPER")
}

const windows = `local k = ...
hl.bind(k.mod .. " + Q", hl.dsp.window.close(), { description = "[Windows] Close active window" })
-- hl.bind(k.mod .. " + P", f, { description = "in a comment" })
local note = [[ hl.bind("SUPER + Y", f, { description = "in a string" }) ]]
for _, dir in ipairs({ "left", "right" }) do
	hl.bind(k.mod .. " + " .. dir, focus(dir), { description = "[Windows|Focus] Focus " .. dir })
	hl.bind(k.mod .. " + CTRL + " .. dir, move(dir), { repeating = true, description = "[Windows|Move] Move " .. dir })
end
`

const user = `local mainMod = "SUPER"
local function bind(keys, cmd, text) hl.bind(keys, hl.dsp.exec_cmd(cmd), { description = text }) end
bind(mainMod .. " + G", "steam", "[Games] Play")
hl.bind('super+shift+x', f)
hl.bind(mainMod .. " + Q", f, { description = "Also quits the bar" })
hl.bind("SUPER + M", f, options)
hl.bind("SUPER + N", hl.dsp.exec_cmd([[say 'description = "no"']]), { description = "Real, with a ) in it" })
for i = 1, 3 do hl.bind("SUPER + F" .. i, f(i), { description = "[Extra] " .. names[i] }) end
`

func TestFindNamesTheFileOfABind(t *testing.T) {
	t.Parallel()
	ix := indexOf(t, map[string]string{"windows.lua": windows, "user.lua": user})
	for _, tc := range []struct {
		name, combo, text, file string
		line                    int
	}{
		{"plain call", "SUPER+Q", "[Windows] Close active window", "windows.lua", 2},
		{"same key elsewhere, told apart by the description", "SUPER+Q", "Also quits the bar", "user.lua", 5},
		{"same key, neither description", "SUPER+Q", "Something else", "", 0},
		{"loop", "SUPER+RIGHT", "[Windows|Focus] Focus right", "windows.lua", 6},
		{"loop with another modifier", "SUPER+CTRL+LEFT", "[Windows|Move] Move left", "windows.lua", 7},
		{"loop, but a modifier it always adds is missing", "SUPER+LEFT", "[Windows|Move] Move left", "windows.lua", 0},
		{"through a function of the user's", "SUPER+G", "[Games] Play", "user.lua", 3},
		{"no description, other order and case", "SUPER+SHIFT+X", "", "user.lua", 4},
		{"options in a variable", "SUPER+M", "Anything", "", 0},
		{"description beside a look-alike in a string", "SUPER+N", "Real, with a ) in it", "user.lua", 7},
		{"a group no file names", "SUPER+F2", "[Other] Two", "", 0},
		{"in a comment", "SUPER+P", "in a comment", "", 0},
		{"in a string", "SUPER+Y", "in a string", "", 0},
		{"unknown key", "SUPER+Z", "", "", 0},
		{"modifiers only", "SUPER", "", "", 0},
	} {
		place, ok := ix.Find(tc.combo, tc.text)
		if !ok {
			place = hyprbinds.Place{}
		}
		if place.Name != tc.file || place.Line != tc.line {
			t.Errorf("%s: Find(%q, %q) = %+v, want %s:%d", tc.name, tc.combo, tc.text, place, tc.file, tc.line)
		}
	}
}

func TestFindSaysNothingWhenTwoFilesFit(t *testing.T) {
	t.Parallel()
	same := `hl.bind("SUPER + T", f, { description = "Terminal" })`
	ix := indexOf(t, map[string]string{"a.lua": same, "b.lua": same})
	if place, ok := ix.Find("SUPER+T", "Terminal"); ok {
		t.Errorf("Find = %+v, want nothing", place)
	}
}

func TestFindSaysNothingForAGroupInTwoFiles(t *testing.T) {
	t.Parallel()
	ix := indexOf(t, map[string]string{
		"a.lua": `hl.bind("SUPER + T", f, { description = "[Apps] Terminal" })`,
		"b.lua": `hl.bind("SUPER + B", f, { description = "[Apps|Web] Browser" })`,
	})
	if place, ok := ix.Find("SUPER+Z", "[Apps] Notes"); ok {
		t.Errorf("Find = %+v, want nothing", place)
	}
}

// A file that only names the group is told apart from one that holds the bind.
func TestFindMarksAFileThatOnlyNamesTheGroup(t *testing.T) {
	t.Parallel()
	ix := indexOf(t, map[string]string{"windows.lua": windows, "user.lua": user})
	if place, ok := ix.Find("SUPER+F2", "[Extra] Two"); !ok || place != (hyprbinds.Place{Name: "user.lua", GroupOnly: true}) {
		t.Errorf("Find = %+v, %v, want user.lua for the group only", place, ok)
	}
}

// The description of a call that binds another key says nothing of this one,
// wherever in the call it stands. One in a table or beside an unread key does.
func TestFindIgnoresTheDescriptionOfAnotherKey(t *testing.T) {
	t.Parallel()
	ix := indexOf(t, map[string]string{
		"apps.lua": "hl.bind(\"SUPER + Return\", f, {\n  description = \"Open the terminal\",\n})\n",
		"more.lua": "local t = { \"Open the editor\" }\nhl.bind(keys.web, f, wrap(\"Open the browser\"))\n",
	})
	for text, want := range map[string]hyprbinds.Place{
		"Open the terminal": {},
		"Open the editor":   {Name: "more.lua", Line: 1},
		"Open the browser":  {Name: "more.lua", Line: 2},
	} {
		if place, ok := ix.Find("SUPER+T", text); place != want || ok != (want.Name != "") {
			t.Errorf("Find(%q) = %+v, %v, want %+v", text, place, ok, want)
		}
	}
	if place, ok := ix.Find("SUPER+Return", "Open the terminal"); !ok || place.Line != 1 {
		t.Errorf("Find of the call itself = %+v, %v, want line 1", place, ok)
	}
}

// The mark of a group is no part of its name: one file may name the mark once
// and leave it out elsewhere.
func TestFindReadsAGroupWithAMark(t *testing.T) {
	t.Parallel()
	ix := indexOf(t, map[string]string{
		"games.lua": `hl.bind("SUPER + T", f, { description = "[Games:遊戯|Steam] Library" })`,
		"apps.lua":  `hl.bind("SUPER + B", f, { description = "[Apps] Browser" })`,
	})
	if place, ok := ix.Find("SUPER+Z", "[Games] Lutris"); !ok || place.Name != "games.lua" || !place.GroupOnly {
		t.Errorf("Find = %+v, %v, want games.lua", place, ok)
	}
}

// Two calls in one file leave the file certain and the line open.
func TestFindGivesNoLineForARepeatedBind(t *testing.T) {
	t.Parallel()
	call := "hl.bind(\"SUPER + T\", f, { description = \"Terminal\" })\n"
	ix := indexOf(t, map[string]string{"a.lua": call + call})
	if place, ok := ix.Find("SUPER+T", "Terminal"); !ok || place != (hyprbinds.Place{Name: "a.lua"}) {
		t.Errorf("Find = %+v, %v, want a.lua without a line", place, ok)
	}
}

func TestReadIndexSkipsWhatItCannotRead(t *testing.T) {
	t.Parallel()
	ix := hyprbinds.ReadIndex([]hyprbinds.Source{{Name: "gone.lua", Path: filepath.Join(t.TempDir(), "gone.lua")}}, "SUPER")
	if _, ok := ix.Find("SUPER+T", ""); ok {
		t.Error("a missing file has a bind")
	}
}

func FuzzReadIndex(f *testing.F) {
	for _, src := range []string{windows, user, `hl.bind(`, `hl.bind("a",x,{description=`, `hl.bind(k, f, { description = "`, "--[[", `"\`} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		path := filepath.Join(t.TempDir(), "x.lua")
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		hyprbinds.ReadIndex([]hyprbinds.Source{{Name: "x", Path: path}}, "SUPER").Find("SUPER+A", "b")
	})
}
