// Package targets reads targets.json, the theme targets a user or a pack
// declares. The theme engine applies it and the plan of kaiki pack apply shows
// it, so both read it here: the plan must not miss a command that would run.
package targets

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// ErrInvalid reports a malformed targets.json or an unusable target in it.
var ErrInvalid = errors.New("invalid declarative target")

// Spec defines a user-configured theme target in ~/.config/kaiki/targets.json.
type Spec struct {
	Name      string   `json:"name"`
	Template  string   `json:"template"`
	Output    string   `json:"output"`
	IfBin     string   `json:"if_bin,omitempty"`
	IfPath    string   `json:"if_path,omitempty"`
	ReloadCmd []string `json:"reload_cmd,omitempty"`
}

// FontApp is a program that asks for fonts by name and is given the theme's.
type FontApp struct {
	// Program is the file name of the program's real executable.
	Program string `json:"program"`
	// UI and Mono name fonts this program asks for beyond the common ones.
	UI   []string `json:"ui,omitempty"`
	Mono []string `json:"mono,omitempty"`
}

// Check says why the entry cannot be used.
func (a FontApp) Check() error {
	if !isPlainName(a.Program) || strings.Contains(a.Program, "/") {
		return fmt.Errorf("%w: font_apps: program %q must be the file name of an executable", ErrInvalid, a.Program)
	}
	for _, family := range slices.Concat(a.UI, a.Mono) {
		if !isPlainName(family) {
			return fmt.Errorf("%w: font_apps: %s: font name %q", ErrInvalid, a.Program, family)
		}
	}
	return nil
}

func isPlainName(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsFunc(s, unicode.IsControl)
}

// File is targets.json: switches for the built-in targets, the targets the
// user declares, and the programs whose fonts follow the theme.
type File struct {
	Builtin  map[string]bool `json:"builtin"`
	Targets  []Spec          `json:"targets"`
	FontApps []FontApp       `json:"font_apps"`
}

// Parse reads the content of a targets.json.
func Parse(raw []byte) (File, error) {
	var file File
	if err := json.Unmarshal(raw, &file); err != nil {
		return File{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return file, nil
}

// ExpandPath turns a path of targets.json, absolute or starting with ~/, into
// a clean absolute one.
func ExpandPath(homeDir, raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return "", fmt.Errorf("%w: empty or multi-line path", ErrInvalid)
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		if homeDir == "" {
			return "", fmt.Errorf("%w: cannot expand ~ without HomeDir", ErrInvalid)
		}
		return filepath.Clean(filepath.Join(homeDir, strings.TrimPrefix(raw, "~"))), nil
	}
	if !filepath.IsAbs(raw) {
		return "", fmt.Errorf("%w: path %q must be absolute or start with ~/", ErrInvalid, raw)
	}
	return filepath.Clean(raw), nil
}
