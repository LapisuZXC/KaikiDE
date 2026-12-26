package app_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

// panelHome installs a plugin with a panel, a shell with the host file, and a
// qs that runs script. It returns the config folder of kaiki.
func panelHome(t *testing.T, script string) string {
	t.Helper()
	root, bin := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(bin, "qs"), []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // G306: the test runs it.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	mustWriteAppFile(t, filepath.Join(root, "quickshell", "kaiki", "shell.qml"), "")
	mustWriteAppFile(t, filepath.Join(root, "quickshell", "kaiki", "PluginHost.qml"), "")
	mustWriteAppFile(t, filepath.Join(root, "kaiki", "plugins", "ocr", "Panel.qml"), "Item {}")
	mustWriteAppFile(t, filepath.Join(root, "kaiki", "plugins", "ocr", "plugin.json"), `{"api": 2, "name": "OCR", "panel": {"file": "Panel.qml", "width": 500},
 "settings": [{"key": "deck", "type": "text", "title": "Deck", "default": "Mining"}]}`)
	return filepath.Join(root, "kaiki")
}

func openPanel(t *testing.T) <-chan int {
	t.Helper()
	done := make(chan int, 1)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		done <- app.RunCLI(ctx, []string{"ui", "plugin:ocr"}, &lineBuffer{}, &lineBuffer{})
	}()
	t.Cleanup(func() { cancel(); <-ended })
	return done
}

func waitCode(t *testing.T, code <-chan int, want int) {
	t.Helper()
	select {
	case got := <-code:
		if got != want {
			t.Errorf("code = %d, want %d", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the panel stays open")
	}
}

func TestPluginPanelGetsItsRequestAndEndsWithItsWindow(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	cfg := panelHome(t, `echo "$* $QT_QUICK_BACKEND $KAIKI_PLUGIN_SETTINGS $KAIKI_PLUGIN_PANEL" > `+log)
	code := openPanel(t)
	waitCode(t, code, 0)
	raw, _ := os.ReadFile(log) //nolint:gosec // G304: the test's own file.
	for _, want := range []string{
		"-p " + filepath.Join(filepath.Dir(cfg), "quickshell", "kaiki", "PluginHost.qml"), " software ", `{"deck":"Mining"}`,
		`"dir":"` + filepath.Join(cfg, "plugins", "ocr") + `","file":"Panel.qml","width":500,"height":440`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("no %q in %s", want, raw)
		}
	}
}

// Whatever happens to a plugin, its window goes, and so does what it started.
func TestPluginPanelClosesWithItsPlugin(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, cfg string){
		"off": func(t *testing.T, _ string) { t.Helper(); _, _, _ = runPluginCLI(t, "disable", "ocr") },
		"left over": func(t *testing.T, cfg string) {
			t.Helper()
			mustWriteAppFile(t, filepath.Join(cfg, "plugins", "ocr", "Panel.qml~"), "mine")
			_ = os.Remove(filepath.Join(cfg, "plugins", "ocr", "plugin.json"))
		},
		"off and broken": func(t *testing.T, cfg string) {
			t.Helper()
			mustWriteAppFile(t, filepath.Join(cfg, "plugins", "ocr", "plugin.json"), "{")
			_, _, _ = runPluginCLI(t, "disable", "ocr")
		},
		"gone": func(t *testing.T, cfg string) { t.Helper(); _ = os.RemoveAll(filepath.Join(cfg, "plugins")) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := panelHome(t, `trap '' TERM; sleep 300 & echo $! > `+dir+`/child; while :; do sleep 0.1; done`)
			code := openPanel(t)
			child := filepath.Join(dir, "child")
			eventually(t, "the panel", func() bool { raw, _ := os.ReadFile(child); return len(raw) > 0 }) //nolint:gosec // G304: the test's own file.
			end(t, cfg)
			waitCode(t, code, 0)
			pid := readPID(t, child)
			eventually(t, "what it started to be gone", func() bool { return !running(pid) })
		})
	}
}

func TestPluginPanelRefusals(t *testing.T) {
	cfg := panelHome(t, "exit 0")
	call := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := app.RunCLI(context.Background(), append([]string{"ui"}, args...), &out, &errOut)
		return code, errOut.String()
	}
	if code, msg := call("plugin:none"); code != 1 || !strings.Contains(msg, "no such plugin") {
		t.Errorf("unknown: %d %q", code, msg)
	}
	if code, msg := call("plugin:../ocr"); code != 2 {
		t.Errorf("a path: %d %q", code, msg)
	}
	if code, msg := call("--mode=fast", "plugin:ocr"); code != 1 || !strings.Contains(msg, "terminal") {
		t.Errorf("fast: %d %q", code, msg)
	}
	if code, msg := call("plugin:ocr"); code != 0 {
		t.Errorf("open: %d %q", code, msg)
	}
	_, _, _ = runPluginCLI(t, "disable", "ocr")
	if code, msg := call("plugin:ocr"); code != 0 || !strings.Contains(msg, "disabled") {
		t.Errorf("off: %d %q", code, msg)
	}
	_, _, _ = runPluginCLI(t, "enable", "ocr")
	if err := os.Remove(filepath.Join(filepath.Dir(cfg), "quickshell", "kaiki", "PluginHost.qml")); err != nil {
		t.Fatal(err)
	}
	if code, msg := call("plugin:ocr"); code != 1 || !strings.Contains(msg, "PluginHost.qml") {
		t.Errorf("an older shell: %d %q", code, msg)
	}
	if err := os.Remove(filepath.Join(cfg, "plugins", "ocr", "Panel.qml")); err != nil {
		t.Fatal(err)
	}
	if code, msg := call("plugin:ocr"); code != 1 || !strings.Contains(msg, "no Panel.qml") {
		t.Errorf("no file: %d %q", code, msg)
	}
}

// The second call comes from another process, as from a key. It closes a panel
// that does not answer too, even while its manifest cannot be read.
func TestPluginPanelSecondCallCloses(t *testing.T) {
	cfg := panelHome(t, `trap '' TERM; echo up > "$XDG_RUNTIME_DIR/up"; while :; do sleep 0.1; done`)
	first := panelProcess(t)
	run := os.Getenv("XDG_RUNTIME_DIR")
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	up := filepath.Join(run, "up")
	eventually(t, "the panel", func() bool { _, err := os.Stat(up); return err == nil }) //nolint:gosec // G703: the test's own folder.
	mustWriteAppFile(t, filepath.Join(cfg, "plugins", "ocr", "plugin.json"), "{")
	if code := app.RunCLI(context.Background(), []string{"ui", "plugin:ocr"}, &lineBuffer{}, os.Stderr); code != 0 {
		t.Errorf("the second call: %d", code)
	}
	_ = first.Wait()
}

const panelChildEnv = "KAIKI_TEST_PANEL"

func panelProcess(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainPanelProcess$") //nolint:gosec // G204: this test binary.
	cmd.Env = append(os.Environ(), panelChildEnv+"="+os.Getenv("XDG_CONFIG_HOME"), panelChildEnv+"_RUN="+os.Getenv("XDG_RUNTIME_DIR"))
	return cmd
}

func TestMainPanelProcess(t *testing.T) {
	root := os.Getenv(panelChildEnv)
	if root == "" {
		t.Skip("run by TestPluginPanelSecondCallCloses")
	}
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_RUNTIME_DIR", os.Getenv(panelChildEnv+"_RUN"))
	// As cmd/kaiki does.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	os.Exit(app.RunCLI(ctx, []string{"ui", "plugin:ocr"}, os.Stdout, os.Stderr))
}
