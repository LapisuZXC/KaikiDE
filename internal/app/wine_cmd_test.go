package app_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func TestWineCommand(t *testing.T) {
	setupDeployConsentEnv(t)
	for _, tc := range []struct {
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{[]string{"--json", "status"}, 0, `"state": "none"`, ""},
		{[]string{"status"}, 0, "kaiki wine setup", ""},
		{[]string{"reset", "--dry-run"}, 0, "there is no", ""},
		{[]string{"driver"}, 2, "", "Usage:"},
		{[]string{"driver", "mac"}, 1, "", "wayland or x11"},
		{[]string{"driver", "x11"}, 1, "", "kaiki wine setup"},
		{[]string{"setup", "now"}, 2, "", "Usage:"},
		{[]string{"install"}, 2, "", "unknown subcommand"},
	} {
		var stdout, stderr bytes.Buffer
		code := app.RunCLI(t.Context(), append([]string{"wine"}, tc.args...), &stdout, &stderr)
		if code != tc.code || !strings.Contains(stdout.String(), tc.stdout) || !strings.Contains(stderr.String(), tc.stderr) {
			t.Errorf("wine %q = %d, %q, %q; want %d, %q, %q", tc.args, code, stdout.String(), stderr.String(), tc.code, tc.stdout, tc.stderr)
		}
	}
}
