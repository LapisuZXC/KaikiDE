package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func TestRunCLIAnimStatusAndSet(t *testing.T) {
	tmp := setupAnimCLIEnv(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"anim", "--json", "status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("anim status code=%d err=%q", code, stderr.String())
	}
	var st anim.StatusReport
	if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.Resolution.EffectiveEngine != anim.EngineNative || !st.Resolution.Fallback {
		t.Errorf("anim status = %+v, want native fallback when unbuilt", st)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{
		"anim", "--json", "set",
		"--engine=native", "--style=liquid", "--intensity=reduced", "--speed=fast", "--drag=false", "--blur=false", "--no-apply",
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("anim set code=%d err=%q", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(tmp, "config", "kaiki", "anim.json")); err != nil {
		t.Errorf("anim.json not written: %v", err)
	}
}

// A dry run answers with what the real command would print and leaves anim.json
// and animations.lua as they are, whether or not they exist.
func TestRunCLIAnimSetDryRunChangesNothing(t *testing.T) {
	tmp := setupAnimCLIEnv(t)
	animJSON := filepath.Join(tmp, "config", "kaiki", "anim.json")
	animLua := filepath.Join(tmp, "cache", "kaiki", "animations.lua")
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), append([]string{"anim"}, args...), &stdout, &stderr); code != 0 {
			t.Fatalf("anim %v code=%d err=%q", args, code, stderr.String())
		}
		return stdout.String()
	}

	var rep anim.ApplyReport
	out := run("--json", "set", "--style=paper", "--dry-run")
	if err := json.Unmarshal([]byte(out), &rep); err != nil || !rep.DryRun || rep.Written || rep.Config.WindowStyle != anim.StylePaper {
		t.Errorf("anim set --dry-run = (%+v, %v), want a dry run with style paper", rep, err)
	}
	for _, path := range []string{animJSON, animLua} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s exists after a dry run (stat err = %v)", path, err)
		}
	}

	run("set", "--speed=fast", "--no-apply")
	before, err := os.ReadFile(filepath.Clean(animJSON))
	if err != nil {
		t.Fatal(err)
	}
	if out := run("set", "--speed=smooth", "--no-apply", "--dry-run"); !strings.Contains(out, "Would save anim config") || !strings.Contains(out, "speed=smooth") {
		t.Errorf("anim set --no-apply --dry-run printed %q", out)
	}
	if after, err := os.ReadFile(filepath.Clean(animJSON)); err != nil || !bytes.Equal(before, after) {
		t.Errorf("anim.json changed by a dry run (%v):\n%s", err, after)
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"anim", "set", "--style=nonsense", "--dry-run"}, &stdout, &stderr); code == 0 {
		t.Errorf("a dry run accepted an unknown style: %q", stdout.String())
	}
}

func TestRunCLIAnimApplyDryRunAndWrite(t *testing.T) {
	tmp := setupAnimCLIEnv(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"anim", "--json", "apply", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("anim apply --dry-run code=%d err=%q", code, stderr.String())
	}
	var dry anim.ApplyReport
	if err := json.Unmarshal(stdout.Bytes(), &dry); err != nil || !dry.DryRun {
		t.Errorf("anim apply dry-run = (%+v, %v)", dry, err)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"anim", "apply", "--quiet"}, &stdout, &stderr); code != 0 {
		t.Fatalf("anim apply code=%d err=%q", code, stderr.String())
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(tmp, "cache", "kaiki", "animations.lua")))
	if err != nil || !strings.Contains(string(raw), `hl.curve("wind"`) {
		t.Errorf("animations.lua missing or invalid (err=%v)", err)
	}
}

func setupAnimCLIEnv(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "run"))
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	return tmp
}

func TestRunCLIAnimRejectsBadArgs(t *testing.T) {
	setupAnimCLIEnv(t)

	for _, args := range [][]string{
		{"anim", "unknown"},
		{"anim", "status", "extra"},
		{"anim", "apply", "extra"},
		{"anim", "set", "--drag=maybe"},
		{"anim", "set", "--engine=invalid", "--no-apply"},
		{"anim", "build-hyprimate", "extra"},
		{"anim", "build-hyprimate", "--jobs=-1"},
		{"anim", "rebuild-hyprimate", "extra"},
		{"anim", "rebuild-hyprimate", "--jobs=-1"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

func TestRunCLIAnimBuildPassesRefToBuilder(t *testing.T) {
	setupAnimCLIEnv(t)

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"anim", "build-hyprimate", "--ref=a..b"}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), `unsafe git ref "a..b"`) {
		t.Errorf("build-hyprimate --ref=a..b code = %d stderr = %q, want the builder to reject the ref", code, stderr.String())
	}
}
