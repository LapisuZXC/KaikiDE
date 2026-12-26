package app_test

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

// lineBuffer is a bar that reads: what a stream wrote so far.
type lineBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lineBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lineBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// livePlugin installs a plugin whose live cell runs script, with one setting,
// in an empty config, and returns the config folder of kaiki.
func livePlugin(t *testing.T, script string) string {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	bin := filepath.Join(t.TempDir(), "feed")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // G306: the test runs it.
		t.Fatal(err)
	}
	mustWriteAppFile(t, filepath.Join(cfg, "kaiki", "plugins", "ocr", "plugin.json"), `{"api": 2, "name": "OCR",
 "bar": [{"id": "last", "icon": "X", "stream": ["`+bin+`"]}, {"id": "click", "icon": "C", "run": ["true"]}],
 "settings": [{"key": "language", "type": "choice", "title": "Language", "default": "jpn",
   "options": [{"value": "jpn", "title": "Japanese"}, {"value": "eng", "title": "English"}]}]}`)
	return filepath.Join(cfg, "kaiki")
}

// startStream runs the live cell and returns what the bar reads, and how to
// end it as Waybar does.
func startStream(t *testing.T) (out *lineBuffer, errOut *lineBuffer, stop func() int) {
	t.Helper()
	out, errOut = &lineBuffer{}, &lineBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- app.RunCLI(ctx, []string{"plugin", "stream", "ocr", "last"}, out, errOut) }()
	ended := false
	stop = func() int {
		ended = true
		cancel()
		select {
		case code := <-done:
			return code
		case <-time.After(10 * time.Second):
			t.Fatal("the stream did not end")
			return -1
		}
	}
	t.Cleanup(func() {
		if !ended {
			_ = stop()
		}
	})
	return out, errOut, stop
}

func TestPluginStreamPassesOnCheckedLinesWithTheIcon(t *testing.T) {
	livePlugin(t, `echo '{"text": "<b>", "class": "new"}'; echo junk; sleep 0.3; echo '{"text": "two"}'; exec sleep 60`)
	out, errOut, stop := startStream(t)
	eventually(t, "the second line", func() bool { return strings.Contains(out.String(), `"text":"X two"`) })
	if code := stop(); code != 0 {
		t.Errorf("code = %d", code)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], `"text":"X"`) || strings.Contains(lines[1], "<b>") || !strings.Contains(lines[1], `"class":"new"`) {
		t.Errorf("lines = %q", lines)
	}
	if !strings.Contains(errOut.String(), "not shown") {
		t.Errorf("nobody learns of the bad line: %q", errOut.String())
	}
}

// The word a click changed is in the environment at once: a plugin's author
// follows no file.
func TestPluginStreamStartsAgainWithNewSettings(t *testing.T) {
	livePlugin(t, `echo "{\"text\": \"$(echo "$KAIKI_PLUGIN_SETTINGS" | tr -dc 'a-z')\"}"; exec sleep 60`)
	out, _, _ := startStream(t)
	eventually(t, "the default", func() bool { return strings.Contains(out.String(), "X languagejpn") })
	if code, _, stderr := runPluginCLI(t, "set", "ocr", "language=eng"); code != 0 {
		t.Fatalf("set: %d %s", code, stderr)
	}
	eventually(t, "the new value", func() bool { return strings.Contains(out.String(), "X languageeng") })
}

// Nothing a program started outlives its cell, also when it does not listen
// to SIGTERM or left a child behind.
func TestPluginStreamLeavesNoProcess(t *testing.T) {
	dir := t.TempDir()
	livePlugin(t, `trap '' TERM; sleep 300 & echo $! > `+dir+`/child; echo $$ > `+dir+`/self; echo '{"text": "up"}'; while :; do sleep 0.1; done`)
	out, _, stop := startStream(t)
	eventually(t, "the program", func() bool { return strings.Contains(out.String(), "X up") })
	_ = stop()
	for _, name := range []string{"self", "child"} {
		pid := readPID(t, filepath.Join(dir, name))
		eventually(t, name+" to be gone", func() bool { return !running(pid) })
	}
}

func readPID(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the test's own file.
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

// running is false for a zombie: its parent, the test, may not collect it.
func running(pid string) bool {
	raw, err := os.ReadFile(filepath.Join("/proc", pid, "stat")) //nolint:gosec // G304: a process of the test.
	return err == nil && !strings.Contains(string(raw), ") Z ")
}

func TestPluginStreamSaysThatItsProgramStopped(t *testing.T) {
	livePlugin(t, `echo '{"text": "old"}'; exit 3`)
	out, errOut, _ := startStream(t)
	eventually(t, "the stopped cell", func() bool { return strings.Contains(out.String(), `"class":"stopped"`) })
	last := out.String()[strings.LastIndex(strings.TrimSpace(out.String()), "\n")+1:]
	if strings.Contains(last, "old") {
		t.Errorf("the old text stays: %s", last)
	}
	eventually(t, "a second start", func() bool { return strings.Count(out.String(), "X old") >= 2 })
	if !strings.Contains(errOut.String(), "exit status 3") {
		t.Errorf("stderr = %q", errOut.String())
	}
}

// A removed plugin ends its cell even where no bar reloads.
func TestPluginStreamEndsWhenThePluginGoes(t *testing.T) {
	cfg := livePlugin(t, `echo '{"text": "up"}'; exec sleep 60`)
	out, errOut := &lineBuffer{}, &lineBuffer{}
	done := make(chan int, 1)
	go func() {
		done <- app.RunCLI(context.Background(), []string{"plugin", "stream", "ocr", "last"}, out, errOut)
	}()
	eventually(t, "the program", func() bool { return strings.Contains(out.String(), "X up") })
	if err := os.RemoveAll(filepath.Join(cfg, "plugins", "ocr")); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code == 0 {
			t.Errorf("code = 0, stderr = %q", errOut.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the cell of a removed plugin keeps running")
	}
}

// closingBar takes some lines and is gone then.
type closingBar struct{ left int }

func (b *closingBar) Write(p []byte) (int, error) {
	if b.left == 0 {
		return 0, syscall.EPIPE
	}
	b.left--
	return len(p), nil
}

func TestPluginStreamEndsWithTheBar(t *testing.T) {
	livePlugin(t, `while :; do echo '{"text": "up"}'; sleep 0.05; done`)
	for _, lines := range []int{0, 1, 3} {
		done := make(chan int, 1)
		go func() {
			done <- app.RunCLI(context.Background(), []string{"plugin", "stream", "ocr", "last"}, &closingBar{left: lines}, &lineBuffer{})
		}()
		select {
		case code := <-done:
			if code != 0 {
				t.Errorf("after %d lines: code = %d", lines, code)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the stream outlives a bar that read %d lines", lines)
		}
	}
}

func TestPluginStreamKeepsAFastProgramFromFloodingTheBar(t *testing.T) {
	livePlugin(t, `i=0; while [ $i -lt 3000 ]; do i=$((i+1)); echo "{\"text\": \"n$i\"}"; done; exec sleep 60`)
	out, _, _ := startStream(t)
	eventually(t, "the last line", func() bool { return strings.Contains(out.String(), "X n3000") })
	if n := strings.Count(out.String(), "\n"); n > 60 {
		t.Errorf("%d lines reached the bar", n)
	}
}

func TestPluginStreamSkipsALineTooLongAndStaysAlive(t *testing.T) {
	livePlugin(t, `head -c 200000 /dev/zero | tr '\\0' x; echo; echo "{\"text\": \"$KAIKI_PLUGIN_SETTINGS\"}" | tr -d '{}"' | sed 's/^text: \(.*\)$/{"text": "\1"}/'; exec sleep 60`)
	out, errOut, _ := startStream(t)
	eventually(t, "the line after it", func() bool { return strings.Contains(out.String(), "X language:jpn") })
	if !strings.Contains(errOut.String(), "longer than 64 KiB") {
		t.Errorf("stderr = %q", errOut.String())
	}
	if code, _, stderr := runPluginCLI(t, "set", "ocr", "language=eng"); code != 0 {
		t.Fatal(stderr)
	}
	eventually(t, "the new value", func() bool { return strings.Contains(out.String(), "X language:eng") })
}

func TestPluginStreamOutlivesAHalfSavedManifest(t *testing.T) {
	cfg := livePlugin(t, `echo '{"text": "up"}'; exec sleep 60`)
	manifest := filepath.Join(cfg, "plugins", "ocr", "plugin.json")
	whole, err := os.ReadFile(manifest) //nolint:gosec // G304: the test's own file.
	if err != nil {
		t.Fatal(err)
	}
	out, _, _ := startStream(t)
	eventually(t, "the program", func() bool { return strings.Contains(out.String(), "X up") })
	mustWriteAppFile(t, manifest, `{"api": 2,`)
	eventually(t, "the class stopped", func() bool { return strings.Contains(out.String(), "stopped") })
	mustWriteAppFile(t, manifest, string(whole))
	eventually(t, "the program again", func() bool { return strings.Count(out.String(), "X up") == 2 })
}

const streamChildEnv = "KAIKI_TEST_STREAM"

// The bar may close the pipe before it sends a signal. Only a real standard
// output shows it: there the write raises SIGPIPE, so the command runs in a
// process of its own.
func TestPluginStreamLeavesNoProcessBehindAClosedPipe(t *testing.T) {
	if os.Getenv(streamChildEnv) != "" {
		t.Setenv("XDG_CONFIG_HOME", os.Getenv(streamChildEnv))
		os.Exit(app.RunCLI(context.Background(), []string{"plugin", "stream", "ocr", "last"}, os.Stdout, os.Stderr))
	}
	dir := t.TempDir()
	livePlugin(t, `sleep 300 & echo $! > `+dir+`/child; while :; do echo '{"text": "up"}'; sleep 0.05; done`)
	// TestMain sets the environment anew in the child.
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$") //nolint:gosec // G204: this test binary.
	cmd.Env = append(os.Environ(), streamChildEnv+"="+os.Getenv("XDG_CONFIG_HOME"))
	bar, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(bar).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "child")
	eventually(t, "the program", func() bool { _, err := os.Stat(child); return err == nil })
	pid := readPID(t, child)
	_ = bar.Close()
	if err := cmd.Wait(); err != nil {
		t.Errorf("the stream ended with %v", err)
	}
	eventually(t, "the child to be gone", func() bool { return !running(pid) })
}
