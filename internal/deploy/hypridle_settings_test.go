package deploy_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
)

// A deploy must not put the shipped timeouts back over the ones the user set
// in the desktop settings.
func TestApplyRendersHypridleFromTheDesktopSettings(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	svc := deploy.New(deploy.Deps{
		HomeDir:      home,
		ConfigDir:    cfgDir,
		DataDir:      filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:     func(string) (string, error) { return "", os.ErrNotExist },
		IdleTimeouts: func() hypridle.Timeouts { return hypridle.Timeouts{Lock: 120, DPMS: 150} },
	})
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got := readStr(t, filepath.Join(cfgDir, "hypr", "hypridle.conf"))
	if !strings.Contains(got, "timeout = 120\n") || !strings.Contains(got, "timeout = 150\n") || strings.Contains(got, "systemctl suspend") {
		t.Errorf("hypridle.conf does not follow the settings (lock 120, screen off 150, no suspend):\n%s", got)
	}
}
