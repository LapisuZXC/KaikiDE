package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// The kinds of a setting: the hub has a control for each, and no other.
const (
	TypeSwitch = "switch"
	TypeChoice = "choice"
	TypeNumber = "number"
	TypeText   = "text"
)

const (
	maxSettings    = 16
	maxOptions     = 12
	maxNoteLen     = 120
	maxTextValue   = 256
	maxUnitLen     = 12
	maxNumber      = 1_000_000
	maxValuesBytes = 64 << 10
)

var errValuesFile = errors.New("not a file of plugin settings")

// ErrValue reports a value a plugin's setting does not take.
var ErrValue = errors.New("not a value of this setting")

// Setting is one row the hub draws for a plugin. It is data: a plugin brings
// no code into the hub.
type Setting struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	Title string `json:"title"`
	Note  string `json:"note,omitempty"`
	// Default is a bool, a string or a whole number, as Type has it.
	Default any `json:"default"`
	// Options are the values of a choice.
	Options []Option `json:"options,omitempty"`
	// Min, Max, Step and Unit belong to a number.
	Min  *int   `json:"min,omitempty"`
	Max  *int   `json:"max,omitempty"`
	Step int    `json:"step,omitempty"`
	Unit string `json:"unit,omitempty"`
}

// Option is one value of a choice and how it is called.
type Option struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

func validateSettings(rows []Setting) error {
	if len(rows) > maxSettings {
		return fmt.Errorf("%w: more than %d settings", ErrInvalid, maxSettings)
	}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if !validKey(row.Key) {
			return fmt.Errorf("%w: setting key %q: use up to %d lowercase letters, digits and '_', starting with a letter", ErrInvalid, row.Key, maxIDLen)
		}
		if seen[row.Key] {
			return fmt.Errorf("%w: setting key %q is used twice", ErrInvalid, row.Key)
		}
		seen[row.Key] = true
		if err := validateSetting(row); err != nil {
			return err
		}
	}
	return nil
}

func validKey(key string) bool {
	return key != "" && len(key) <= maxIDLen && key[0] >= 'a' && key[0] <= 'z' &&
		!strings.ContainsFunc(key, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' })
}

func validateSetting(row Setting) error {
	where := "setting " + row.Key + " "
	if row.Title == "" {
		return fmt.Errorf("%w: %stitle is required", ErrInvalid, where)
	}
	if err := errors.Join(
		checkLabel(where+"title", row.Title, maxTitleLen, ""),
		checkLabel(where+"note", row.Note, maxNoteLen, ""),
		checkLabel(where+"unit", row.Unit, maxUnitLen, ""),
	); err != nil {
		return err
	}
	if err := validateShape(where, row); err != nil {
		return err
	}
	if err := row.Check(row.Default); err != nil {
		return fmt.Errorf("%w: %sdefault: %w", ErrInvalid, where, err)
	}
	return nil
}

// validateShape holds each type to its own fields: one that another type has
// would be a setting that does not do what its author wrote.
func validateShape(where string, row Setting) error {
	isNumber := row.Min != nil || row.Max != nil || row.Step != 0 || row.Unit != ""
	switch row.Type {
	case TypeSwitch, TypeText:
	case TypeChoice:
		return validateOptions(where, row.Options, isNumber)
	case TypeNumber:
		if row.Options != nil {
			return fmt.Errorf("%w: %soptions belong to a choice", ErrInvalid, where)
		}
		return validateRange(where, row)
	default:
		return fmt.Errorf("%w: %stype %q: use switch, choice, number or text", ErrInvalid, where, row.Type)
	}
	if row.Options != nil || isNumber {
		return fmt.Errorf("%w: %soptions belong to a choice, min, max, step and unit to a number", ErrInvalid, where)
	}
	return nil
}

func validateOptions(where string, options []Option, isNumber bool) error {
	if isNumber {
		return fmt.Errorf("%w: %smin, max, step and unit belong to a number", ErrInvalid, where)
	}
	if len(options) < 2 || len(options) > maxOptions {
		return fmt.Errorf("%w: %soptions: a choice has 2 to %d", ErrInvalid, where, maxOptions)
	}
	seen := make(map[string]bool, len(options))
	for _, o := range options {
		if o.Value == "" || o.Title == "" || seen[o.Value] {
			return fmt.Errorf("%w: %soptions: each has a value of its own and a title", ErrInvalid, where)
		}
		seen[o.Value] = true
		if err := errors.Join(checkLabel(where+"options value", o.Value, maxTitleLen, ""), checkLabel(where+"options title", o.Title, maxTitleLen, "")); err != nil {
			return err
		}
	}
	return nil
}

func validateRange(where string, row Setting) error {
	if row.Min == nil || row.Max == nil || *row.Min >= *row.Max || *row.Min < -maxNumber || *row.Max > maxNumber {
		return fmt.Errorf("%w: %smin and max are required, min below max, within %d", ErrInvalid, where, maxNumber)
	}
	if row.Step < 0 || row.Step > *row.Max-*row.Min {
		return fmt.Errorf("%w: %sstep must fit between min and max", ErrInvalid, where)
	}
	return nil
}

// Check says why value, as encoding/json reads it, is not one of the setting's.
func (row Setting) Check(value any) error {
	switch row.Type {
	case TypeSwitch:
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%w: want true or false", ErrValue)
		}
	case TypeChoice:
		return row.checkChoice(value)
	case TypeNumber:
		n, ok := value.(float64)
		if !ok || n != math.Trunc(n) || n < float64(*row.Min) || n > float64(*row.Max) {
			return fmt.Errorf("%w: want a whole number from %d to %d", ErrValue, *row.Min, *row.Max)
		}
	case TypeText:
		return checkTextValue(value)
	}
	return nil
}

func (row Setting) checkChoice(value any) error {
	names := make([]string, 0, len(row.Options))
	for _, o := range row.Options {
		if value == o.Value {
			return nil
		}
		names = append(names, o.Value)
	}
	return fmt.Errorf("%w: want one of %s", ErrValue, strings.Join(names, ", "))
}

func checkTextValue(value any) error {
	text, ok := value.(string)
	if !ok || utf8.RuneCountInString(text) > maxTextValue || textProblem(text) != "" {
		return fmt.Errorf("%w: want one line of up to %d characters", ErrValue, maxTextValue)
	}
	return nil
}

// Values are the settings of one plugin as its programs get them.
type Values struct {
	// All has every key of the manifest.
	All map[string]any
	// Changed are the keys that hold a value of the user's, in row order.
	Changed []string
}

// ValuesFile holds what the user changed in one plugin's settings. It is not
// in the plugin's folder, which belongs to the pack that installed it, and it
// stays when the plugin goes.
func (s Store) ValuesFile(name string) string {
	return filepath.Join(s.ValuesDir, name+".json")
}

// Values reads the settings of a plugin. With an error it still returns the
// defaults, which a program can run with.
func (s Store) Values(p Plugin) (Values, error) {
	v := Values{All: map[string]any{}}
	own := map[string]any{}
	var err error
	if len(p.Settings) > 0 {
		own, err = s.readValues(p.Name)
	}
	for _, row := range p.Settings {
		v.All[row.Key] = row.Default
		if value, ok := own[row.Key]; ok && row.Check(value) == nil {
			v.All[row.Key] = value
			v.Changed = append(v.Changed, row.Key)
		}
	}
	return v, err
}

func (s Store) readValues(name string) (map[string]any, error) {
	path := filepath.Clean(s.ValuesFile(name))
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Size() > maxValuesBytes {
		return nil, fmt.Errorf("%w: %s is larger than %d KiB", errValuesFile, path, maxValuesBytes>>10)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var own map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(raw), &own); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errValuesFile, path, err)
	}
	if own == nil {
		return nil, fmt.Errorf("%w: %s: want one object", errValuesFile, path)
	}
	return own, nil
}

// SetValues changes settings of a plugin: a value sets, nil goes back to the
// default. One value that does not fit refuses the whole patch. What the file
// holds beyond the manifest stays: another version of the plugin may use it.
func (s Store) SetValues(name string, patch map[string]any) error {
	p, err := s.Find(name)
	if err != nil {
		return err
	}
	if err := s.CheckValues(p, patch); err != nil {
		return err
	}
	own, err := s.readValues(name)
	if errors.Is(err, errValuesFile) && resetsAll(p, patch) {
		// Nothing of the file is in force, and the user asked for the defaults.
		own, err = map[string]any{}, nil
	}
	if err != nil {
		return err
	}
	for key, value := range patch {
		if value == nil {
			delete(own, key)
		} else {
			own[key] = value
		}
	}
	return s.writeValues(name, own)
}

func resetsAll(p Plugin, patch map[string]any) bool {
	for _, row := range p.Settings {
		if value, ok := patch[row.Key]; !ok || value != nil {
			return false
		}
	}
	return true
}

// CheckValues says why SetValues would refuse the patch.
func (s Store) CheckValues(p Plugin, patch map[string]any) error {
	if p.State == StateInvalid {
		return fmt.Errorf("%w: %s: %s", ErrInvalid, p.Name, p.Error)
	}
	for key, value := range patch {
		i := slices.IndexFunc(p.Settings, func(row Setting) bool { return row.Key == key })
		if i < 0 {
			return fmt.Errorf("%w: %s has no setting %q", ErrValue, p.Name, key)
		}
		if value == nil {
			continue
		}
		if err := p.Settings[i].Check(value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	return nil
}

func (s Store) writeValues(name string, own map[string]any) error {
	if len(own) == 0 {
		if err := os.Remove(s.ValuesFile(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(own, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.ValuesFile(name), append(raw, '\n'))
}
