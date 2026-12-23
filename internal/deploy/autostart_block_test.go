package deploy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// SDDM starts a session through bash --login, which sources ~/.bash_profile too.
func TestAutostartBlockStartsHyprlandOnlyFromATextLogin(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	svc, cfgDir := newDefaultsService(t)
	home := filepath.Dir(cfgDir)
	if _, err := svc.Apply(t.Context(), deploy.ApplyOptions{Autostart: true, SkipSystemd: true}); err != nil {
		t.Fatal(err)
	}
	stubs := t.TempDir()
	for name, body := range map[string]string{"uwsm": "exit 0", "systemd-cat": "echo started"} {
		if err := os.WriteFile(filepath.Join(stubs, name), []byte("#!"+bash+"\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // G306: a stub has to be executable.
			t.Fatal(err)
		}
	}
	for session, want := range map[string]bool{"": true, "XDG_SESSION_TYPE=tty": true, "XDG_SESSION_TYPE=wayland": false, "XDG_SESSION_TYPE=x11": false} {
		cmd := exec.CommandContext(t.Context(), bash, "--norc", filepath.Join(home, ".bash_profile")) //nolint:gosec // G204: a fixed shell on a file this test wrote.
		cmd.Env = []string{"HOME=" + home, "PATH=" + stubs, "XDG_VTNR=1", session}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v\n%s", session, err, out)
		}
		if got := strings.Contains(string(out), "started"); got != want {
			t.Errorf("with %q the block started Hyprland = %v, want %v", session, got, want)
		}
	}
}
