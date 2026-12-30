package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// Without a server tmux has nothing to reload: asking anyway fails, and put an
// error into the trace of every theme switch. The next server reads theme.conf
// when it starts.
func TestTmuxIsAskedOnlyWhenItsServerRuns(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // G306: a fake program must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for name, tc := range map[string]struct {
		comm string
		want bool
	}{
		"server":      {"tmux: server", true},
		"client only": {"tmux: client", false},
		"nothing":     {"bash", false},
	} {
		t.Run(name, func(t *testing.T) {
			home, proc := t.TempDir(), t.TempDir()
			seedProc(t, proc, "77", tc.comm)
			runner := &fakeRunner{}
			svc := newWithBaseThemes(t, theme.Deps{
				HomeDir: home, WaylandDisplay: "wayland-1",
				Runner: runner, Signaler: &fakeSignaler{}, ProcDir: proc,
			})
			if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
				t.Fatal(err)
			}
			if got := runner.hasCall("tmux"); got != tc.want {
				t.Errorf("tmux asked = %t, want %t", got, tc.want)
			}
			if _, err := os.Stat(filepath.Join(home, ".config", "tmux", "theme.conf")); err != nil {
				t.Errorf("the colors were not written: %v", err)
			}
		})
	}
}
