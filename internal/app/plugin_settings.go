package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// pluginView is a plugin with the values of its settings.
type pluginView struct {
	plugin.Plugin
	// Values has every key of Settings; Changed names those that are not at
	// their default.
	Values  map[string]any `json:"values,omitempty"`
	Changed []string       `json:"changed,omitempty"`
	// SettingsError is why the user's values cannot be read; Values are the
	// defaults then.
	SettingsError string `json:"settings_error,omitempty"`
	// Programs says what the plugin runs, one printable line each, as the
	// plan of kaiki pack apply writes it.
	Programs []string `json:"programs,omitempty"`
}

func viewPlugins(store plugin.Store, plugins []plugin.Plugin) []pluginView {
	views := make([]pluginView, 0, len(plugins))
	for _, p := range plugins {
		values, err := store.Values(p)
		view := pluginView{Plugin: p, Values: values.All, Changed: values.Changed}
		if err != nil {
			view.SettingsError = err.Error()
		}
		for _, b := range p.Bar {
			for _, c := range cellPrograms(b) {
				view.Programs = append(view.Programs, c.what+": "+plugin.CommandLine(c.argv))
			}
		}
		if p.Panel != nil {
			view.Programs = append(view.Programs, "panel: "+p.Panel.File)
		}
		if p.Service != nil {
			view.Programs = append(view.Programs, describeService(*p.Service))
		}
		views = append(views, view)
	}
	return views
}

// switchPlugin records the choice and takes the plugin's cells and keybinds
// off the desktop, or brings them back.
func switchPlugin(ctx context.Context, name string, on bool) error {
	if err := pluginStore().SetEnabled(name, on); err != nil {
		return err
	}
	return syncPlugins(ctx)
}

// syncPlugins brings the bar and the binds in line with the plugins that are
// on. The services are not for here: a program may take seconds to end, and in
// kaikid that would hold up the client that asked.
func syncPlugins(ctx context.Context) error {
	return errors.Join(syncPluginBar(), syncFeatureBinds(ctx))
}

type pluginSetParams struct {
	Name    string `json:"name"`
	Enabled *bool  `json:"enabled"`
	// Values are settings to change; null takes one back to its default.
	Values map[string]any `json:"values"`
}

// pluginWrites keeps two clients from writing over each other.
type pluginWrites struct{ sync.Mutex }

func (d *daemonRuntime) registerPluginHandlers() {
	var writes pluginWrites
	d.srv.Handle(protocol.MethodPluginsList, rpcPluginsList)
	d.srv.Handle(protocol.MethodPluginsSet, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		writes.Lock()
		defer writes.Unlock()
		return d.rpcPluginsSet(ctx, raw)
	})
}

func (d *daemonRuntime) rpcPluginsSet(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p pluginSetParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if p.Name == "" || (p.Enabled == nil && len(p.Values) == 0) {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "name is required, with enabled or values"}
	}
	if len(p.Values) > 0 {
		if err := pluginStore().SetValues(p.Name, p.Values); err != nil {
			return nil, mapDomainRPCError(err)
		}
	}
	if p.Enabled != nil {
		// The client may be gone before Hyprland has reloaded.
		if err := switchPlugin(context.WithoutCancel(ctx), p.Name, *p.Enabled); err != nil {
			return nil, mapDomainRPCError(err)
		}
	}
	d.publishPacksChanged(ctx)
	return rpcPluginsList(ctx, nil)
}

const (
	pluginSettingsUsage = "Usage: kaiki plugin [--json] settings <name>"
	pluginSetUsage      = "Usage: kaiki plugin set [--dry-run] <name> <setting>=<value>..."
	pluginResetUsage    = "Usage: kaiki plugin reset [--dry-run] <name> [<setting>...]"
)

// runPluginSettings shows the settings of a plugin. With --json it prints the
// values alone, as the plugin's programs get them: a script that a keybind
// starts has no other way to them.
func runPluginSettings(args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, pluginSettingsUsage)
		return 2
	}
	store := pluginStore()
	p, err := store.Find(args[0])
	if err == nil && p.State == plugin.StateInvalid {
		err = fmt.Errorf("%w: %s: %s", plugin.ErrInvalid, p.Name, p.Error)
	}
	if err != nil {
		return pluginError(stderr, err)
	}
	values, err := store.Values(p)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki plugin: %v; these are the defaults\n", err)
	}
	return writeOutput(stdout, stderr, asJSON, values.All, func(w io.Writer) { formatPluginSettings(w, p, values) })
}

func formatPluginSettings(w io.Writer, p plugin.Plugin, values plugin.Values) {
	if len(p.Settings) == 0 {
		_, _ = fmt.Fprintf(w, "%s has no settings\n", p.Name)
		return
	}
	for _, row := range p.Settings {
		mark := ""
		if slices.Contains(values.Changed, row.Key) {
			mark = fmt.Sprintf(" (default %s)", valueText(row.Default))
		}
		_, _ = fmt.Fprintf(w, "%s = %s%s\n  %s: %s\n", row.Key, valueText(values.All[row.Key]), mark, row.Title, takes(row))
	}
}

// valueText writes a value the way kaiki plugin set takes it.
func valueText(value any) string {
	switch v := value.(type) {
	case bool:
		return onOff(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func takes(row plugin.Setting) string {
	switch row.Type {
	case plugin.TypeSwitch:
		return "on or off"
	case plugin.TypeNumber:
		return fmt.Sprintf("%d to %d%s", *row.Min, *row.Max, row.Unit)
	case plugin.TypeChoice:
		names := make([]string, 0, len(row.Options))
		for _, o := range row.Options {
			names = append(names, o.Value)
		}
		return strings.Join(names, ", ")
	default:
		return "text"
	}
}

// runPluginSet changes settings, or with reset takes them back to the
// defaults: those named, or all.
func runPluginSet(ctx context.Context, reset bool, args []string, stdout, stderr io.Writer) int {
	usage := pluginSetUsage
	if reset {
		usage = pluginResetUsage
	}
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "check the values without changing anything")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 || (!reset && fs.NArg() < 2) {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	p, patch, err := changeSettings(fs.Arg(0), fs.Args()[1:], reset, *dryRun)
	if err != nil {
		return pluginError(stderr, err)
	}
	formatPluginPatch(stdout, p, patch, *dryRun)
	if !*dryRun {
		tellKaikid(ctx)
	}
	return 0
}

func changeSettings(name string, words []string, reset, dryRun bool) (plugin.Plugin, map[string]any, error) {
	store := pluginStore()
	p, err := store.Find(name)
	if err != nil {
		return p, nil, err
	}
	patch, err := settingsPatch(p, reset, words)
	if err != nil {
		return p, nil, err
	}
	if dryRun {
		return p, patch, store.CheckValues(p, patch)
	}
	return p, patch, store.SetValues(p.Name, patch)
}

func settingsPatch(p plugin.Plugin, reset bool, words []string) (map[string]any, error) {
	patch := map[string]any{}
	if reset && len(words) == 0 {
		for _, row := range p.Settings {
			patch[row.Key] = nil
		}
	}
	for _, word := range words {
		if reset {
			patch[word] = nil
			continue
		}
		key, text, ok := strings.Cut(word, "=")
		if !ok {
			return nil, fmt.Errorf("%w: %q: write <setting>=<value>", plugin.ErrValue, word)
		}
		patch[key] = readValue(p, key, text)
	}
	return patch, nil
}

// readValue gives the text the type of its setting. What does not convert
// stays text, and the check then says what the setting takes.
func readValue(p plugin.Plugin, key, text string) any {
	i := slices.IndexFunc(p.Settings, func(row plugin.Setting) bool { return row.Key == key })
	if i < 0 {
		return text
	}
	switch p.Settings[i].Type {
	case plugin.TypeSwitch:
		switch text {
		case "on", "true":
			return true
		case "off", "false":
			return false
		}
	case plugin.TypeNumber:
		if n, err := strconv.Atoi(text); err == nil {
			return float64(n)
		}
	}
	return text
}

func formatPluginPatch(w io.Writer, p plugin.Plugin, patch map[string]any, dryRun bool) {
	prefix := ""
	if dryRun {
		prefix = "Dry-run: "
	}
	for _, key := range slices.Sorted(maps.Keys(patch)) {
		if patch[key] == nil {
			_, _ = fmt.Fprintf(w, "%s%s %s is back at its default\n", prefix, p.Name, key)
			continue
		}
		_, _ = fmt.Fprintf(w, "%s%s %s = %s\n", prefix, p.Name, key, valueText(patch[key]))
	}
}
