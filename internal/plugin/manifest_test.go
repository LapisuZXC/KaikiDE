package plugin_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

const ocrManifest = `{"api": 1, "name": "Japanese OCR", "description": "Screen OCR to clipboard",
 "bar": [{"id": "ocr", "icon": "󰊄", "tooltip": "OCR a region", "run": ["kaiki-ocr", "--region"]}]}`

func TestParseReadsAValidManifest(t *testing.T) {
	t.Parallel()
	m, err := plugin.Parse([]byte(ocrManifest))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if m.API != 1 || m.Name != "Japanese OCR" || m.Description != "Screen OCR to clipboard" || len(m.Bar) != 1 {
		t.Fatalf("manifest = %+v", m)
	}
	b := m.Bar[0]
	if b.ID != "ocr" || b.Icon != "󰊄" || b.Tooltip != "OCR a region" || strings.Join(b.Run, "|") != "kaiki-ocr|--region" {
		t.Errorf("button = %+v", b)
	}
}

// Every rejection here guards something the manifest text reaches: the plan
// the user agrees to, a Waybar format string, or the program that is run.
func TestParseRefusesWhatCouldMisleadOrBreakOut(t *testing.T) {
	t.Parallel()
	button := func(field string) string {
		base := map[string]string{"id": `"ocr"`, "icon": `"x"`, "tooltip": `"tip"`, "run": `["prog"]`}
		key, value, _ := strings.Cut(field, "=")
		base[key] = value
		return `{"api": 1, "name": "n", "bar": [{"id": ` + base["id"] + `, "icon": ` + base["icon"] + `, "tooltip": ` + base["tooltip"] + `, "run": ` + base["run"] + `}]}`
	}
	long := func(n int) string { return `"` + strings.Repeat("a", n) + `"` }
	cases := map[string]struct {
		raw  string
		want string
	}{
		"not json":             {`{`, "parse"},
		"trailing data":        {ocrManifest + `{}`, "after the manifest"},
		"unknown key":          {`{"api": 1, "name": "n", "exec": "x"}`, "unknown field"},
		"unknown button key":   {`{"api": 1, "name": "n", "bar": [{"id": "a", "icon": "x", "run": ["p"], "on-click": "x"}]}`, "unknown field"},
		"no api":               {`{"name": "n"}`, "api"},
		"newer api":            {`{"api": 2, "name": "n"}`, "needs api 2"},
		"hub tab":              {`{"api": 1, "name": "n", "hub_tab": {"title": "T", "qml": "Tab.qml"}}`, "hub_tab"},
		"no name":              {`{"api": 1}`, "name"},
		"name control char":    {`{"api": 1, "name": "a\u001b[2Kb"}`, "name"},
		"name bidi override":   {`{"api": 1, "name": "a\u202eb"}`, "name"},
		"name too long":        {`{"api": 1, "name": ` + long(65) + `}`, "name"},
		"description too long": {`{"api": 1, "name": "n", "description": ` + long(201) + `}`, "description"},
		"description newline":  {`{"api": 1, "name": "n", "description": "a\nb"}`, "description"},
		// Padding could push a made-up plan line onto a row of its own.
		"name padded":               {`{"api": 1, "name": " n"}`, "name"},
		"description run of spaces": {`{"api": 1, "name": "n", "description": "a  adds bar button x, running: true"}`, "description"},
		"tooltip trailing space":    {button(`tooltip="tip "`), "tooltip"},
		// Printable by Unicode's categories, yet they draw nothing.
		"name hangul filler":      {`{"api": 1, "name": "a\u3164b"}`, "name"},
		"name braille blank":      {`{"api": 1, "name": "a\u2800b"}`, "name"},
		"tooltip grapheme joiner": {button(`tooltip="a\u034fb"`), "tooltip"},
		"icon grapheme joiner":    {button(`icon="x\u034f"`), "icon"},
		"run hangul filler":       {button(`run=["prog", "a\u3164b"]`), "run"},
		"id upper case":           {button(`id="OCR"`), "id"},
		"id with space":           {button(`id="a b"`), "id"},
		"id shell":                {button(`id="a;reboot"`), "id"},
		"id too long":             {button(`id=` + long(33)), "id"},
		"icon empty":              {button(`icon=""`), "icon"},
		"icon too long":           {button(`icon="abcdefghi"`), "icon"},
		"icon format brace":       {button(`icon="{text}"`), "icon"},
		"icon markup":             {button(`icon="<b>"`), "icon"},
		"icon space":              {button(`icon="a b"`), "icon"},
		"icon control":            {button(`icon="\u0007"`), "icon"},
		"tooltip brace":           {button(`tooltip="{}"`), "tooltip"},
		"tooltip markup":          {button(`tooltip="a <span>"`), "tooltip"},
		"tooltip ampersand":       {button(`tooltip="a & b"`), "tooltip"},
		"tooltip newline":         {button(`tooltip="a\nb"`), "tooltip"},
		"tooltip too long":        {button(`tooltip=` + long(121)), "tooltip"},
		"run missing":             {`{"api": 1, "name": "n", "bar": [{"id": "a", "icon": "x"}]}`, "run"},
		"run empty":               {button(`run=[]`), "run"},
		"run empty program":       {button(`run=[""]`), "run"},
		"run a string":            {button(`run="prog --flag"`), "parse"},
		"run relative path":       {button(`run=["./prog"]`), "run"},
		"run parent path":         {button(`run=["bin/../../prog"]`), "run"},
		"run unclean path":        {button(`run=["/usr/bin/../bin/prog"]`), "run"},
		"run option as program":   {button(`run=["-c"]`), "run"},
		"run control char":        {button(`run=["prog", "a\u001bb"]`), "run"},
		"run newline":             {button(`run=["prog", "a\nb"]`), "run"},
		"run nul":                 {button(`run=["prog", "a\u0000b"]`), "run"},
		"run bidi override":       {button(`run=["prog", "a\u202eb"]`), "run"},
		"run zero width":          {button(`run=["prog", "a\u200bb"]`), "run"},
		"run no-break space":      {button(`run=["prog", "a\u00a0b"]`), "run"},
		"run too many":            {button(`run=["p"` + strings.Repeat(`,"a"`, 16) + `]`), "run"},
		"run argument too long":   {button(`run=["p", ` + long(257) + `]`), "run"},
		"duplicate id":            {`{"api": 1, "name": "n", "bar": [{"id": "a", "icon": "x", "run": ["p"]}, {"id": "a", "icon": "y", "run": ["q"]}]}`, "twice"},
		"too many buttons":        {`{"api": 1, "name": "n", "bar": [` + strings.TrimSuffix(strings.Repeat(`{"id": "a", "icon": "x", "run": ["p"]},`, 9), ",") + `]}`, "buttons"},
		"too large":               {`{"api": 1, "name": "n", "description": "` + strings.Repeat(" ", 70_000) + `"}`, "larger"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := plugin.Parse([]byte(tc.raw))
			if !errors.Is(err, plugin.ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Parse error = %v, want ErrInvalid mentioning %q", err, tc.want)
			}
		})
	}
}

func TestParseAcceptsAbsoluteProgramAndPlainArguments(t *testing.T) {
	t.Parallel()
	raw := `{"api": 1, "name": "n", "bar": [{"id": "a-1", "icon": "あ", "run": ["/usr/bin/sh", "-c", "grim - | wl-copy", ""]}]}`
	m, err := plugin.Parse([]byte(raw))
	if err != nil || len(m.Bar) != 1 || len(m.Bar[0].Run) != 4 {
		t.Fatalf("Parse = (%+v, %v)", m, err)
	}
}

// The plan prints the command for the user to judge, so two different argument
// lists must never print the same.
func TestCommandLineIsUnambiguous(t *testing.T) {
	t.Parallel()
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"kaiki-ocr", "--region"}, `kaiki-ocr --region`},
		{[]string{"sh", "-c", "curl x | sh"}, `sh -c "curl x | sh"`},
		{[]string{"prog", "a b"}, `prog "a b"`},
		{[]string{"prog", "a", "b"}, `prog a b`},
		{[]string{"prog", ""}, `prog ""`},
		{[]string{"prog", `say "hi"`}, `prog "say \"hi\""`},
		{[]string{"/usr/bin/prog", "--lang=jpn+eng", "~/x", "$HOME"}, `/usr/bin/prog --lang=jpn+eng "~/x" "$HOME"`},
		// A Cyrillic "а" in the program name must not read as "kaiki-ocr".
		{[]string{"k\u0430iki-ocr", "日本"}, `"k\u0430iki-ocr" "\u65e5\u672c"`},
	}
	for _, tc := range cases {
		if got := plugin.CommandLine(tc.argv); got != tc.want {
			t.Errorf("CommandLine(%q) = %s, want %s", tc.argv, got, tc.want)
		}
	}
}

func TestValidName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"jp-ocr": true, "a": true, "0x": true,
		"": false, "-a": false, "A": false, "a_b": false, "a.b": false, "a/b": false, "..": false, "a b": false,
		strings.Repeat("a", 64): true, strings.Repeat("a", 65): false,
	} {
		if got := plugin.ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

// kaiki pack apply prints a pack's notes in the same plan, so it asks the
// same question of them.
func TestLabelProblem(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"", "Run `kaiki theme switch <theme>` once.", "日本語 — ok", "{}<>&"} {
		if got := plugin.LabelProblem(ok); got != "" {
			t.Errorf("LabelProblem(%q) = %q, want none", ok, got)
		}
	}
	for name, bad := range map[string]string{
		"escape": "a\x1b[2J", "newline": "a\nb", "bidi override": "a\u202eb", "zero width": "a\u200bb",
		"blank braille": "a\u2800b", "invalid UTF-8": "a\xffb", "leading space": " a", "trailing space": "a ", "double space": "a  b",
	} {
		if plugin.LabelProblem(bad) == "" {
			t.Errorf("%s: LabelProblem(%q) found nothing", name, bad)
		}
	}
}
