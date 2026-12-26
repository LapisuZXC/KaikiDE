package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

const (
	// packPluginsDir holds one folder per plugin: plugins/<name>/plugin.json
	// goes to ~/.config/kaiki/plugins/<name>/plugin.json.
	packPluginsDir = "plugins"
	// maxPackPlugins keeps the plan, which lists every command of every
	// plugin, short enough to be read before it is agreed to.
	maxPackPlugins = 16
)

// PluginPlan is one plugin a pack installs, with every command its bar
// buttons would run: the plan the user agrees to is built from it.
type PluginPlan struct {
	// Name is the folder name, the one kaiki plugin takes.
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
	// Replaces says a plugin of that name is installed and its manifest is replaced.
	Replaces bool `json:"replaces,omitempty"`
	// Disabled says the plugin is off, by the user's choice or with its pack, and
	// stays so.
	Disabled bool             `json:"disabled,omitempty"`
	Bar      []plugin.Button  `json:"bar,omitempty"`
	Settings []plugin.Setting `json:"settings,omitempty"`
}

// packPlugin is one validated plugins/<name> of a pack.
type packPlugin struct {
	name     string
	src      string
	manifest plugin.Manifest
}

func (s *Service) pluginStore() plugin.Store {
	return plugin.NewStore(filepath.Join(s.deps.ConfigDir, "kaiki"))
}

// packPlugins reads and validates plugins/ of a pack. A plugin runs programs
// with the user's rights, so nothing here is skipped or cleaned: a folder
// that is not exactly one valid plugin.json makes the whole pack invalid,
// and the user never agrees to a plan that left part of it out.
func packPlugins(rootReal string) ([]packPlugin, error) {
	entries, err := packPluginEntries(rootReal)
	if err != nil {
		return nil, err
	}
	var plugins []packPlugin
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && e.Type().IsRegular() {
			continue
		}
		if !e.IsDir() || !plugin.ValidName(name) {
			return nil, fmt.Errorf("%w: %s/%q: %s/ holds one real folder per plugin, named with lowercase letters, digits and '-'", ErrInvalidPack, packPluginsDir, name, packPluginsDir)
		}
		if len(plugins) >= maxPackPlugins {
			return nil, fmt.Errorf("%w: %s/ holds more than %d plugins", ErrInvalidPack, packPluginsDir, maxPackPlugins)
		}
		p, err := readPackPlugin(rootReal, name)
		if err != nil {
			return nil, err
		}
		plugins = append(plugins, p)
	}
	return plugins, nil
}

// packPluginEntries lists plugins/, which must be a real directory: a
// symlink there could stand in for any folder of the pack or the machine.
func packPluginEntries(rootReal string) ([]os.DirEntry, error) {
	info, err := os.Lstat(filepath.Join(rootReal, packPluginsDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: %s/ must be a real directory, not a symlink or a file", ErrInvalidPack, packPluginsDir)
	}
	_, entries, _, err := readSafePackDir(rootReal, packPluginsDir)
	return entries, err
}

// readPackPlugin accepts a folder that holds plugin.json and nothing else.
// A bar button needs no other file, and anything else would be installed
// without the plan saying what it is for: a script a button could run, or
// QML a later KaikiDE might load as a hub tab nobody agreed to.
func readPackPlugin(rootReal, name string) (packPlugin, error) {
	rel := filepath.Join(packPluginsDir, name)
	entries, err := os.ReadDir(filepath.Join(rootReal, rel))
	if err != nil {
		return packPlugin{}, fmt.Errorf("%w: read %s: %w", ErrInvalidPack, rel, err)
	}
	for _, e := range entries {
		if e.Name() != plugin.ManifestName || !e.Type().IsRegular() {
			return packPlugin{}, fmt.Errorf("%w: %s/%q: a plugin folder holds only %s, a regular file", ErrInvalidPack, rel, e.Name(), plugin.ManifestName)
		}
	}
	src, ok, err := safePackFile(rootReal, filepath.Join(rootReal, rel, plugin.ManifestName))
	if err != nil {
		return packPlugin{}, err
	}
	if !ok {
		return packPlugin{}, fmt.Errorf("%w: %s has no %s", ErrInvalidPack, rel, plugin.ManifestName)
	}
	manifest, err := parsePackPlugin(src)
	if err != nil {
		return packPlugin{}, fmt.Errorf("%w: %s: %s", ErrInvalidPack, filepath.ToSlash(rel), strings.TrimPrefix(err.Error(), plugin.ErrInvalid.Error()+": "))
	}
	return packPlugin{name: name, src: src, manifest: manifest}, nil
}

// parsePackPlugin checks the size before reading: the file comes from a
// repository anyone may have written.
func parsePackPlugin(src string) (plugin.Manifest, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return plugin.Manifest{}, err
	}
	if info.Size() > plugin.MaxManifestBytes {
		return plugin.Manifest{}, fmt.Errorf("%w: %s is larger than %d KiB", plugin.ErrInvalid, plugin.ManifestName, plugin.MaxManifestBytes>>10)
	}
	raw, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return plugin.Manifest{}, err
	}
	return plugin.Parse(raw)
}

// planPluginsModule plans the plugins module: one op per manifest, and in
// the report every command the plugins' buttons would run.
func (s *Service) planPluginsModule(rootReal string, active map[string]string, rep *PackReport) ([]packOp, error) {
	if _, ok := active[PackModulePlugins]; !ok {
		return nil, nil
	}
	plugins, err := packPlugins(rootReal)
	if err != nil || len(plugins) == 0 {
		return nil, err
	}
	store := s.pluginStore()
	installed, err := store.List()
	if err != nil {
		return nil, err
	}
	ops := make([]packOp, 0, len(plugins))
	buttons := 0
	for _, p := range plugins {
		plan, err := planPlugin(store, installed, p)
		if err != nil {
			return nil, err
		}
		buttons += len(plan.Bar)
		rep.Plugins = append(rep.Plugins, plan)
		ops = append(ops, packOp{name: "plugin", module: PackModulePlugins, strategy: packStrategyAdditive, src: p.src, dst: plan.Path})
	}
	if note := s.pluginBarNote(); note != "" && buttons > 0 {
		rep.Notes = append(rep.Notes, note)
	}
	return ops, nil
}

func planPlugin(store plugin.Store, installed []plugin.Plugin, p packPlugin) (PluginPlan, error) {
	dstDir := filepath.Join(store.Dir, p.name)
	plan := PluginPlan{
		Name:        p.name,
		Title:       p.manifest.Name,
		Description: p.manifest.Description,
		Path:        filepath.Join(dstDir, plugin.ManifestName),
		Bar:         p.manifest.Bar,
		Settings:    p.manifest.Settings,
	}
	if err := errors.Join(refuseSymlink(store.Dir), refuseSymlink(dstDir), refuseSymlink(plan.Path)); err != nil {
		return PluginPlan{}, err
	}
	for _, have := range installed {
		if have.Name == p.name {
			plan.Replaces = true
			plan.Disabled = have.State == plugin.StateDisabled
		}
	}
	return plan, nil
}

// refuseSymlink keeps a pack from writing through a link the user put where
// a plugin goes (a dotfiles checkout linked into place): the pack writes
// only inside the real ~/.config/kaiki/plugins.
func refuseSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrPluginSymlink, path)
	}
	return nil
}

// pluginBarNote warns when the user's own Waybar config would not show the
// buttons. Without a config there is nothing to warn about: kaiki deploy
// apply installs the starter one, which includes the file.
func (s *Service) pluginBarNote() string {
	path := filepath.Join(s.deps.ConfigDir, "waybar", "config.jsonc")
	if plugin.BarIncluded(path) != plugin.BarNotIncluded {
		return ""
	}
	return fmt.Sprintf("%s does not show plugin buttons: add \"include\": [\"~/.config/kaiki/generated/%s\"] and \"%s\" to a modules list (docs/plugins.md)", path, plugin.BarFileName, plugin.BarGroup)
}

func hasPluginOps(ops []packOp) bool {
	for _, op := range ops {
		if op.module == PackModulePlugins {
			return true
		}
	}
	return false
}

// syncPluginBar regenerates the Waybar file after plugin manifests changed,
// and records it in the report like any other file of the run.
func (s *Service) syncPluginBar(dryRun bool, rep *PackReport) error {
	store := s.pluginStore()
	act := ActionResult{Name: "plugin-bar", Status: "dry-run", Path: store.BarFile, Detail: packStrategyReplace}
	if !dryRun {
		act.Status = "applied"
		if _, err := store.SyncBar(); err != nil {
			act.Status, act.Error = "failed", err.Error()
			rep.Actions = append(rep.Actions, act)
			return err
		}
	}
	rep.Actions = append(rep.Actions, act)
	return nil
}

// packPluginNames lists the plugins of a pack for kaiki pack list; a plugin
// that would not apply is an error there too.
func packPluginNames(rootReal string) ([]string, error) {
	plugins, err := packPlugins(rootReal)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(plugins))
	for i, p := range plugins {
		names[i] = p.name
	}
	return names, nil
}

// exportPluginEntries writes the installed plugins back into a pack. Only a
// plugin that validates is exported, switched on or off: the pack would not
// apply with another, and the switch is this machine's.
func (s *Service) exportPluginEntries() []packExportEntry {
	installed, err := s.pluginStore().List()
	if err != nil {
		return nil
	}
	var entries []packExportEntry
	for _, p := range installed {
		if p.State != plugin.StateInvalid {
			entries = appendIfFileExists(entries, packPluginsDir+"/"+p.Name+"/"+plugin.ManifestName, p.Manifest)
		}
	}
	return entries
}
