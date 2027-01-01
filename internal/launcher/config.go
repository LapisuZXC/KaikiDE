package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// FileName is the settings file, in ~/.config/kaiki.
const FileName = "launcher.json"

// ErrInvalidFile reports a launcher.json that does not parse or says something
// the launcher does not know.
var ErrInvalidFile = errors.New("invalid launcher settings file")

var errBadLines = errors.New("lines")

// Branch is a group of lines the launcher may greet with. A branch is drawn first, by weight; of
// its lines the first is the usual one.
type Branch struct {
	Weight int      `json:"weight"`
	Lines  []string `json:"lines"`
}

// Config is launcher.json.
type Config struct {
	// First lists application ids in the order they take the first places.
	First []string `json:"first"`
	// Hidden lists the ids that are not shown.
	Hidden []string `json:"hidden"`
	// Marks gives an application another mark: the name of one, or a drawing.
	Marks map[string]MarkChoice `json:"marks"`
	// Lines replaces the lines under the eyes.
	Lines []Branch `json:"lines"`
}

// MarkChoice is a mark in launcher.json: "globe", or eleven rows of "." and "#".
type MarkChoice struct {
	name string
	mark Mark
}

// UnmarshalJSON reads either form.
func (c *MarkChoice) UnmarshalJSON(raw []byte) error {
	if json.Unmarshal(raw, &c.name) == nil && c.name != "" {
		return nil
	}
	var rows []string
	if err := json.Unmarshal(raw, &rows); err != nil {
		return fmt.Errorf("%w: give a name or a list of rows", errBadMark)
	}
	var err error
	c.mark, err = parseMark(rows)
	return err
}

// defaultLines is the question under the eyes, asked of someone else each time.
func defaultLines() []Branch {
	return []Branch{
		{5, []string{"What do you need?", "Do you need something again?", "Are you sure this is the one you need?", "What do you really need?"}},
		{4, []string{"What do we need?", "Will this be enough for us?", "We don't need anything else, do we?", "What are we looking for here?"}},
		{3, []string{"What do they need?", "Do they need something again?", "What do they need from us?", "Is this not enough for them?"}},
		{1, []string{"What do I need?", "I don't need anything.", "Guess what I need."}},
		{1, []string{"What does she need?", "She needs you to need something.", "Don't ask what she needs."}},
		{1, []string{"Who needs this?", "Nobody needs this.", "There is nobody here. What do they need?"}},
	}
}

// loadConfig reads launcher.json. Without one, and with a broken one, it is empty.
func loadConfig(file string, marks map[string]Mark) (Config, error) {
	raw, err := os.ReadFile(filepath.Clean(file))
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read launcher settings: %w", err)
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return Config{}, fmt.Errorf("%w: %s: %w", ErrInvalidFile, file, err)
	}
	if err := c.validate(marks); err != nil {
		return Config{}, fmt.Errorf("%w: %s: %w", ErrInvalidFile, file, err)
	}
	return c, nil
}

func (c *Config) validate(marks map[string]Mark) error {
	for id, m := range c.Marks {
		if _, ok := marks[m.name]; m.name != "" && !ok {
			return fmt.Errorf("marks: %s: %w: %q", id, errBadMark, m.name)
		}
	}
	for i, b := range c.Lines {
		if b.Weight < 0 {
			return fmt.Errorf("%w: branch %d: weight %d is below 0", errBadLines, i+1, b.Weight)
		}
		if b.Weight == 0 {
			c.Lines[i].Weight = 1
		}
		if len(b.Lines) == 0 || slices.ContainsFunc(b.Lines, func(l string) bool { return strings.TrimSpace(l) == "" }) {
			return fmt.Errorf("%w: branch %d has an empty line or none", errBadLines, i+1)
		}
	}
	return nil
}
