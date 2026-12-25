package theme

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/targets"
)

// FontAppsStatus is what targets.json says about the fonts of other apps, and
// the open programs that could be added.
type FontAppsStatus struct {
	Path string `json:"path"`
	// FileError says why targets.json is not in effect.
	FileError       string        `json:"file_error,omitempty"`
	Apps            []FontAppInfo `json:"apps"`
	Open            []OpenProgram `json:"open"`
	LearnHarness    AppSwitch     `json:"learnharness"`
	TelegramRestart AppSwitch     `json:"telegram_restart"`
}

// FontAppInfo is one entry of font_apps; Error says why it has no effect.
type FontAppInfo struct {
	targets.FontApp
	Error string `json:"error,omitempty"`
}

// OpenProgram is a program with a window, and the classes of its windows: one
// program may run several apps, as the system's Electron does.
type OpenProgram struct {
	Program string   `json:"program"`
	Windows []string `json:"windows"`
}

// AppSwitch is a built-in target for one app.
type AppSwitch struct {
	On bool `json:"on"`
	// Available is false while the app is not installed.
	Available bool `json:"available"`
}

// FontAppsPatch names only what changes.
type FontAppsPatch struct {
	Add             string `json:"add,omitempty"`
	Remove          string `json:"remove,omitempty"`
	LearnHarness    *bool  `json:"learnharness,omitempty"`
	TelegramRestart *bool  `json:"telegram_restart,omitempty"`
}

// FontApps reads the status; a broken targets.json is part of it, not an error.
func (s *Service) FontApps(ctx context.Context) FontAppsStatus {
	env := targetEnv{deps: s.deps}
	st := FontAppsStatus{Path: s.targetsPath(), Apps: []FontAppInfo{}}
	file, err := readTargetsFile(env)
	if err != nil {
		st.FileError = err.Error()
	}
	for _, app := range file.FontApps {
		info := FontAppInfo{FontApp: app}
		if err := app.Check(); err != nil {
			info.Error = err.Error()
		}
		st.Apps = append(st.Apps, info)
	}
	st.LearnHarness = AppSwitch{On: file.BuiltinOn(learnHarnessTarget{}.Name()), Available: learnHarnessTarget{}.Available(env)}
	st.TelegramRestart = AppSwitch{On: file.BuiltinOn(telegramRestartTarget{}.Name()), Available: env.hasBin("Telegram")}
	st.Open = s.openPrograms(ctx, file.FontApps)
	return st
}

func (s *Service) targetsPath() string {
	return filepath.Join(s.deps.ConfigDir, "kaiki", "targets.json")
}

// openPrograms lists the programs with a window that are not in listed, less
// those the list is wrong for.
func (s *Service) openPrograms(ctx context.Context, listed []targets.FontApp) []OpenProgram {
	out := []OpenProgram{}
	if s.deps.Hypr == nil {
		return out
	}
	windows, err := s.deps.Hypr.Clients(ctx)
	if err != nil {
		return out // the names can still be typed
	}
	classes := map[string][]string{}
	for _, w := range windows {
		if name := programOf(s.deps.ProcDir, w.PID); name != "" && !notForFontApps(name) {
			classes[name] = append(classes[name], w.Class)
		}
	}
	for _, app := range listed {
		delete(classes, app.Program)
	}
	for name, c := range classes {
		slices.Sort(c)
		out = append(out, OpenProgram{Program: name, Windows: slices.Compact(c)})
	}
	slices.SortFunc(out, func(a, b OpenProgram) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Program), strings.ToLower(b.Program)), strings.Compare(a.Program, b.Program))
	})
	return out
}

// programOf is the file name of a process's executable, or "".
func programOf(procDir string, pid int) string {
	exe, err := os.Readlink(filepath.Join(procDir, strconv.Itoa(pid), "exe"))
	if err != nil {
		return ""
	}
	// The kernel marks a program that was updated while it runs.
	return filepath.Base(strings.TrimSuffix(exe, " (deleted)"))
}

// notForFontApps tells the programs not to offer: those that get the font in
// another way, and those that show documents and pages with fonts of their own.
func notForFontApps(program string) bool {
	switch program {
	case "Telegram", "learnharness", "kitty", "quickshell", "qs",
		"chromium", "chrome", "brave", "firefox", "librewolf", "vivaldi-bin",
		"zathura", "evince", "papers", "okular", "soffice.bin", "DesktopEditors":
		return true
	}
	return false
}

// SetFontApps saves a patch in targets.json and puts it in force. The rest of
// the file, unknown keys included, is the user's and stays. Telegram is not
// restarted here: that waits for the next change of the font.
func (s *Service) SetFontApps(ctx context.Context, p FontAppsPatch) (FontAppsStatus, error) {
	if s.deps.ConfigDir == "" {
		return FontAppsStatus{}, fmt.Errorf("%w: no config directory", ErrInvalidTarget)
	}
	file, err := s.saveFontApps(p)
	if err != nil {
		return FontAppsStatus{}, err
	}
	id, err := s.CurrentID()
	if err != nil {
		return FontAppsStatus{}, err
	}
	resolved, err := s.Load(id)
	if err != nil {
		return FontAppsStatus{}, err
	}
	env := s.buildTargetEnv(resolved, s.LoadState())
	for _, r := range runTargets(ctx, switchBuiltins(file, []target{fontconfigTarget{}, learnHarnessTarget{}}), resolved, env, false) {
		if r.Status == "failed" {
			return FontAppsStatus{}, fmt.Errorf("%w: %s: %s", ErrTargetFailed, r.Name, r.Error)
		}
	}
	return s.FontApps(ctx), nil
}

func (s *Service) saveFontApps(p FontAppsPatch) (targetsFile, error) {
	raw, err := os.ReadFile(s.targetsPath())
	if errors.Is(err, os.ErrNotExist) {
		raw = []byte("{}")
	} else if err != nil {
		return targetsFile{}, fmt.Errorf("read targets.json: %w", err)
	}
	cur, err := targets.Parse(raw)
	if err != nil {
		return targetsFile{}, fmt.Errorf("%s is left as it is: %w", s.targetsPath(), err)
	}
	next, err := patchFontApps(raw, p)
	if err != nil {
		return targetsFile{}, err
	}
	file, err := targets.Parse(next)
	if err != nil {
		return targetsFile{}, err
	}
	// As every settings write: a patch that changes nothing leaves the file.
	if reflect.DeepEqual(cur, file) {
		return cur, nil
	}
	return file, writeFileAtomic(s.targetsPath(), next)
}

// patchFontApps edits the JSON piece by piece, so it keeps what this version
// does not know.
func patchFontApps(raw []byte, p FontAppsPatch) ([]byte, error) {
	var doc, builtin map[string]json.RawMessage
	var apps []json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTarget, err)
	}
	if doc == nil {
		doc = map[string]json.RawMessage{}
	}
	for key, dst := range map[string]any{"builtin": &builtin, "font_apps": &apps} {
		if len(doc[key]) == 0 {
			continue
		}
		if err := json.Unmarshal(doc[key], dst); err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrInvalidTarget, key, err)
		}
	}
	apps, err := patchAppList(apps, p)
	if err != nil {
		return nil, err
	}
	if builtin == nil {
		builtin = map[string]json.RawMessage{}
	}
	for name, on := range map[string]*bool{learnHarnessTarget{}.Name(): p.LearnHarness, telegramRestartTarget{}.Name(): p.TelegramRestart} {
		if on != nil {
			builtin[name] = json.RawMessage(strconv.FormatBool(*on))
		}
	}
	return encodeTargets(doc, builtin, apps)
}

func patchAppList(apps []json.RawMessage, p FontAppsPatch) ([]json.RawMessage, error) {
	names := func(program string) func(json.RawMessage) bool {
		return func(entry json.RawMessage) bool {
			var app targets.FontApp
			return json.Unmarshal(entry, &app) == nil && app.Program == program
		}
	}
	if p.Remove != "" {
		apps = slices.DeleteFunc(apps, names(p.Remove))
	}
	if p.Add == "" || slices.ContainsFunc(apps, names(p.Add)) {
		return apps, nil
	}
	app := targets.FontApp{Program: p.Add}
	if err := app.Check(); err != nil {
		return nil, err
	}
	entry, err := encodeJSON(app)
	if err != nil {
		return nil, err
	}
	return append(apps, entry), nil
}

func encodeTargets(doc, builtin map[string]json.RawMessage, apps []json.RawMessage) ([]byte, error) {
	var err error
	if len(builtin) > 0 {
		if doc["builtin"], err = encodeJSON(builtin); err != nil {
			return nil, err
		}
	}
	if len(apps) == 0 {
		delete(doc, "font_apps")
	} else if doc["font_apps"], err = encodeJSON(apps); err != nil {
		return nil, err
	}
	return encodeJSON(doc)
}

// encodeJSON writes "&" and "<" as they are, for a file people read.
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode targets.json: %w", err)
	}
	return buf.Bytes(), nil
}
