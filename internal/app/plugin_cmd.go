package app

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
	"github.com/LapisuZXC/KaikiDE/internal/power"
)

const pluginUsage = `Usage: kaiki plugin [--json] list
       kaiki plugin enable|disable [--dry-run] <name>
       kaiki plugin [--json] settings <name>
       kaiki plugin set [--dry-run] <name> <setting>=<value>...
       kaiki plugin reset [--dry-run] <name> [<setting>...]
       kaiki plugin run <name> <button>
       kaiki plugin stream <name> <button>

A plugin is a folder of ~/.config/kaiki/plugins that a config pack installed
(kaiki pack apply); it adds buttons to the bar. run is what a button's click
calls: it starts the program the plugin's manifest names, without a shell.
stream is what the bar runs for a live cell.`

func pluginStore() plugin.Store {
	return plugin.NewStore(kaikiDirs().Config)
}

func waybarConfigPath() string {
	return filepath.Join(kaikiConfigRoot(), "waybar", "config.jsonc")
}

// pluginListing is what kaiki plugin list --json prints and v1/plugins.list
// returns: every plugin folder with its state, and whether the bar shows
// their buttons.
type pluginListing struct {
	Plugins []pluginView `json:"plugins"`
	// Bar is "ready", "not-included" (the Waybar config lacks the include
	// or the group) or "no-config".
	Bar string `json:"bar"`
}

func listPlugins() (pluginListing, error) {
	store := pluginStore()
	plugins, err := store.List()
	if err != nil {
		return pluginListing{}, err
	}
	bar := "no-config"
	switch plugin.BarIncluded(waybarConfigPath()) {
	case plugin.BarReady:
		bar = "ready"
	case plugin.BarNotIncluded:
		bar = "not-included"
	case plugin.BarNoConfig:
	}
	return pluginListing{Plugins: viewPlugins(store, plugins), Bar: bar}, nil
}

func runPlugin(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, pluginUsage)
		return 0
	}
	switch args[0] {
	case "list":
		return runPluginList(args[1:], asJSON, stdout, stderr)
	case "enable", "disable":
		return runPluginSwitch(ctx, args[0] == "enable", args[1:], stdout, stderr)
	case "settings":
		return runPluginSettings(args[1:], asJSON, stdout, stderr)
	case "set", "reset":
		return runPluginSet(ctx, args[0] == "reset", args[1:], stdout, stderr)
	case "stream":
		return runPluginStream(ctx, args[1:], stdout, stderr)
	case "run":
		return runPluginRun(ctx, args[1:], stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki plugin: unknown subcommand %q\n%s\n", args[0], pluginUsage)
		return 2
	}
}

func runPluginList(args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki plugin [--json] list", stderr) {
		return 2
	}
	listing, err := listPlugins()
	if err != nil {
		return pluginError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, listing, func(w io.Writer) { formatPluginList(w, listing) })
}

func formatPluginList(w io.Writer, listing pluginListing) {
	if len(listing.Plugins) == 0 {
		_, _ = fmt.Fprintln(w, "No plugins installed. A config pack brings them: kaiki pack apply (docs/plugins.md)")
		return
	}
	width := 0
	for _, p := range listing.Plugins {
		width = max(width, len(p.Name))
	}
	buttons := 0
	for _, p := range listing.Plugins {
		formatPluginRow(w, p.Plugin, width)
		if p.State == plugin.StateEnabled {
			buttons += len(p.Bar)
		}
	}
	if listing.Bar == "not-included" && buttons > 0 {
		_, _ = fmt.Fprintf(w, "Note: %s does not show plugin buttons: add \"include\": [\"~/.config/kaiki/generated/%s\"] and \"%s\" to a modules list (docs/plugins.md)\n",
			waybarConfigPath(), plugin.BarFileName, plugin.BarGroup)
	}
}

func formatPluginRow(w io.Writer, p plugin.Plugin, width int) {
	about := p.Title
	if p.Description != "" {
		about += ": " + p.Description
	}
	if p.State == plugin.StateInvalid {
		about = "cannot be loaded: " + p.Error
	}
	_, _ = fmt.Fprintf(w, "%-*s  %-8s  %s\n", width, p.Name, p.State, about)
	for _, b := range p.Bar {
		for _, c := range cellPrograms(b) {
			_, _ = fmt.Fprintf(w, "%*s  %s: %s\n", width, "", c.what, plugin.CommandLine(c.argv))
		}
	}
	if p.Panel != nil {
		_, _ = fmt.Fprintf(w, "%*s  panel: %s (%s)\n", width, "", p.Panel.File, panelCommand(p.Name))
	}
	if p.Service != nil {
		_, _ = fmt.Fprintf(w, "%*s  %s (systemctl --user status %s)\n", width, "", describeService(*p.Service), serviceUnitName(p.Name))
	}
	if len(p.Settings) > 0 {
		_, _ = fmt.Fprintf(w, "%*s  settings: %s (kaiki plugin settings %s)\n", width, "", settingTitles(p.Settings), p.Name)
	}
}

// describeButton names a button by its id, its tooltip when it has one, and
// its icon. The tooltip is quoted: it is the plugin author's text, shown next
// to the command the user is judging.
func describeButton(b plugin.Button) string {
	if b.Tooltip == "" {
		return fmt.Sprintf("%s [%s]", b.ID, b.Icon)
	}
	return fmt.Sprintf("%s %q [%s]", b.ID, b.Tooltip, b.Icon)
}

// cellProgram is one program of a bar cell and what starts it.
type cellProgram struct {
	what string
	argv []string
}

// cellPrograms are the programs of a bar cell, the live one first: it needs no
// click. The two of one cell stay two lines, so neither hides the other.
func cellPrograms(b plugin.Button) []cellProgram {
	name := describeButton(b)
	if b.Stream == nil {
		return []cellProgram{{"bar button " + name, b.Run}}
	}
	programs := []cellProgram{{"live bar cell " + name, b.Stream}}
	if b.Run != nil {
		programs = append(programs, cellProgram{"a click on " + b.ID, b.Run})
	}
	return programs
}

// describeSetting names a setting with every value the pack brings for it: the
// programs of the plugin read them, so they are part of what will run.
func describeSetting(row plugin.Setting) string {
	about := fmt.Sprintf("%s %q = %s", row.Key, row.Title, plainValue(row.Default))
	if len(row.Options) == 0 {
		return about
	}
	values := make([]string, 0, len(row.Options))
	for _, o := range row.Options {
		values = append(values, plainValue(o.Value))
	}
	return about + ", one of: " + strings.Join(values, " ")
}

func plainValue(value any) string {
	if n, ok := value.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return plugin.CommandLine([]string{fmt.Sprint(value)})
}

func settingTitles(rows []plugin.Setting) string {
	titles := make([]string, 0, len(rows))
	for _, row := range rows {
		titles = append(titles, strconv.Quote(row.Title))
	}
	return strings.Join(titles, ", ")
}

func runPluginSwitch(ctx context.Context, on bool, args []string, stdout, stderr io.Writer) int {
	verb, state := "disable", "disabled"
	if on {
		verb, state = "enable", "enabled"
	}
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "check the name without changing anything")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintf(stderr, "Usage: kaiki plugin %s [--dry-run] <name>\n", verb)
		return 2
	}
	name := fs.Arg(0)
	if *dryRun {
		if _, err := pluginStore().Find(name); err != nil {
			return pluginError(stderr, err)
		}
		_, _ = fmt.Fprintf(stdout, "Dry-run: %s would be %s\n", name, state)
		return 0
	}
	if err := errors.Join(switchPlugin(ctx, name, on), settlePluginServices(ctx, nil)); err != nil {
		return pluginError(stderr, err)
	}
	_, _ = fmt.Fprintf(stdout, "%s is %s\n", name, state)
	return 0
}

// runPluginRun is what a bar button's click calls. The Waybar file holds
// only "kaiki plugin run <plugin> <button>"; the program comes from the
// manifest, read and validated again now, and is started as an argument
// list. kaiki starts it itself, not kaikid: a child of kaikid would die with
// every kaikid restart.
func runPluginRun(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki plugin run <name> <button>")
		return 2
	}
	store := pluginStore()
	p, cell, err := store.Cell(args[0], args[1])
	if err == nil && cell.Run == nil {
		err = fmt.Errorf("%w: bar cell %q of %s does nothing on a click", plugin.ErrNotFound, args[1], args[0])
	}
	if err != nil {
		return pluginError(stderr, err)
	}
	argv := cell.Run
	if err := startPluginProgram(ctx, argv, pluginEnviron(store, p, stderr), stdout, stderr); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki plugin: %s: %v\n", plugin.CommandLine(argv), err)
		return 1
	}
	return 0
}

// startPluginProgram starts a button's program and lets go of it. Waybar sends
// SIGTERM to the process group of every click it started when it reloads its
// config or exits, and kaiki reloads the bar itself after each plugin
// change; a window or a recorder a button opened must not close with that.
// So the program gets a session of its own, is not tied to this process's
// context (the same SIGTERM cancels it) and is not waited for. It starts in
// the home directory: the bar's own directory depends on how it was started.
func startPluginProgram(ctx context.Context, argv, env []string, stdout, stderr io.Writer) error {
	//nolint:gosec // G204: this is the feature. The argument list is the one the user agreed to in the plan of kaiki pack apply, validated by plugin.Parse, and no shell reads it.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = env
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	// Only a real file can be handed over: a pipe copied by this process
	// would break when it exits, ahead of the program.
	if f, ok := stdout.(*os.File); ok {
		cmd.Stdout = f
	}
	if f, ok := stderr.(*os.File); ok {
		cmd.Stderr = f
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func pluginError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki plugin: %v\n", err)
	if errors.Is(err, plugin.ErrNotFound) {
		return 2
	}
	return 1
}

// syncPluginBar rewrites the Waybar file of the plugin buttons and, when it
// changed, has Waybar read its config again.
func syncPluginBar() error {
	changed, err := pluginStore().SyncBar()
	if changed && err == nil {
		reloadSessionWaybar()
	}
	return err
}

// reloadBarIfChanged runs fn, which may rewrite the Waybar file of the
// plugin buttons through a pack or a rollback, and reloads Waybar if it did.
func reloadBarIfChanged(fn func() int) int {
	path := pluginStore().BarFile
	before, _ := os.ReadFile(filepath.Clean(path))
	code := fn()
	if after, _ := os.ReadFile(filepath.Clean(path)); !bytes.Equal(before, after) {
		reloadSessionWaybar()
	}
	return code
}

// reloadSessionWaybar sends SIGUSR2, on which Waybar reloads its config, to
// the Waybar of this session only: the one that shares XDG_RUNTIME_DIR with
// this process. A kaiki run against another home (a test, a dry environment)
// therefore never makes the desktop's bar flicker.
func reloadSessionWaybar() {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return
	}
	for _, pid := range power.PIDsByComm("/proc", "waybar") {
		env, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "environ"))
		if err != nil {
			continue
		}
		if bytes.Contains(append([]byte{0}, env...), []byte("\x00XDG_RUNTIME_DIR="+runtime+"\x00")) {
			_ = syscall.Kill(pid, syscall.SIGUSR2)
		}
	}
}

func pluginStaysOff(name string, withPack bool) string {
	if withPack {
		return name + " is off and stays off with this pack."
	}
	return fmt.Sprintf("You switched %[1]s off and it stays off: kaiki plugin enable %[1]s", name)
}

// formatPackPlugins is the part of a pack's plan the user's consent rests
// on: each plugin, and for each bar button the exact program and arguments a
// click would start.
func formatPackPlugins(w io.Writer, rep deploy.PackReport) {
	if len(rep.Plugins) == 0 {
		return
	}
	install, adds := "Installed", "added"
	if rep.DryRun {
		install, adds = "Would install", "adds"
	}
	live := false
	for _, p := range rep.Plugins {
		formatPackPlugin(w, p, install, adds, rep.Disabled)
		live = live || slices.ContainsFunc(p.Bar, func(b plugin.Button) bool { return b.Stream != nil })
	}
	if slices.ContainsFunc(rep.Plugins, func(p deploy.PluginPlan) bool { return p.Panel != nil }) {
		_, _ = fmt.Fprintln(w, "A panel is code that runs as you, with no sandbox, while its window is open.")
	}
	if slices.ContainsFunc(rep.Plugins, func(p deploy.PluginPlan) bool { return p.Service != nil }) {
		_, _ = fmt.Fprintln(w, "A service runs its program as you, with no sandbox, from now on and in every session.")
	}
	if live {
		_, _ = fmt.Fprintln(w, "A live bar cell runs its program as you, with no sandbox, all the time the bar is up.")
	}
	_, _ = fmt.Fprintln(w, "A bar button runs its program as you, with no sandbox, each time you click it. Switch a plugin off with: kaiki plugin disable <name>")
}

func formatPackPlugin(w io.Writer, p deploy.PluginPlan, install, adds string, packOff bool) {
	line := fmt.Sprintf("%s plugin %s %q", install, p.Name, p.Title)
	if p.Description != "" {
		line += ": " + p.Description
	}
	_, _ = fmt.Fprintln(w, line)
	for _, b := range p.Bar {
		for _, c := range cellPrograms(b) {
			_, _ = fmt.Fprintf(w, "  %s %s, running: %s\n", adds, c.what, plugin.CommandLine(c.argv))
		}
	}
	for _, row := range p.Settings {
		_, _ = fmt.Fprintf(w, "  %s setting %s\n", adds, describeSetting(row))
	}
	if p.Panel != nil {
		_, _ = fmt.Fprintf(w, "  %s a panel, running: %s (opened with: %s)\n", adds, plugin.CommandLine(p.PanelFiles), panelCommand(p.Name))
	}
	if p.Service != nil {
		_, _ = fmt.Fprintf(w, "  %s a %s\n", adds, describeService(*p.Service))
	}
	if len(p.Bar) == 0 {
		_, _ = fmt.Fprintf(w, "  %s nothing to the bar\n", adds)
	}
	if p.Replaces {
		_, _ = fmt.Fprintf(w, "  It replaces the installed plugin %s.\n", p.Name)
	}
	if p.Disabled {
		_, _ = fmt.Fprintln(w, "  "+pluginStaysOff(p.Name, packOff))
	}
}
