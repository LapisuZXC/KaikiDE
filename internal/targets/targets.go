// Package targets reads targets.json, the theme targets a user or a pack
// declares. The theme engine applies it and the plan of kaiki pack apply shows
// it, so both read it here: the plan must not miss a command that would run.
package targets

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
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

// File is targets.json: switches for the built-in targets and the targets the
// user declares.
type File struct {
	Builtin map[string]bool `json:"builtin"`
	Targets []Spec          `json:"targets"`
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
