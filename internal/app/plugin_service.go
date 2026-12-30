package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/watch"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

const (
	serviceUnitPrefix = "kaiki-plugin-"
	// serviceMarkEnv marks a unit with the configuration it belongs to and with
	// what it was started from. A kaiki that runs with another home (a test, a
	// dry environment) shares the user's systemd and must leave its units alone.
	serviceMarkEnv = "KAIKI_PLUGIN_UNIT"

	serviceWatchDebounce = 200 * time.Millisecond
	serviceWatchRetry    = time.Second
)

func serviceUnitName(name string) string { return serviceUnitPrefix + name + ".service" }

func describeService(s plugin.Service) string {
	return fmt.Sprintf("service, up to %d MiB of memory, running: %s", s.MemoryMiB(), plugin.CommandLine(s.Run))
}

// serviceUnit is a unit of this configuration that systemd has loaded.
type serviceUnit struct {
	mark   string
	failed bool
}

// pluginServices are the services there should be.
type pluginServices struct {
	store plugin.Store
	// want has the arguments of systemd-run by plugin, without the mark.
	want map[string][]string
	// unsure are plugins whose manifest cannot be read now: an editor may be
	// halfway through saving it, so what runs goes on.
	unsure []string
}

func readPluginServices(store plugin.Store, stderr io.Writer) (pluginServices, error) {
	s := pluginServices{store: store, want: map[string][]string{}}
	plugins, err := store.List()
	if err != nil {
		return s, err
	}
	disabled, err := store.Disabled()
	if err != nil {
		return s, err
	}
	for _, p := range plugins {
		switch {
		case slices.Contains(disabled, p.Name):
		case p.State == plugin.StateInvalid:
			// Without a manifest it is what a removed pack left, a file of the user's.
			if _, err := os.Stat(p.Manifest); !errors.Is(err, fs.ErrNotExist) {
				s.unsure = append(s.unsure, p.Name)
			}
		case p.Service != nil:
			s.want[p.Name] = serviceArgs(store, p, stderr)
		}
	}
	return s, nil
}

// serviceArgs has systemd do what a supervisor is for: the pauses between
// restarts, the end of them, the memory limit, the log and the end of all the
// program started. The unit lives in memory only, so nothing is left behind.
func serviceArgs(store plugin.Store, p plugin.Plugin, stderr io.Writer) []string {
	memory := fmt.Sprintf("--property=MemoryMax=%dM", p.Service.MemoryMiB())
	args := []string{
		"--description=KaikiDE plugin: " + p.Title,
		"--property=PartOf=graphical-session.target",
		"--property=After=graphical-session.target",
		// Five failures in five minutes are the end, until a change or the next login.
		"--property=Restart=on-failure",
		"--property=RestartSec=1s",
		"--property=RestartSteps=4",
		"--property=RestartMaxDelaySec=30s",
		"--property=StartLimitIntervalSec=300",
		"--property=StartLimitBurst=5",
		// Swap would only turn the limit into a slow desktop.
		memory, "--property=MemorySwapMax=0",
		"--property=TasksMax=128",
		"--property=TimeoutStopSec=5",
		// A program that ended well stays known, and is not started again.
		"--property=RemainAfterExit=yes",
		"--setenv=" + pluginSettingsVar(store, p, stderr),
	}
	// The user manager may have an older idea of the session than kaikid. As a
	// part of the mark they also replace a service left over from another
	// session: without uwsm no target ends it at logout.
	for _, key := range []string{"HYPRLAND_INSTANCE_SIGNATURE", "WAYLAND_DISPLAY", "DISPLAY", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		if value, ok := os.LookupEnv(key); ok {
			args = append(args, "--setenv="+key+"="+value)
		}
	}
	// The arguments are the ones the user agreed to: systemd must not put
	// variables into them.
	args = append(args, "--expand-environment=no", "--")
	return append(args, p.Service.Run...)
}

func shortHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:6])
}

func (s pluginServices) home() string { return shortHash(s.store.Dir) + "-" }

func (s pluginServices) mark(name string) string {
	return s.home() + shortHash(strings.Join(s.want[name], "\x00"))
}

// loaded asks systemd for the services of this configuration.
func (s pluginServices) loaded(ctx context.Context) (map[string]serviceUnit, error) {
	out, err := runSystemCmd(ctx, "systemctl", "--user", "show", "--property=Id,ActiveState,Environment", serviceUnitPrefix+"*.service")
	if err != nil {
		return nil, fmt.Errorf("ask systemd: %w", err)
	}
	marked := regexp.MustCompile(`(?m)^Environment=(?:.* )?` + serviceMarkEnv + `=(` + s.home() + `[0-9a-f]+)(?: |$)`)
	units := map[string]serviceUnit{}
	for block := range strings.SplitSeq(string(out), "\n\n") {
		var id, state string
		for line := range strings.SplitSeq(block, "\n") {
			if v, ok := strings.CutPrefix(line, "Id="); ok {
				id = v
			} else if v, ok := strings.CutPrefix(line, "ActiveState="); ok {
				state = v
			}
		}
		name, ok := strings.CutSuffix(strings.TrimPrefix(id, serviceUnitPrefix), ".service")
		if m := marked.FindStringSubmatch(block); ok && m != nil && state != "inactive" {
			units[name] = serviceUnit{mark: m[1], failed: state == "failed"}
		}
	}
	return units, nil
}

func (s pluginServices) stop(ctx context.Context, name string) error {
	unit := serviceUnitName(name)
	_, err := runSystemCmd(ctx, "systemctl", "--user", "stop", "--", unit)
	// A failed one stays loaded until this; for any other it has nothing to do.
	_, _ = runSystemCmd(ctx, "systemctl", "--user", "reset-failed", "--", unit)
	if err == nil {
		return nil
	}
	// kaikid and a command may both stop it: the second finds it gone.
	if units, listErr := s.loaded(ctx); listErr == nil {
		if _, there := units[name]; !there {
			return nil
		}
	}
	return fmt.Errorf("stop %s: %w", unit, err)
}

func (s pluginServices) start(ctx context.Context, name string) error {
	args := []string{"--user", "--quiet", "--no-block", "--unit=" + serviceUnitName(name), "--setenv=" + serviceMarkEnv + "=" + s.mark(name)}
	_, err := runSystemCmd(ctx, "systemd-run", append(args, s.want[name]...)...)
	if err == nil {
		return nil
	}
	// It says which program it did not find.
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return fmt.Errorf("start %s: %w: %s", serviceUnitName(name), err, bytes.TrimSpace(exit.Stderr))
	}
	return fmt.Errorf("start %s: %w", serviceUnitName(name), err)
}

// settlePluginServices ends the services of plugins that are off or gone, and
// of those a pack has just brought: a new script may have come with a manifest
// that is the same. Starting is kaikid's, which belongs to a session; it looks
// again when it is told of the packs. Without it this leaves nothing running.
func settlePluginServices(ctx context.Context, brought []string) error {
	s, err := readPluginServices(pluginStore(), io.Discard)
	if err != nil {
		return err
	}
	units, err := s.loaded(ctx)
	if err != nil {
		return nil //nolint:nilerr // no user manager, so no services: a container, a console.
	}
	var errs []error
	for name := range units {
		_, wanted := s.want[name]
		if slices.Contains(brought, name) || (!wanted && !slices.Contains(s.unsure, name)) {
			errs = append(errs, s.stop(ctx, name))
		}
	}
	return errors.Join(errs...)
}

// pluginsOf names the plugins whose manifest is among the files of actions.
func pluginsOf(actions []deploy.ActionResult) []string {
	var names []string
	root := pluginStore().Dir
	for _, a := range actions {
		if filepath.Base(a.Path) == plugin.ManifestName && filepath.Dir(filepath.Dir(a.Path)) == root {
			names = append(names, filepath.Base(filepath.Dir(a.Path)))
		}
	}
	return names
}

// stays says that a unit is what its plugin asks for, or that this cannot be
// told now.
func (s pluginServices) stays(name string, unit serviceUnit, retry bool) bool {
	if _, wanted := s.want[name]; !wanted {
		return slices.Contains(s.unsure, name)
	}
	return unit.mark == s.mark(name) && (!retry || !unit.failed)
}

// syncPluginServices makes the services what the plugins ask for. retry gives
// those that failed for good another chance.
func syncPluginServices(ctx context.Context, retry bool, stderr io.Writer) error {
	s, err := readPluginServices(pluginStore(), stderr)
	if err != nil {
		return err
	}
	units, err := s.loaded(ctx)
	if err != nil {
		if len(s.want) == 0 {
			return nil
		}
		return err
	}
	var errs []error
	for name, unit := range units {
		if s.stays(name, unit, retry) {
			continue
		}
		errs = append(errs, s.stop(ctx, name))
		delete(units, name)
	}
	for name := range s.want {
		if _, there := units[name]; !there {
			errs = append(errs, s.start(ctx, name))
		}
	}
	return errors.Join(errs...)
}

// runPluginServices keeps the services in line with the plugins' folders,
// plugins.json and their settings. They are units of the user's systemd, not
// children of kaikid, so a restart of kaikid does not touch them; they end with
// the graphical session.
func (d *daemonRuntime) runPluginServices(ctx context.Context) {
	retry := true
	for ctx.Err() == nil {
		// Watched before the look, so a change during it is not missed.
		w, watchErr := watch.New(serviceDirs(pluginStore()), serviceWatchDebounce)
		if err := syncPluginServices(ctx, retry, d.stderr); err != nil && ctx.Err() == nil {
			_, _ = fmt.Fprintf(d.stderr, "kaikid: plugin services: %v\n", err)
		}
		retry = false
		if watchErr == nil && waitServiceChange(ctx, w, d.servicesAsked) {
			continue
		}
		// A folder was replaced, or cannot be watched.
		select {
		case <-ctx.Done():
		case <-time.After(serviceWatchRetry):
		}
	}
}

// serviceDirs are the folders to watch: a new one shows in its parent.
func serviceDirs(store plugin.Store) []string {
	dirs := []string{filepath.Dir(store.Settings)}
	if info, err := os.Stat(store.ValuesDir); err == nil && info.IsDir() {
		dirs = append(dirs, store.ValuesDir)
	}
	entries, err := os.ReadDir(store.Dir)
	if err != nil {
		return dirs
	}
	dirs = append(dirs, store.Dir)
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(store.Dir, e.Name()))
		}
	}
	return dirs
}

// waitServiceChange returns true once something of the plugins changed, or asked
// says that a pack did.
func waitServiceChange(ctx context.Context, w *watch.Watcher, asked <-chan struct{}) bool {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-ctx.Done():
		case <-asked:
			cancel()
		}
	}()
	store := pluginStore()
	// Without an error it ends only by cancel.
	return w.Run(ctx, func(path string) {
		for _, root := range []string{store.Settings, store.Dir, store.ValuesDir} {
			if path == root || strings.HasPrefix(path, root+string(filepath.Separator)) {
				cancel()
			}
		}
	}) == nil
}
