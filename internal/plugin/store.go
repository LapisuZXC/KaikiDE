package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

// Plugin states, as kaiki plugin list and v1/plugins.list report them.
const (
	StateEnabled  = "enabled"
	StateDisabled = "disabled"
	StateInvalid  = "invalid"
)

// BarGroup is the Waybar group that holds every plugin button; BarFileName
// is the generated file that defines it, which the bar config includes.
const (
	BarGroup    = "group/kaiki-plugins"
	BarFileName = "waybar-plugins.jsonc"
)

var (
	// ErrNotFound reports a plugin or a button that is not installed.
	ErrNotFound = errors.New("no such plugin")
	// ErrDisabled reports a plugin switched off with kaiki plugin disable.
	ErrDisabled = errors.New("plugin is disabled")

	errSettingsShape = errors.New(`want one object, {"disabled": [names]}`)
)

// Plugin is one folder of the plugins directory. An invalid one is listed
// with its error and without buttons: nothing is loaded from it.
type Plugin struct {
	// Name is the folder name, the one the commands take.
	Name string `json:"name"`
	// Title is the manifest's "name", for people.
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	State       string   `json:"state"`
	Dir         string   `json:"dir"`
	Manifest    string   `json:"manifest"`
	Error       string   `json:"error,omitempty"`
	Bar         []Button `json:"bar,omitempty"`
	// Settings are the rows of the manifest; Store.Values has their values.
	Settings []Setting `json:"settings,omitempty"`
	Panel    *Panel    `json:"panel,omitempty"`
	Service  *Service  `json:"service,omitempty"`
}

// Store is the plugins of one user.
type Store struct {
	// Dir holds one folder per plugin.
	Dir string
	// Settings is plugins.json, the set of disabled plugins.
	Settings string
	// BarFile is the generated Waybar file.
	BarFile string
	// ValuesDir holds what the user changed in the plugins' settings.
	ValuesDir string
}

// NewStore places the store in KaikiDE's config directory (~/.config/kaiki).
func NewStore(kaikiConfigDir string) Store {
	return Store{
		Dir:       filepath.Join(kaikiConfigDir, "plugins"),
		Settings:  filepath.Join(kaikiConfigDir, "plugins.json"),
		BarFile:   filepath.Join(kaikiConfigDir, "generated", BarFileName),
		ValuesDir: filepath.Join(kaikiConfigDir, "plugin-settings"),
	}
}

type settingsFile struct {
	Disabled []string `json:"disabled"`
}

// readDisabled reads plugins.json. A file that does not parse is an error
// for every caller: treating it as empty would switch disabled plugins on.
func (s Store) readDisabled() ([]string, error) {
	raw, err := os.ReadFile(filepath.Clean(s.Settings))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", s.Settings, err)
	}
	// Strict, like the manifest: "null" or a misspelt key is valid JSON
	// that would otherwise read as "nothing is disabled".
	var file *settingsFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.Settings, err)
	}
	if _, err := dec.Token(); file == nil || !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse %s: %w", s.Settings, errSettingsShape)
	}
	return file.Disabled, nil
}

// List reads every folder of the plugins directory, sorted by name.
func (s Store) List() ([]Plugin, error) {
	disabled, err := s.readDisabled()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Clean(s.Dir))
	if errors.Is(err, fs.ErrNotExist) {
		return []Plugin{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", s.Dir, err)
	}
	list := make([]Plugin, 0, len(entries))
	for _, e := range entries {
		// Loose files are not plugins; a symlink is listed, as invalid, so
		// its owner learns why it does not load.
		if e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		list = append(list, s.read(e, disabled))
	}
	return list, nil
}

func (s Store) read(e fs.DirEntry, disabled []string) Plugin {
	dir := filepath.Join(s.Dir, e.Name())
	p := Plugin{Name: e.Name(), State: StateInvalid, Dir: dir, Manifest: filepath.Join(dir, ManifestName)}
	m, err := readManifest(e, p.Manifest)
	if err == nil {
		err = checkPanelFile(dir, m.Panel)
	}
	if err != nil {
		p.Error = strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ")
		return p
	}
	p.Title, p.Description, p.Bar, p.Settings, p.Panel, p.Service = m.Name, m.Description, m.Bar, m.Settings, m.Panel, m.Service
	p.State = StateEnabled
	if slices.Contains(disabled, p.Name) {
		p.State = StateDisabled
	}
	return p
}

// readManifest loads plugin.json from a real folder with a valid name. A
// symlinked folder or manifest is refused: the folder is what was installed
// and agreed to, and a link says something else.
func readManifest(e fs.DirEntry, path string) (Manifest, error) {
	switch {
	case !ValidName(e.Name()):
		return Manifest{}, fmt.Errorf("%w: a plugin folder is named with lowercase letters, digits and '-'", ErrInvalid)
	case e.Type()&fs.ModeSymlink != 0:
		return Manifest{}, fmt.Errorf("%w: the folder is a symlink; a plugin must be a real folder", ErrInvalid)
	case !e.IsDir():
		return Manifest{}, fmt.Errorf("%w: not a folder", ErrInvalid)
	}
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Manifest{}, fmt.Errorf("%w: no %s", ErrInvalid, ManifestName)
	case err != nil:
		return Manifest{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	case !info.Mode().IsRegular():
		return Manifest{}, fmt.Errorf("%w: %s is a symlink or not a regular file", ErrInvalid, ManifestName)
	case info.Size() > MaxManifestBytes:
		return Manifest{}, fmt.Errorf("%w: %s is larger than %d KiB", ErrInvalid, ManifestName, MaxManifestBytes>>10)
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return Parse(raw)
}

// Find returns the plugin in the folder called name. The name is matched
// against the folder listing, never joined into a path, so "../x" finds
// nothing.
func (s Store) Find(name string) (Plugin, error) {
	list, err := s.List()
	if err != nil {
		return Plugin{}, err
	}
	for _, p := range list {
		if p.Name == name {
			return p, nil
		}
	}
	return Plugin{}, fmt.Errorf("%w: %q is not in %s", ErrNotFound, name, s.Dir)
}

// SetEnabled switches a plugin on or off by recording it in plugins.json.
// An invalid plugin can be switched too: off is the way out of a broken one.
func (s Store) SetEnabled(name string, on bool) error {
	if _, err := s.Find(name); err != nil {
		return err
	}
	unlock, err := dirlock.Lock(s.Settings)
	if err != nil {
		return err
	}
	defer unlock()
	disabled, err := s.readDisabled()
	if err != nil {
		return err
	}
	disabled = slices.DeleteFunc(disabled, func(d string) bool { return d == name })
	if !on {
		disabled = append(disabled, name)
	}
	return s.writeDisabled(disabled)
}

// Disabled is the set of plugins that are switched off, those that are not
// installed included.
func (s Store) Disabled() ([]string, error) { return s.readDisabled() }

// Switch takes the names in on out of the disabled set and adds those in off,
// installed or not: a pack is switched while its files come and go. A set that
// ends up empty needs no file.
func (s Store) Switch(on, off []string) error {
	unlock, err := dirlock.Lock(s.Settings)
	if err != nil {
		return err
	}
	defer unlock()
	was, err := s.readDisabled()
	if err != nil {
		return err
	}
	disabled := slices.DeleteFunc(slices.Clone(was), func(d string) bool { return slices.Contains(on, d) })
	for _, name := range off {
		if !slices.Contains(disabled, name) {
			disabled = append(disabled, name)
		}
	}
	if slices.Equal(was, disabled) {
		return nil
	}
	// A link is the user's, and so is the file it leads to.
	if info, err := os.Lstat(s.Settings); len(disabled) == 0 && err == nil && info.Mode().IsRegular() {
		return os.Remove(s.Settings)
	}
	return s.writeDisabled(disabled)
}

func (s Store) writeDisabled(disabled []string) error {
	slices.Sort(disabled)
	if disabled == nil {
		disabled = []string{}
	}
	raw, err := json.MarshalIndent(settingsFile{Disabled: slices.Compact(disabled)}, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.Settings, append(raw, '\n'))
}

// Cell returns an enabled plugin and one of its bar cells, read from the
// manifest as it is now. Only a plugin that validates and is enabled has
// commands; the names are matched against the folder listing, never joined
// into a path.
func (s Store) Cell(name, id string) (Plugin, Button, error) {
	p, err := s.Find(name)
	if err != nil {
		return Plugin{}, Button{}, err
	}
	switch p.State {
	case StateInvalid:
		return Plugin{}, Button{}, fmt.Errorf("%w: %s: %s", ErrInvalid, name, p.Error)
	case StateDisabled:
		return Plugin{}, Button{}, fmt.Errorf("%w: %s (kaiki plugin enable %s)", ErrDisabled, name, name)
	}
	for _, b := range p.Bar {
		if b.ID == id {
			return p, b, nil
		}
	}
	return Plugin{}, Button{}, fmt.Errorf("%w: plugin %s has no bar button %q", ErrNotFound, name, id)
}

// SyncBar rewrites the Waybar file from the enabled plugins and reports
// whether it changed. It writes the file even with no plugins, as an empty
// group, so the include in the bar config always finds it.
func (s Store) SyncBar() (bool, error) {
	unlock, err := dirlock.Lock(s.Settings)
	if err != nil {
		return false, err
	}
	defer unlock()
	list, err := s.List()
	if err != nil {
		return false, err
	}
	want := RenderBar(list)
	if have, err := os.ReadFile(filepath.Clean(s.BarFile)); err == nil && bytes.Equal(have, want) {
		return false, nil
	}
	return true, writeAtomic(s.BarFile, want)
}

type barGroup struct {
	Orientation string   `json:"orientation"`
	Modules     []string `json:"modules"`
}

type barModule struct {
	Format  string `json:"format"`
	Tooltip string `json:"tooltip-format,omitempty"`
	OnClick string `json:"on-click,omitempty"`
	// Exec and ReturnType make a live cell: its texts come as JSON lines.
	Exec       string `json:"exec,omitempty"`
	ReturnType string `json:"return-type,omitempty"`
}

const barHeader = "// Auto-generated by kaiki from the plugins in ~/.config/kaiki/plugins. Do not edit:\n" +
	"// it is rewritten when a plugin is installed, removed, enabled or disabled.\n"

// RenderBar writes the Waybar modules of the enabled plugins: one group and
// one custom module per button. Nothing a plugin wrote reaches a shell line:
// a click runs "kaiki plugin run <plugin> <id>" and a live cell "kaiki plugin
// stream <plugin> <id>", two validated names, and kaiki looks the program up in the manifest. The module name joins them
// with '_', which neither may contain, so two buttons never share a name.
func RenderBar(plugins []Plugin) []byte {
	group := barGroup{Orientation: "inherit", Modules: []string{}}
	var modules []string
	for _, p := range plugins {
		if p.State != StateEnabled {
			continue
		}
		for _, b := range p.Bar {
			key := "custom/" + p.Name + "_" + b.ID
			group.Modules = append(group.Modules, key)
			modules = append(modules, jsonMember(key, moduleOf(p, b)))
		}
	}
	members := append([]string{jsonMember(BarGroup, group)}, modules...)
	return []byte(barHeader + "{\n" + strings.Join(members, ",\n") + "\n}\n")
}

func moduleOf(p Plugin, b Button) barModule {
	m := barModule{}
	if b.Run != nil {
		m.OnClick = "kaiki plugin run " + p.Name + " " + b.ID
	}
	if b.Stream != nil {
		// Icon and tooltip are in what kaiki prints.
		m.Format, m.Exec, m.ReturnType = "{}", "kaiki plugin stream "+p.Name+" "+b.ID, "json"
		return m
	}
	m.Format, m.Tooltip = b.Icon, b.Tooltip
	if m.Tooltip == "" {
		m.Tooltip = waybarLiteral(p.Title)
	}
	return m
}

// waybarLiteral makes a plugin's name literal in "tooltip-format". A tooltip
// of its own never needs it: validation refuses these characters there. A
// name may hold them ("R&D"), and Waybar would read braces as format fields
// and the rest as Pango markup; on a format error it drops the label too.
func waybarLiteral(text string) string {
	return strings.NewReplacer("{", "{{", "}", "}}").Replace(EscapeMarkup(text))
}

// jsonMember renders one member of the top-level object. The members are
// written one by one to keep the group first and the buttons in order,
// which a Go map would not.
func jsonMember(key string, value any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// The file is not HTML; without this "&" and "<" would be written as
	// \u0026 escapes, which reads worse and means the same.
	enc.SetEscapeHTML(false)
	enc.SetIndent("  ", "  ")
	// A string, a string list and two flat structs cannot fail to encode.
	_ = enc.Encode(value)
	k, _ := json.Marshal(key)
	return "  " + string(k) + ": " + strings.TrimRight(buf.String(), "\n")
}

// BarStatus says whether the user's Waybar config shows plugin buttons.
type BarStatus int

// The states of the user's Waybar config.
const (
	// BarNoConfig: there is no config yet; kaiki deploy apply installs one that includes the file.
	BarNoConfig BarStatus = iota
	// BarNotIncluded: the config lacks the include or the group, so no button shows.
	BarNotIncluded
	// BarReady: the config includes the file and places the group.
	BarReady
)

// BarIncluded checks the user's Waybar config for the two lines that show
// plugin buttons. It looks for the names, not for JSON structure: the file is
// the user's, may hold comments, and a wrong guess only costs a hint.
func BarIncluded(waybarConfig string) BarStatus {
	raw, err := os.ReadFile(filepath.Clean(waybarConfig))
	if err != nil {
		return BarNoConfig
	}
	if bytes.Contains(raw, []byte(BarFileName)) && bytes.Contains(raw, []byte(`"`+BarGroup+`"`)) {
		return BarReady
	}
	return BarNotIncluded
}

func writeAtomic(path string, data []byte) error {
	return atomicfile.Write(path, data, 0o644)
}
