package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/diag"
)

func TestRunCLI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "no args prints help",
			args:       nil,
			wantCode:   0,
			wantStdout: "Usage: kaiki",
		},
		{
			name:       "version prints build version",
			args:       []string{"version"},
			wantCode:   0,
			wantStdout: "kaiki 0.0.0-dev",
		},
		{
			name:       "diag help prints diag subcommands",
			args:       []string{"diag", "help"},
			wantCode:   0,
			wantStdout: "Usage: kaiki diag",
		},
		{
			name:       "unknown diag subcommand returns exit code 2",
			args:       []string{"diag", "bogus"},
			wantCode:   2,
			wantStderr: `unknown diag subcommand "bogus"`,
		},
		{
			name:       "unknown command returns exit code 2",
			args:       []string{"nonexistent"},
			wantCode:   2,
			wantStderr: `unknown command "nonexistent"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			gotCode := app.RunCLI(context.Background(), tc.args, &stdout, &stderr)

			if gotCode != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stdout=%q stderr=%q)", gotCode, tc.wantCode, stdout.String(), stderr.String())
			}
			if tc.wantStdout != "" && !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Errorf("stdout = %q, want substring %q", stdout.String(), tc.wantStdout)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr.String(), tc.wantStderr)
			}
		})
	}
}

func TestRunCLIDiagSampleAndJSON(t *testing.T) {
	t.Parallel()

	imgPath := filepath.Join(t.TempDir(), "swatch.png")
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.SetRGBA(0, 0, color.RGBA{R: 0, G: 0, B: 0, A: 255})
	img.SetRGBA(1, 1, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(imgPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"diag", "sample", imgPath, "0,0", "1,1"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("text sample code = %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "21.00:1") {
		t.Errorf("text output = %q, want WCAG 21.00:1", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"diag", "--json", "sample", imgPath, "0,0", "1,1"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("json sample code = %d, stderr=%q", code, stderr.String())
	}
	var rep diag.SampleReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("decode json sample: %v (raw=%q)", err, stdout.String())
	}
	if !rep.HasContrast || rep.ContrastRatio < 20.99 {
		t.Errorf("json report = %+v, want contrast ~21", rep)
	}
}

func TestRunCLIDiagAssetCheckExitCodes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "small.png"), buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}

	var stdout, stderr bytes.Buffer
	// At default 1920x1080 threshold, a 100x100 image yields LOW_RES and exit code 1.
	code := app.RunCLI(context.Background(), []string{"diag", "asset-check", dir}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stdout.String(), "LOW_RES") {
		t.Errorf("default threshold: code=%d stdout=%q stderr=%q, want code 1 + LOW_RES", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"diag", "asset-check", "--min-width=64", "--min-height=64", dir}, &stdout, &stderr)
	if code != 0 {
		t.Errorf("custom threshold: code=%d stderr=%q, want 0", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"diag", "asset-check", "--min-width=0", dir}, &stdout, &stderr)
	if code != 2 {
		t.Errorf("non-positive min-width: code=%d, want 2", code)
	}
}

func TestRunCLIDiagRejectsExtraArgs(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"diag", "health", "--json"},
		{"diag", "mimes", "extra"},
		{"diag", "hypr", "state", "extra"},
		{"diag", "reload", "all", "extra"},
		{"diag", "logs", "bogus"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

func TestRunCLIDiagHyprAndLogsEndToEnd(t *testing.T) {
	runDir := t.TempDir()
	hyprDir := filepath.Join(runDir, "hypr", "test-sig")
	if err := os.MkdirAll(hyprDir, 0o750); err != nil {
		t.Fatalf("mkdir hyprDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hyprDir, "hyprland.log"), []byte("boot\nready\n"), 0o600); err != nil {
		t.Fatalf("write hyprland.log: %v", err)
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", filepath.Join(hyprDir, ".socket.sock"))
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	done := make(chan struct{})
	go serveAppFakeHypr(ln, done)
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	t.Setenv("XDG_RUNTIME_DIR", runDir)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "test-sig")

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"diag", "--json", "hypr", "errors"}, &stdout, &stderr); code != 0 {
		t.Fatalf("hypr errors code=%d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "[]" {
		t.Errorf("hypr errors json = %q, want []", stdout.String())
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"diag", "hypr", "version"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "v0.57.2") {
		t.Errorf("hypr version code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"diag", "logs", "hypr", "1"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "ready") {
		t.Errorf("logs hypr code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
}

func serveAppFakeHypr(ln net.Listener, done chan<- struct{}) {
	defer close(done)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer func() { _ = c.Close() }()
			raw, _ := io.ReadAll(c)
			switch string(raw) {
			case "/configerrors":
				_, _ = io.WriteString(c, "\n")
			case "j/version":
				_, _ = io.WriteString(c, `{"branch":"main","commit":"abc","tag":"v0.57.2","flags":[]}`)
			default:
				_, _ = io.WriteString(c, "ok")
			}
		}(conn)
	}
}

func TestRunDaemonVersion(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := app.RunDaemon(context.Background(), []string{"version"}, &stdout, &stderr, app.Hardware{})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "kaikid 0.0.0-dev") {
		t.Errorf("stdout = %q, want kaikid version", stdout.String())
	}
}

func TestRunCLIDiagHealthReportsKaikiVersion(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"diag", "--json", "health"}, &stdout, &stderr); code != 0 {
		t.Fatalf("diag health: code=%d stderr=%q", code, stderr.String())
	}
	var rep struct {
		KaikiVersion string `json:"kaiki_version"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || rep.KaikiVersion != app.Version {
		t.Fatalf("kaiki_version = %q (%v), want %q\n%s", rep.KaikiVersion, err, app.Version, stdout.String())
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"diag", "health"}, &stdout, &stderr); code != 0 {
		t.Fatalf("diag health text: code=%d", code)
	}
	if !strings.Contains(stdout.String(), "kaiki="+app.Version) {
		t.Errorf("text health lacks kaiki=%s:\n%s", app.Version, stdout.String())
	}
}
