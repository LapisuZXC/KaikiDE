// Package hypridle renders ~/.config/hypr/hypridle.conf from the idle
// timeouts and tells a file KaikiDE generates from one the user wrote. Both
// `kaiki deploy apply` and the desktop settings write the file, so the
// template, the marker and the rule for "whose file is it" live here once.
package hypridle

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/layout"
)

// Marker starts the first line of a hypridle.conf KaikiDE generated. A file
// without it is the user's and is never written. The list of files a user
// may edit tells the two apart by the same text.
const Marker = layout.HypridleMarker

const templateName = "hypridle.conf.tmpl"

// Timeouts are the idle times in seconds; 0 means never.
type Timeouts struct {
	// Lock is when the session locks.
	Lock int
	// DPMS is when the screens switch off.
	DPMS int
	// Suspend is when the machine suspends.
	Suspend int
}

// DefaultTimeouts are the times KaikiDE ships: lock at 5 min, screens off 30 s
// later, suspend at 15 min.
func DefaultTimeouts() Timeouts {
	return Timeouts{Lock: 300, DPMS: 330, Suspend: 900}
}

// TemplateOverride is where a user's own template goes under configDir ($XDG_CONFIG_HOME).
func TemplateOverride(configDir string) string {
	return filepath.Join(configDir, "kaiki", "templates", templateName)
}

// loadTemplate returns the user's template when there is one, else the
// embedded one, and the path it came from ("" for the embedded one).
func loadTemplate(configDir string) (text []byte, path string, err error) {
	if configDir != "" {
		override := TemplateOverride(configDir)
		raw, readErr := os.ReadFile(filepath.Clean(override))
		if readErr == nil {
			return raw, override, nil
		}
		if !errors.Is(readErr, fs.ErrNotExist) {
			return nil, "", fmt.Errorf("read user hypridle template: %w", readErr)
		}
	}
	raw, err := configs.Templates.ReadFile("templates/" + templateName)
	if err != nil {
		return nil, "", fmt.Errorf("read embedded hypridle template: %w", err)
	}
	return raw, "", nil
}

// Render returns hypridle.conf for the timeouts, from the user's template
// under configDir when there is one.
func Render(configDir string, t Timeouts) ([]byte, error) {
	text, path, err := loadTemplate(configDir)
	if err != nil {
		return nil, err
	}
	name := fallback(path, templateName)
	tmpl, err := template.New(templateName).Option("missingkey=error").Parse(string(text))
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, struct{ Idle Timeouts }{t}); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return out.Bytes(), nil
}

// Generated reports whether KaikiDE may write the hypridle.conf at confPath:
// there is none yet, or the one there carries the marker. A file that cannot
// be read cannot be shown to be KaikiDE's.
func Generated(confPath string) bool {
	raw, err := os.ReadFile(filepath.Clean(confPath))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	return strings.Contains(string(raw), Marker)
}

// UserManaged names the file of the user's that decides the idle timeouts
// instead of KaikiDE's settings: a hypridle.conf at confPath without the
// marker, or a template of their own that reads no setting. "" means KaikiDE
// generates the file from the settings.
func UserManaged(configDir, confPath string) string {
	if !Generated(confPath) {
		return confPath
	}
	if text, path, tmplErr := loadTemplate(configDir); tmplErr == nil && path != "" && !bytes.Contains(text, []byte("{{")) {
		return path
	}
	return ""
}

func fallback(val, def string) string {
	if val != "" {
		return val
	}
	return def
}
