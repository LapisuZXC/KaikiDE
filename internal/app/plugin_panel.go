package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/watch"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

const (
	// pluginPanelPrefix is what kaiki ui takes in front of a plugin's name.
	pluginPanelPrefix = "plugin:"
	// pluginPanelEnv tells the host file which panel to show.
	pluginPanelEnv = "KAIKI_PLUGIN_PANEL"
	// pluginHostFile is the window KaikiDE puts around the panel of a plugin.
	pluginHostFile = "PluginHost.qml"
)

var (
	errNoPanel      = errors.New("the plugin has no panel")
	errNoPluginHost = errors.New("the installed kaiki shell has no " + pluginHostFile + "; install the shell that belongs to this kaiki")
	errNoRuntimeDir = errors.New("XDG_RUNTIME_DIR is not set")
	errPanelStuck   = errors.New("the open panel does not say which process it is")
)

// panelRequest is what the host file reads from pluginPanelEnv.
type panelRequest struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Dir    string `json:"dir"`
	File   string `json:"file"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func panelCommand(name string) string { return "kaiki ui " + pluginPanelPrefix + name }

// runUIPluginPanel opens the panel of a plugin, or closes it when it is open.
// The panel is a process of its own, so that code which hangs or crashes takes
// no other window along, and this one stays beside it until the window closes:
// it ends a panel that no longer answers, and one whose plugin is switched off.
func runUIPluginPanel(ctx context.Context, name, mode string, stderr io.Writer) int {
	if mode == "fast" {
		_, _ = fmt.Fprintln(stderr, "kaiki ui: the panel of a plugin has no terminal version")
		return 1
	}
	err := togglePanel(ctx, name, stderr)
	if err == nil {
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "kaiki ui: %v\n", err)
	if errors.Is(err, plugin.ErrDisabled) {
		// Not a failure: a keybind may still call the panel.
		return 0
	}
	return 1
}

func findPanel(store plugin.Store, name string) (plugin.Plugin, error) {
	p, err := store.Find(name)
	switch {
	case err != nil:
		return p, err
	case p.State == plugin.StateInvalid:
		return p, fmt.Errorf("%w: %s: %s", plugin.ErrInvalid, name, p.Error)
	case p.State == plugin.StateDisabled:
		return p, fmt.Errorf("%w: %s (kaiki plugin enable %s)", plugin.ErrDisabled, name, name)
	case p.Panel == nil:
		return p, fmt.Errorf("%w: %s", errNoPanel, name)
	}
	return p, nil
}

// togglePanel looks for an open panel first: it can be closed whatever has
// become of its plugin.
func togglePanel(ctx context.Context, name string, stderr io.Writer) error {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return errNoRuntimeDir
	}
	path := filepath.Join(dir, "kaiki-panel-"+name+".lock")
	lock, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: the user's runtime directory and a validated name.
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return closePanel(ctx, lock)
	}
	if err != nil {
		return err
	}
	if err := lock.Truncate(0); err != nil {
		return err
	}
	p, err := findPanel(pluginStore(), name)
	if err != nil {
		return err
	}
	if _, err := lock.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0); err != nil {
		return err
	}
	err = showPanel(ctx, p, stderr)
	_ = lock.Truncate(0)
	return err
}

// closePanel ends the process that holds the lock, which ends the panel. The
// number is written right after the lock is taken, and is good while it is held.
func closePanel(ctx context.Context, lock *os.File) error {
	for range 20 {
		raw := make([]byte, 16)
		n, err := lock.ReadAt(raw, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if pid, err := strconv.Atoi(string(raw[:n])); err == nil && pid > 1 {
			if err := syscall.Kill(pid, syscall.SIGTERM); !errors.Is(err, syscall.ESRCH) {
				return err
			}
			return nil
		}
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			return nil // It has just closed by itself.
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return errPanelStuck
}

func showPanel(ctx context.Context, p plugin.Plugin, stderr io.Writer) error {
	host, err := pluginHost()
	if err != nil {
		return err
	}
	bin, err := findQuickshellBin()
	if err != nil {
		return errNoQuickshell
	}
	width, height := p.Panel.Size()
	request, err := json.Marshal(panelRequest{Name: p.Name, Title: p.Title, Dir: p.Dir, File: p.Panel.File, Width: width, Height: height})
	if err != nil {
		return err
	}
	// See runPluginStream: the kernel's signal follows the thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	store := pluginStore()
	cmd := exec.CommandContext(ctx, bin, "-p", host) //nolint:gosec // G204: Quickshell from PATH with the host file of the installed shell.
	inOwnGroup(cmd, stderr)
	// Quickshell writes its log, and what the panel says, to the standard output.
	cmd.Stdout = cmd.Stderr
	// Drawn without the graphics card a panel takes some 60 MB instead of 190.
	cmd.Env = append(pluginEnviron(store, p, stderr), pluginPanelEnv+"="+string(request), "QT_QUICK_BACKEND=software")
	if err := cmd.Start(); err != nil {
		return err
	}
	go closeWithPlugin(ctx, store, p.Name, cancel)
	err = cmd.Wait()
	// A program the panel started and did not wait for goes with it.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// closeWithPlugin calls stop once the plugin is off, gone or without a panel.
func closeWithPlugin(ctx context.Context, store plugin.Store, name string, stop func()) {
	check := func() {
		if panelEnds(store, name) {
			stop()
		}
	}
	for ctx.Err() == nil {
		w, err := watch.New([]string{filepath.Dir(store.Settings), store.Dir, filepath.Join(store.Dir, name)}, 200*time.Millisecond)
		// What changed before the watch began is not told.
		check()
		if err == nil {
			_ = w.Run(ctx, func(string) { check() })
			check()
		}
		// A folder was replaced, or cannot be watched.
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// panelEnds is false for a manifest or a plugins.json that cannot be read now:
// an editor may be halfway through saving it.
func panelEnds(store plugin.Store, name string) bool {
	p, err := findPanel(store, name)
	if errors.Is(err, plugin.ErrDisabled) || errors.Is(err, plugin.ErrNotFound) || errors.Is(err, errNoPanel) {
		return true
	}
	if !errors.Is(err, plugin.ErrInvalid) {
		return false
	}
	// What a removed pack leaves behind, a file of the user's, is no plugin.
	if _, err := os.Stat(p.Manifest); errors.Is(err, fs.ErrNotExist) {
		return true
	}
	disabled, err := store.Disabled()
	return err == nil && slices.Contains(disabled, name)
}

// pluginHost finds the host file in the folder qs -c kaiki takes the shell from.
func pluginHost() (string, error) {
	roots := []string{kaikiConfigRoot()}
	system := os.Getenv("XDG_CONFIG_DIRS")
	if system == "" {
		system = "/etc/xdg"
	}
	for _, root := range append(roots, strings.Split(system, ":")...) {
		dir := filepath.Join(root, "quickshell", "kaiki")
		if !isFile(filepath.Join(dir, "shell.qml")) {
			continue
		}
		host := filepath.Join(dir, pluginHostFile)
		if !isFile(host) {
			return "", errNoPluginHost
		}
		return host, nil
	}
	return "", errNoPluginHost
}

func isFile(path string) bool {
	info, err := os.Stat(filepath.Clean(path)) //nolint:gosec // G703: the user's own configuration folders.
	return err == nil && info.Mode().IsRegular()
}
