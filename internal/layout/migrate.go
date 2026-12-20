package layout

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/google/renameio/v2"
	"gopkg.in/yaml.v3"
)

// Copy records one legacy file copied to its new place.
type Copy struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Report lists what Migrate copied and what it could not.
type Report struct {
	Copied   []Copy   `json:"copied"`
	Warnings []string `json:"warnings"`
}

type move struct {
	from, to string
	yaml     bool
}

// legacyMoves lists every file whose home changed in 0.2. Releases up to 0.1
// kept state and the overlay settings in the cache and two settings files in YAML.
func legacyMoves(d Dirs) []move {
	return []move{
		{from: join(d.Cache, "state.json"), to: join(d.State, "state.json")},
		{from: join(d.Cache, "pomodoro.json"), to: join(d.State, "pomodoro.json")},
		{from: join(d.Cache, "calendar.json"), to: join(d.State, "calendar.json")},
		{from: join(d.Data, "written.json"), to: join(d.State, "written.json")},
		{from: join(d.Cache, "overlay.json"), to: join(d.Config, "overlay.json")},
		{from: join(d.Config, "targets.yaml"), to: join(d.Config, "targets.json"), yaml: true},
		{from: join(d.Config, "local.yaml"), to: join(d.Config, "local.json"), yaml: true},
	}
}

func join(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}

// Migrate copies files from the 0.1 layout to the XDG layout. It copies a file
// only when the new one does not exist yet and never deletes the old copy, so
// it is idempotent and a downgrade still finds its files. A file it cannot
// copy is reported as a warning, never as a failure: a stale layout must not
// keep the desktop from starting.
func Migrate(d Dirs) Report {
	var rep Report
	for _, m := range legacyMoves(d) {
		copied, err := m.run()
		if err != nil {
			rep.Warnings = append(rep.Warnings, err.Error())
			continue
		}
		if copied {
			rep.Copied = append(rep.Copied, Copy{From: m.from, To: m.to})
		}
	}
	return rep
}

func (m move) run() (bool, error) {
	if m.from == "" || m.to == "" || exists(m.to) {
		return false, nil
	}
	raw, err := m.payload()
	if raw == nil || err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(m.to), 0o700); err != nil {
		return false, fmt.Errorf("create %s: %w", filepath.Dir(m.to), err)
	}
	if err := renameio.WriteFile(m.to, raw, 0o600); err != nil {
		return false, fmt.Errorf("write %s: %w", m.to, err)
	}
	return true, nil
}

// exists treats anything but a clean "not found" as present, so an unreadable
// new file is left alone rather than replaced.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// payload returns the bytes to write, or nil when there is no legacy file.
func (m move) payload() ([]byte, error) {
	raw, err := os.ReadFile(filepath.Clean(m.from))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", m.from, err)
	}
	if !m.yaml {
		return raw, nil
	}
	out, err := YAMLToJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("convert %s to %s: %w; convert it by hand", m.from, m.to, err)
	}
	return out, nil
}

// YAMLToJSON converts a YAML document to indented JSON. An empty document
// becomes an empty object, so a blank settings file stays a valid one.
func YAMLToJSON(raw []byte) ([]byte, error) {
	var doc any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse YAML: %w", err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	out, err := json.MarshalIndent(stringKeys(doc), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode JSON: %w", err)
	}
	return append(out, '\n'), nil
}

// stringKeys rewrites YAML mappings with non-string keys (such as `1: a`),
// which encoding/json cannot encode, into string-keyed objects.
func stringKeys(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, item := range t {
			t[k] = stringKeys(item)
		}
		return t
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[fmt.Sprint(k)] = stringKeys(item)
		}
		return out
	case []any:
		for i, item := range t {
			t[i] = stringKeys(item)
		}
		return t
	default:
		return v
	}
}
