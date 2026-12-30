package app_test

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// startRecorder runs a program that looks like a clipboard recorder writing to
// the history in cache, and returns a channel that closes when it has ended.
func startRecorder(t *testing.T, cache, script string) <-chan struct{} {
	t.Helper()
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	cmd := exec.CommandContext(t.Context(), sh) // #nosec G204 -- bash from PATH, in a test
	cmd.Args = []string{"wl-paste", "-c", script, "--watch", "cliphist", "store"}
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "XDG_CACHE_HOME=" + cache}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// It says so once its traps are set.
	if _, err := io.ReadFull(out, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = in.Close()
		<-ended
	})
	return ended
}

// lockHypr has the fake Hyprland run as a process with this cache directory.
func lockHypr(t *testing.T, runDir, cache string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "cat")
	cmd.Env = []string{"XDG_CACHE_HOME=" + cache}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Wait()
	})
	mustWriteAppFile(t, filepath.Join(runDir, "hypr", "apps-sig", "hyprland.lock"), strconv.Itoa(cmd.Process.Pid)+"\nwayland-1\n")
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

const (
	quietRecorder    = `printf r; read -r _; true`
	stubbornRecorder = `trap "" TERM; printf r; read -r _; true`
)

// putRecorderPrograms makes wl-paste and cliphist installed, whatever the machine has.
func putRecorderPrograms(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	for _, name := range []string{"wl-paste", "cliphist"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o700); err != nil { // #nosec G306 -- a program has to be executable
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

func recorderStarts(sent []string) int {
	return len(slices.DeleteFunc(sent, func(cmd string) bool { return !strings.Contains(cmd, "cliphist store") }))
}

func setClipboard(t *testing.T, on bool) {
	t.Helper()
	word := map[bool]string{true: "on", false: "off"}[on]
	if code, out, errOut := kaikiExit("feature", word, "clipboard"); code != 0 {
		t.Fatalf("feature %s clipboard = %d %q %q", word, code, out, errOut)
	}
}

func TestClipboardSwitch(t *testing.T) {
	for _, withKaikid := range []bool{true, false} {
		t.Run(map[bool]string{true: "kaikid", false: "alone"}[withKaikid], func(t *testing.T) {
			putRecorderPrograms(t)
			var runDir string
			if withKaikid {
				sockPath := setupTestDaemonSocket(t)
				runDir = filepath.Dir(sockPath)
			} else {
				runDir = filepath.Join(setupIsolatedEnv(t), "run")
			}
			sent := startAppsFakeHypr(t, runDir)
			lockHypr(t, runDir, t.TempDir())
			if withKaikid {
				cancel, done := startTestDaemon(t, filepath.Join(runDir, "kaiki.sock"))
				t.Cleanup(func() { cancel(); <-done })
			}
			if n := recorderStarts(sent()); n != 0 {
				t.Fatalf("kaikid started %d recorders the session did not", n)
			}
			cache := os.Getenv("XDG_CACHE_HOME")
			mine, stubborn := startRecorder(t, cache, quietRecorder), startRecorder(t, cache, stubbornRecorder)
			foreign := startRecorder(t, t.TempDir(), quietRecorder)

			setClipboard(t, false)
			eventually(t, "both recorders end", func() bool { return isClosed(mine) && isClosed(stubborn) })
			if isClosed(foreign) {
				t.Error("the recorder of another history was stopped")
			}

			// The session belongs to another home: nothing starts, and it is said.
			if _, _, errOut := kaikiExit("feature", "on", "clipboard"); !strings.Contains(errOut, "not recorded") || recorderStarts(sent()) != 0 {
				t.Errorf("on in a foreign session: %q, sent %q", errOut, sent())
			}
			lockHypr(t, runDir, cache)
			setClipboard(t, true)
			if n := recorderStarts(sent()); n != 2 {
				t.Errorf("on started %d recorders, want 2: %q", n, sent())
			}
			startRecorder(t, cache, quietRecorder)
			setClipboard(t, true)
			if n := recorderStarts(sent()); n != 2 {
				t.Errorf("on twice started more: %q", sent())
			}
		})
	}
}

func TestAnOffClipboardStaysOffWhenKaikidStarts(t *testing.T) {
	putRecorderPrograms(t)
	sockPath := setupTestDaemonSocket(t)
	mustWriteAppFile(t, filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "config", "kaiki", "features.json"), `{"disabled": ["clipboard"]}`)
	atLogin := startRecorder(t, os.Getenv("XDG_CACHE_HOME"), quietRecorder)
	cancel, done := startTestDaemon(t, sockPath)
	t.Cleanup(func() { cancel(); <-done })
	eventually(t, "the recorder of the login ends", func() bool { return isClosed(atLogin) })
	// One that a script starts later in the login.
	late := startRecorder(t, os.Getenv("XDG_CACHE_HOME"), quietRecorder)
	eventually(t, "the late recorder ends", func() bool { return isClosed(late) })
	// So is one that comes back after a switch.
	setClipboard(t, true)
	setClipboard(t, false)
	again := startRecorder(t, os.Getenv("XDG_CACHE_HOME"), quietRecorder)
	eventually(t, "the recorder that came back ends", func() bool { return isClosed(again) })
}

func TestCommandsOfAnOffClipboard(t *testing.T) {
	setupIsolatedEnv(t)
	setClipboard(t, false)
	for _, tt := range []struct {
		args []string
		code int
	}{
		{[]string{"menu", "clip"}, 3},
		{[]string{"menu", "--json", "clip", "--list"}, 3},
		{[]string{"tui", "clip"}, 3},
		{[]string{"ui", "clip"}, 0},
	} {
		if code, _, errOut := kaikiExit(tt.args...); code != tt.code || !strings.Contains(errOut, "kaiki feature on clipboard") {
			t.Errorf("%v = %d %q, want %d and the way back", tt.args, code, errOut, tt.code)
		}
	}
	if code, _, errOut := kaikiExit("menu", "clip", "--help"); strings.Contains(errOut, "is off") || code == 3 {
		t.Errorf("help of the off menu = %d %q", code, errOut)
	}
	if _, _, errOut := kaikiExit("menu", "keybinds", "--list"); strings.Contains(errOut, "feature on") {
		t.Errorf("another menu went too: %q", errOut)
	}
	if _, out, _ := kaikiExit("diag", "health"); strings.Contains(out, "cliphist") {
		t.Errorf("health misses a recorder that is meant to be gone:\n%s", out)
	}
}

func TestMethodsOfAnOffClipboardAreUnavailable(t *testing.T) {
	client, _ := settingsDaemon(t)
	mustCall(t, client, protocol.MethodFeaturesSet, map[string]any{"id": "clipboard", "enabled": false}, nil)
	for _, method := range []string{protocol.MethodClipList, protocol.MethodClipThumb, protocol.MethodClipCopy, protocol.MethodClipDelete, protocol.MethodClipWipe} {
		wantRPCCode(t, client, method, map[string]any{"raw_line": "1\tx"}, protocol.CodeUnavailable)
	}
}
