package app_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func runLoginCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	setupDeployConsentEnv(t)
	var stdout, stderr bytes.Buffer
	code := app.RunCLIWithInput(t.Context(), append([]string{"login"}, args...), app.Input{}, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestLoginChangesNeedConsent(t *testing.T) {
	for _, action := range []string{"enable", "disable"} {
		if code, _, stderr := runLoginCLI(t, action); code != 2 || !strings.Contains(stderr, "--yes") {
			t.Errorf("login %s without a terminal = (%d, %q), want exit 2 with a --yes hint", action, code, stderr)
		}
	}
}

func TestLoginStatusAndUsage(t *testing.T) {
	if code, out, _ := runLoginCLI(t, "--json", "status"); code != 0 || !strings.Contains(out, `"display_manager"`) {
		t.Errorf("status = (%d, %q)", code, out)
	}
	if code, _, stderr := runLoginCLI(t, "autologin"); code != 2 || !strings.Contains(stderr, "unknown subcommand") {
		t.Errorf("unknown subcommand = (%d, %q)", code, stderr)
	}
}
