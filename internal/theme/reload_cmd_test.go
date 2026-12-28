package theme_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type failingRunner struct{ err error }

func (r failingRunner) Run(context.Context, string, ...string) (string, string, error) {
	return "", "", r.err
}

// A reload_cmd that was stopped is reported and does not fail the switch. A
// plain failure is not: pkill fails whenever the app is not running.
func TestStoppedReloadCmdIsReported(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err    error
		failed int
	}{
		"stopped": {fmt.Errorf("slow did not finish in 30s: %w", context.DeadlineExceeded), 1},
		"failed":  {errors.New("exit status 1"), 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			cfgDir := filepath.Join(home, ".config")
			if err := os.MkdirAll(filepath.Join(cfgDir, "kaiki", "templates"), 0o750); err != nil {
				t.Fatal(err)
			}
			writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "templates", "mine.tmpl"), "{{ .Colors.BG0 }}\n")
			writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "targets.json"),
				`{"targets": [{"name": "mine", "template": "mine.tmpl", "output": "~/.config/mine/colors", "reload_cmd": ["slow"]}]}`)
			svc := newWithBaseThemes(t, theme.Deps{
				HomeDir: home, ConfigDir: cfgDir, DataDir: filepath.Join(home, "data"),
				StateFile: filepath.Join(home, "state.json"), WaylandDisplay: "wayland-1",
				LookPath: func(string) (string, error) { return "", os.ErrNotExist },
				Runner:   failingRunner{c.err},
			})
			rep, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{NoNotify: true})
			if err != nil || rep.Failed != c.failed {
				t.Fatalf("Apply = (failed %d, %v), want %d: %+v", rep.Failed, err, c.failed, rep.Results)
			}
			for _, r := range rep.Results {
				if r.Error != "" && !strings.Contains(r.Error, "reload_cmd: slow did not finish") {
					t.Errorf("%+v does not name the command", r)
				}
			}
			if got := readFileStr(t, filepath.Join(cfgDir, "mine", "colors")); got == "" {
				t.Error("the file was not written")
			}
		})
	}
}
