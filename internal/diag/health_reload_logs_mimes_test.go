package diag_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestHealthReadsProcSocketWithoutGit(t *testing.T) {
	t.Parallel()

	// Health describes the desktop, not a source checkout: it must never run git,
	// whatever directory kaiki was started from.
	var gitCalls []string
	healthRunner := func(name string, args ...string) (string, string, error) {
		switch name {
		case "awww":
			return "eDP-1: 1920x1080, image: /tmp/wall.png", "", nil
		case "git":
			gitCalls = append(gitCalls, strings.Join(args, " "))
		}
		return "", "", nil
	}

	procDir := t.TempDir()
	makeFakeProcEntry(t, procDir, "101", "waybar", "waybar\x00-c\x00config")
	makeFakeProcEntry(t, procDir, "202", "kaikid", "kaikid")
	makeFakeProcEntry(t, procDir, "303", "wl-paste", "wl-paste\x00--type\x00text\x00--watch\x00cliphist\x00store")
	// The shell owns notifications since 0.3, so it is a daemon Health checks.
	makeFakeProcEntry(t, procDir, "404", "qs", "/usr/bin/qs\x00-c\x00kaiki")

	runDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(runDir, "kaiki.sock"), nil, 0o600); err != nil {
		t.Fatalf("create fake sock: %v", err)
	}

	svc := diag.New(diag.Deps{
		Hypr:       &fakeHypr{version: hypripc.VersionInfo{Tag: "v0.57.2"}},
		Runner:     &fakeRunner{fn: healthRunner},
		ProcDir:    procDir,
		RuntimeDir: runDir,
	})

	rep, err := svc.Health(context.Background())
	if err != nil {
		t.Fatalf("Health failed: %v", err)
	}
	assertHealthReport(t, rep)
	if len(gitCalls) != 0 {
		t.Errorf("Health ran git: %q", gitCalls)
	}
}

func assertHealthReport(t *testing.T, rep diag.HealthReport) {
	t.Helper()
	if rep.HyprVersion != "v0.57.2" || rep.HyprCompat != diag.CompatOK || !rep.KaikiSocketPresent {
		t.Errorf("Health header = %+v", rep)
	}
	for name, want := range map[string]bool{
		"waybar":         true,
		"kaikid":         true,
		"cliphist store": true,
		"qs -c kaiki":    true,
	} {
		if rep.Daemons[name] != want {
			t.Errorf("daemon %q = %v, want %v", name, rep.Daemons[name], want)
		}
	}
}

func TestReloadTargets(t *testing.T) {
	t.Parallel()

	procDir := t.TempDir()
	makeFakeProcEntry(t, procDir, "777", "waybar", "waybar")

	hypr := &fakeHypr{}
	runner := &fakeRunner{}
	sig := &fakeSignaler{}
	svc := diag.New(diag.Deps{
		Hypr:     hypr,
		Runner:   runner,
		Signaler: sig,
		ProcDir:  procDir,
	})

	rep, err := svc.Reload(context.Background(), "all")
	if err != nil {
		t.Fatalf("Reload all failed: %v", err)
	}
	if hypr.reloaded != 1 || len(rep.Steps) != 2 {
		t.Errorf("Reload = %+v (hypr.reloaded=%d)", rep, hypr.reloaded)
	}
	if len(sig.sent) != 1 || sig.sent[0].pid != 777 || sig.sent[0].sig != syscall.SIGUSR2 {
		t.Errorf("signals sent = %+v, want SIGUSR2 to pid 777", sig.sent)
	}
}

func TestLogsHyprAndJournal(t *testing.T) {
	t.Parallel()

	runDir := t.TempDir()
	logDir := filepath.Join(runDir, "hypr", "sig42")
	if err := os.MkdirAll(logDir, 0o750); err != nil {
		t.Fatalf("mkdir logDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(logDir, "hyprland.log"), []byte("l1\nl2\nl3\nl4\nl5\n"), 0o600); err != nil {
		t.Fatalf("write hyprland.log: %v", err)
	}

	runner := &fakeRunner{
		fn: func(name string, args ...string) (string, string, error) {
			return name + " " + strings.Join(args, " "), "", nil
		},
	}

	svc := diag.New(diag.Deps{
		Runner:        runner,
		RuntimeDir:    runDir,
		HyprSignature: "sig42",
	})

	hyprRes, err := svc.Logs(context.Background(), "hypr", 2)
	if err != nil {
		t.Fatalf("Logs hypr failed: %v", err)
	}
	if len(hyprRes.Lines) != 2 || hyprRes.Lines[0] != "l4" || hyprRes.Lines[1] != "l5" {
		t.Errorf("hypr lines = %q, want [l4 l5]", hyprRes.Lines)
	}

	portalRes, err := svc.Logs(context.Background(), "portal", 10)
	if err != nil {
		t.Fatalf("Logs portal failed: %v", err)
	}
	if len(portalRes.Lines) != 1 || !strings.Contains(portalRes.Lines[0], "xdg-desktop-portal*") {
		t.Errorf("portal lines = %q", portalRes.Lines)
	}

	// By who wrote the line, not by what it says; and no -g, which also turns
	// the order around.
	barRes, err := svc.Logs(context.Background(), "waybar", 10)
	if err != nil {
		t.Fatalf("Logs waybar failed: %v", err)
	}
	want := "journalctl --user -n 10 --no-pager _COMM=waybar + SYSLOG_IDENTIFIER=waybar + _SYSTEMD_USER_UNIT=waybar.service + USER_UNIT=waybar.service"
	if len(barRes.Lines) != 1 || barRes.Lines[0] != want {
		t.Errorf("waybar command = %q, want %q", barRes.Lines, want)
	}
}

func TestMimesQueriesDefaults(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{
		fn: func(_ string, args ...string) (string, string, error) {
			if len(args) == 3 && args[2] == "text/markdown" {
				return "obsidian.desktop", "", nil
			}
			return "kaiki-nvim.desktop", "", nil
		},
	}

	svc := diag.New(diag.Deps{Runner: runner})
	rep, err := svc.Mimes(context.Background())
	if err != nil {
		t.Fatalf("Mimes failed: %v", err)
	}
	if len(rep.Entries) < 10 {
		t.Fatalf("Mimes entries = %d, want >= 10", len(rep.Entries))
	}

	foundMD := false
	for _, e := range rep.Entries {
		if e.MIME == "text/markdown" && e.Handler == "obsidian.desktop" {
			foundMD = true
		}
	}
	if !foundMD {
		t.Errorf("text/markdown -> obsidian.desktop not found in %+v", rep.Entries)
	}
}

func TestLogsAndMimesAndReloadEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("logs rejects unknown service", func(t *testing.T) {
		t.Parallel()
		_, err := diag.New(diag.Deps{Runner: &fakeRunner{}}).Logs(context.Background(), "-x", 10)
		if !errors.Is(err, diag.ErrInvalidArgument) {
			t.Errorf("err = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run("logs surfaces journalctl errors", func(t *testing.T) {
		t.Parallel()
		runner := &fakeRunner{fn: func(string, ...string) (string, string, error) {
			return "", "journal unavailable", exec.ErrNotFound
		}}
		_, err := diag.New(diag.Deps{Runner: runner}).Logs(context.Background(), "waybar", 5)
		if !errors.Is(err, diag.ErrUnavailable) {
			t.Errorf("err = %v, want ErrUnavailable", err)
		}
	})

	t.Run("mimes surfaces missing xdg-mime", func(t *testing.T) {
		t.Parallel()
		runner := &fakeRunner{fn: func(string, ...string) (string, string, error) {
			return "", "", exec.ErrNotFound
		}}
		_, err := diag.New(diag.Deps{Runner: runner}).Mimes(context.Background())
		if !errors.Is(err, diag.ErrUnavailable) {
			t.Errorf("err = %v, want ErrUnavailable", err)
		}
	})

	t.Run("reload reports failures and unknown target", func(t *testing.T) {
		t.Parallel()
		hypr := &fakeHypr{configErrors: []string{"lua syntax error"}}
		runner := &fakeRunner{fn: func(string, ...string) (string, string, error) {
			return "", "swaync down", diag.ErrCommandFailed
		}}
		svc := diag.New(diag.Deps{Hypr: hypr, Runner: runner, Signaler: &fakeSignaler{}, ProcDir: t.TempDir()})
		if _, err := svc.Reload(context.Background(), "bogus"); !errors.Is(err, diag.ErrInvalidArgument) {
			t.Errorf("unknown target err = %v, want ErrInvalidArgument", err)
		}
		rep, err := svc.Reload(context.Background(), "all")
		if err != nil {
			t.Fatalf("Reload all err = %v", err)
		}
		for _, st := range rep.Steps {
			if st.OK {
				t.Errorf("step %s unexpectedly OK", st.Target)
			}
		}
	})
}

// KaikiDE's shell owns notifications now: "all" must not call swaync-client,
// which a fresh install no longer has. An explicit "swaync" still reloads it
// for people who kept SwayNC.
func TestReloadAllLeavesSwayNCOut(t *testing.T) {
	t.Parallel()
	var called []string
	runner := &fakeRunner{fn: func(name string, _ ...string) (string, string, error) {
		called = append(called, name)
		return "", "", nil
	}}
	svc := diag.New(diag.Deps{Hypr: &fakeHypr{}, Runner: runner, Signaler: &fakeSignaler{}, ProcDir: t.TempDir()})
	rep, err := svc.Reload(context.Background(), "all")
	if err != nil {
		t.Fatalf("Reload all err = %v", err)
	}
	for _, st := range rep.Steps {
		if st.Target == "swaync" {
			t.Errorf("reload all ran a swaync step: %+v", st)
		}
	}
	if len(called) != 0 {
		t.Errorf("reload all ran %v, want no external command", called)
	}
	rep, err = svc.Reload(context.Background(), "swaync")
	if err != nil || len(rep.Steps) != 1 || rep.Steps[0].Target != "swaync" {
		t.Errorf("reload swaync = %+v, %v; want one swaync step", rep, err)
	}
}
