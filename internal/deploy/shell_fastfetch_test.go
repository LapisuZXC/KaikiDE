package deploy_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// TestShellBlockRunsFastfetchOncePerKittyWindow runs the injected ~/.bashrc block in a
// real interactive bash with a stub fastfetch, so it checks behavior, not wording.
func TestShellBlockRunsFastfetchOncePerKittyWindow(t *testing.T) {
	t.Parallel()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	home := t.TempDir()
	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		CacheDir:  filepath.Join(home, ".cache", "kaiki"),
		Version:   "0.1.0-test",
		Runner:    &fakeRunner{},
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
		ApplyTheme: func(context.Context, bool) error {
			return nil
		},
		ApplyAnim: func(context.Context, bool) error {
			return nil
		},
	})
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{Shell: true, SkipOMB: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	stubDir := t.TempDir()
	marker := filepath.Join(stubDir, "ran")
	stub := "#!/bin/sh\necho x >> '" + marker + "'\n"
	if err := os.WriteFile(filepath.Join(stubDir, "fastfetch"), []byte(stub), 0o700); err != nil { //nolint:gosec // test stub must be executable
		t.Fatal(err)
	}

	cases := []struct {
		name string
		env  []string
		want bool
	}{
		{"new kitty window", []string{"KITTY_PID=100", "KITTY_WINDOW_ID=3"}, true},
		{"not in kitty", nil, false},
		{"fastfetch not installed", []string{"KITTY_PID=100", "KITTY_WINDOW_ID=3", "PATH=/nonexistent"}, false},
		{"nested shell in the same window", []string{"KITTY_PID=100", "KITTY_WINDOW_ID=3", "KAIKI_FASTFETCH_SHOWN=100:3"}, false},
		{"window opened from a shell that already fetched", []string{"KITTY_PID=100", "KITTY_WINDOW_ID=4", "KAIKI_FASTFETCH_SHOWN=100:3"}, true},
	}
	for _, tc := range cases {
		_ = os.Remove(marker)
		cmd := exec.CommandContext(context.Background(), bash, "--noprofile", "--norc", "-i", "-c", `source "$0"`, filepath.Join(home, ".bashrc")) //nolint:gosec // fixed test command
		cmd.Env = append([]string{"HOME=" + home, "PATH=" + stubDir + ":/usr/bin:/bin", "TERM=dumb"}, tc.env...)
		out, err := cmd.CombinedOutput()
		if err != nil || strings.Contains(string(out), "not found") {
			t.Fatalf("%s: bash: %v\n%s", tc.name, err, out)
		}
		_, statErr := os.Stat(marker)
		if got := statErr == nil; got != tc.want {
			t.Errorf("%s: fastfetch ran = %v, want %v", tc.name, got, tc.want)
		}
	}
}
