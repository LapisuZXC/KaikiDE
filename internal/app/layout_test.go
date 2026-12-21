package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

// The first command after an upgrade from 0.1 finds the active theme where 0.1
// kept it, in the cache, and moves it into the state dir.
func TestRunCLIMigratesLegacyStateOnFirstRun(t *testing.T) {
	home := isolateThemeHome(t)
	legacy := filepath.Join(home, ".cache", "kaiki", "state.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`{"theme":"shiro"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "current"}, &stdout, &stderr); code != 0 {
		t.Fatalf("theme current code=%d err=%q", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "shiro ") {
		t.Errorf("theme current = %q, want shiro from the migrated state", stdout.String())
	}
	if !strings.Contains(stderr.String(), "state.json") {
		t.Errorf("stderr = %q, want a note about the moved file", stderr.String())
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("legacy state.json kept: %v", err)
	}

	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"theme", "current"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Errorf("second run code=%d stderr=%q, want a silent no-op", code, stderr.String())
	}
}

// Go's flag package accepts every spelling below as a dry run, so none may migrate.
func TestRunCLIDryRunDoesNotMigrate(t *testing.T) {
	for _, flag := range []string{"--dry-run", "-dry-run", "--dry-run=true", "-dry-run=1"} {
		t.Run(flag, func(t *testing.T) {
			home := isolateThemeHome(t)
			legacy := filepath.Join(home, ".cache", "kaiki", "state.json")
			if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(legacy, []byte(`{"theme":"shiro"}`), 0o600); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			app.RunCLI(context.Background(), []string{"theme", "switch", "yomi", flag, "--no-notify"}, &stdout, &stderr)
			if _, err := os.Stat(filepath.Join(home, ".local", "state", "kaiki", "state.json")); !os.IsNotExist(err) {
				t.Errorf("dry run %s migrated state.json: %v", flag, err)
			}
		})
	}
}

func TestRunCLIDryRunFalseStillMigrates(t *testing.T) {
	home := isolateThemeHome(t)
	legacy := filepath.Join(home, ".cache", "kaiki", "state.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`{"theme":"shiro"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	app.RunCLI(context.Background(), []string{"theme", "current", "--dry-run=false"}, &stdout, &stderr)
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "kaiki", "state.json")); err != nil {
		t.Errorf("--dry-run=false did not migrate: %v", err)
	}
}
