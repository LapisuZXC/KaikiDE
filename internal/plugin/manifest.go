// Package plugin reads pack plugins: a folder under ~/.config/kaiki/plugins
// whose plugin.json adds buttons to the bar. It validates the manifest, keeps
// the set of disabled plugins and writes the Waybar file that shows the
// buttons. One validator serves the consent plan of kaiki pack apply and the
// click that runs a command, so what the user agreed to is what runs.
package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// API is the newest manifest contract this KaikiDE reads; it reads every
	// one from 1 up to it. 2 is experimental: live cells, settings,
	// panels and services.
	API = 2
	// ManifestName is the one file a plugin folder must hold.
	ManifestName = "plugin.json"
	// MaxManifestBytes bounds what is read into memory from a plugin folder.
	MaxManifestBytes = 64 << 10

	maxNameLen    = 64
	maxTitleLen   = 64
	maxDescLen    = 200
	maxButtons    = 8
	maxIDLen      = 32
	maxIconRunes  = 8
	maxTooltipLen = 120
	maxArgs       = 16
	maxArgLen     = 256
	// waybarSpecial are read by Waybar itself in "format" and
	// "tooltip-format": braces by its formatter, the rest as Pango markup.
	waybarSpecial = "{}<>&"
)

// ErrInvalid reports a plugin.json that will not be loaded.
var ErrInvalid = errors.New("invalid plugin")

// Button is one bar button: an icon and the program a click runs.
type Button struct {
	ID      string `json:"id"`
	Icon    string `json:"icon"`
	Tooltip string `json:"tooltip,omitempty"`
	// Run is what a click starts: an argument list, without a shell. A live
	// cell may have none.
	Run []string `json:"run,omitempty"`
	// Stream is a program that runs as long as the bar does and prints what
	// the cell shows, one line per change (api 2).
	Stream []string `json:"stream,omitempty"`
}

// Manifest is a validated plugin.json.
type Manifest struct {
	API         int      `json:"api"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Bar         []Button `json:"bar,omitempty"`
	// Settings are the rows the settings hub draws for the plugin (api 2).
	Settings []Setting `json:"settings,omitempty"`
	Panel    *Panel    `json:"panel,omitempty"`
	Service  *Service  `json:"service,omitempty"`
}

// ValidName reports whether name can be a plugin folder or a button id: one
// plain path segment of lowercase letters, digits and '-', the rule --pack
// uses. The names end up in a path, in a Waybar module name and in the shell
// line Waybar runs on a click, so nothing that needs quoting in any of them
// is accepted.
func ValidName(name string) bool {
	if name == "" || len(name) > maxNameLen || name[0] == '-' {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// Parse reads and validates a plugin.json. It is strict on purpose: a key
// this KaikiDE does not know makes the plugin invalid, so a plugin never
// loads as part of what its author wrote.
func Parse(raw []byte) (Manifest, error) {
	if len(raw) > MaxManifestBytes {
		return Manifest{}, fmt.Errorf("%w: %s is larger than %d KiB", ErrInvalid, ManifestName, MaxManifestBytes>>10)
	}
	var wire struct {
		Manifest
		// Hub tabs are QML that runs in the shell. This KaikiDE does not
		// load them, and must not install one in silence: the user would
		// have agreed to a plan that never named it.
		HubTab json.RawMessage `json:"hub_tab"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return Manifest{}, fmt.Errorf("%w: parse %s: %w", ErrInvalid, ManifestName, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Manifest{}, fmt.Errorf("%w: %s has data after the manifest", ErrInvalid, ManifestName)
	}
	m := wire.Manifest
	switch {
	case m.API < 1:
		return Manifest{}, fmt.Errorf("%w: \"api\" is required (this KaikiDE reads api 1 to %d)", ErrInvalid, API)
	case m.API > API:
		return Manifest{}, fmt.Errorf("%w: needs api %d; this KaikiDE reads api 1 to %d", ErrInvalid, m.API, API)
	case wire.HubTab != nil:
		return Manifest{}, fmt.Errorf("%w: \"hub_tab\" is not supported by this KaikiDE: a plugin adds bar cells, and settings as data", ErrInvalid)
	}
	if err := validateManifest(m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func validateManifest(m Manifest) error {
	if m.Name == "" {
		return fmt.Errorf("%w: \"name\" is required", ErrInvalid)
	}
	if err := checkLabel("name", m.Name, maxTitleLen, ""); err != nil {
		return err
	}
	if err := checkLabel("description", m.Description, maxDescLen, ""); err != nil {
		return err
	}
	if err := validateBar(m); err != nil {
		return err
	}
	if err := validateAPI2(m); err != nil {
		return err
	}
	if err := validatePanel(m.Panel); err != nil {
		return err
	}
	if err := validateService(m.Service); err != nil {
		return err
	}
	return validateSettings(m.Settings)
}

// validateAPI2 refuses the newer slots in a manifest that says it is older.
func validateAPI2(m Manifest) error {
	if m.API >= 2 {
		return nil
	}
	switch {
	case m.Settings != nil:
		return fmt.Errorf("%w: \"settings\" needs api 2", ErrInvalid)
	case m.Panel != nil:
		return fmt.Errorf("%w: \"panel\" needs api 2", ErrInvalid)
	case m.Service != nil:
		return fmt.Errorf("%w: \"service\" needs api 2", ErrInvalid)
	}
	return nil
}

func validateBar(m Manifest) error {
	if len(m.Bar) > maxButtons {
		return fmt.Errorf("%w: more than %d bar buttons", ErrInvalid, maxButtons)
	}
	seen := make(map[string]bool, len(m.Bar))
	for _, b := range m.Bar {
		if err := validateButton(b); err != nil {
			return err
		}
		if m.API < 2 && b.Stream != nil {
			return fmt.Errorf("%w: bar button %s: \"stream\" needs api 2", ErrInvalid, b.ID)
		}
		if seen[b.ID] {
			return fmt.Errorf("%w: bar button id %q is used twice", ErrInvalid, b.ID)
		}
		seen[b.ID] = true
	}
	return nil
}

func validateButton(b Button) error {
	if !ValidName(b.ID) || len(b.ID) > maxIDLen {
		return fmt.Errorf("%w: bar button id %q: use up to %d lowercase letters, digits and '-', starting with a letter or a digit", ErrInvalid, b.ID, maxIDLen)
	}
	where := "bar button " + b.ID + " "
	if err := checkIcon(where+"icon", b.Icon); err != nil {
		return err
	}
	if err := checkLabel(where+"tooltip", b.Tooltip, maxTooltipLen, waybarSpecial); err != nil {
		return err
	}
	if b.Stream != nil {
		if err := checkRun(where+"stream", b.Stream); err != nil || b.Run == nil {
			return err
		}
	}
	return checkRun(where+"run", b.Run)
}

// checkText accepts one line of printable text. Format characters (a
// right-to-left override, a zero-width space) are refused with the control
// characters: the text is printed in the plan the user agrees to, and they
// would let it show something other than what it says.
func checkText(key, value string, limit int, refused string) error {
	if len(value) > limit {
		return fmt.Errorf("%w: %s is longer than %d bytes", ErrInvalid, key, limit)
	}
	if problem := textProblem(value); problem != "" {
		return fmt.Errorf("%w: %s %s", ErrInvalid, key, problem)
	}
	if strings.ContainsAny(value, refused) {
		return fmt.Errorf("%w: %s may not contain any of %s (Waybar reads them)", ErrInvalid, key, refused)
	}
	return nil
}

// checkLabel accepts text that is printed bare in the plan: a name, a
// description, a tooltip.
func checkLabel(key, value string, limit int, refused string) error {
	if err := checkText(key, value, limit, refused); err != nil {
		return err
	}
	if problem := LabelProblem(value); problem != "" {
		return fmt.Errorf("%w: %s %s", ErrInvalid, key, problem)
	}
	return nil
}

func textProblem(value string) string {
	if !utf8.ValidString(value) || strings.ContainsFunc(value, func(r rune) bool { return !isShown(r) }) {
		return "has a control, invisible or unprintable character"
	}
	return ""
}

// LabelProblem says why value may not be printed bare as one line of a
// consent plan, or "" when it may. Besides characters that draw nothing or
// move the cursor it refuses padding, because a run of spaces can push the
// rest of the text onto a terminal row of its own, where it reads as one
// more line of the plan. It is exported so the notes of pack.json, printed
// in the same plan, are held to the rule plugin.json is; a length limit is
// the caller's.
func LabelProblem(value string) string {
	if problem := textProblem(value); problem != "" {
		return problem
	}
	if strings.TrimSpace(value) != value || strings.Contains(value, "  ") {
		return "may not start or end with a space or hold two spaces in a row"
	}
	return ""
}

// isShown reports a character that draws something, or the plain space.
// unicode.IsPrint alone lets through code points that are letters, marks or
// symbols by category and still draw nothing: the Hangul fillers, the
// combining grapheme joiner, the blank Braille pattern.
func isShown(r rune) bool {
	const brailleBlank = '\u2800'
	return unicode.IsPrint(r) && r != brailleBlank && !unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}

// checkIcon accepts a few glyphs. Private-use code points pass because Nerd
// Font icons live there; spaces do not, an icon is one visible mark.
func checkIcon(key, icon string) error {
	n := utf8.RuneCountInString(icon)
	if n < 1 || n > maxIconRunes || !utf8.ValidString(icon) {
		return fmt.Errorf("%w: %s must be 1 to %d characters", ErrInvalid, key, maxIconRunes)
	}
	for _, r := range icon {
		if r == ' ' || (!isShown(r) && !unicode.Is(unicode.Co, r)) {
			return fmt.Errorf("%w: %s has a space or a control, invisible or unprintable character", ErrInvalid, key)
		}
	}
	if strings.ContainsAny(icon, waybarSpecial) {
		return fmt.Errorf("%w: %s may not contain any of %s (Waybar reads them)", ErrInvalid, key, waybarSpecial)
	}
	return nil
}

// checkRun validates an argument list. The program is a bare name, looked up
// in PATH, or a clean absolute path: a relative path would depend on where
// the bar happened to be started.
func checkRun(key string, argv []string) error {
	if len(argv) < 1 || len(argv) > maxArgs {
		return fmt.Errorf("%w: %s must be a list of 1 to %d strings: the program, then its arguments", ErrInvalid, key, maxArgs)
	}
	for _, arg := range argv {
		if err := checkText(key+" argument", arg, maxArgLen, ""); err != nil {
			return err
		}
	}
	prog := argv[0]
	switch {
	case prog == "" || prog[0] == '-':
		return fmt.Errorf("%w: %s: the first item is the program to run, not %q", ErrInvalid, key, prog)
	case strings.Contains(prog, "/") && (!filepath.IsAbs(prog) || filepath.Clean(prog) != prog):
		return fmt.Errorf("%w: %s: program %q must be a bare name or a clean absolute path", ErrInvalid, key, prog)
	}
	return nil
}

// CommandLine prints an argument list for a person to judge. An argument
// that is not made of plain ASCII characters is quoted, so two different
// lists never print the same: ["sh", "-c", "a b"] cannot pass for
// ["sh", "-c", "a", "b"]. Anything outside ASCII is written as an escape, so
// a program name with a look-alike letter (a Cyrillic "a" in "kaiki-ocr")
// does not read as the real one.
func CommandLine(argv []string) string {
	parts := make([]string, len(argv))
	for i, arg := range argv {
		parts[i] = arg
		if arg == "" || strings.ContainsFunc(arg, isNotPlainArgRune) {
			parts[i] = strconv.QuoteToASCII(arg)
		}
	}
	return strings.Join(parts, " ")
}

func isNotPlainArgRune(r rune) bool {
	plain := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("_@%+=:,./-", r)
	return !plain
}
