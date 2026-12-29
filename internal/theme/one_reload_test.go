package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// A switch asks for its companion's files once theme.lua is there, and reloads
// Hyprland itself only when the companion has not.
func TestSwitchLeavesTheReloadToSyncHypr(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		reloaded bool
		want     int
	}{
		"it has reloaded": {true, 0},
		"it has not":      {false, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			themeLua := filepath.Join(home, ".config", "hypr", "theme.lua")
			if err := os.MkdirAll(filepath.Dir(themeLua), 0o700); err != nil {
				t.Fatal(err)
			}
			hypr := &fakeHypr{}
			svc := newWithBaseThemes(t, theme.Deps{
				HomeDir: home, WaylandDisplay: "wayland-1", Hypr: hypr,
				Runner: &fakeRunner{}, Signaler: &fakeSignaler{}, ProcDir: t.TempDir(),
			})
			calls := 0
			_, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{
				NoNotify: true,
				SyncHypr: func(_ context.Context, got theme.ResolvedTheme) bool {
					calls++
					if _, err := os.Stat(themeLua); err != nil || got.ID != "yomi" {
						t.Errorf("called for %q before theme.lua was written: %v", got.ID, err)
					}
					return tc.reloaded
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if calls != 1 || hypr.reloaded != tc.want {
				t.Errorf("calls = %d, own reloads = %d, want 1 and %d", calls, hypr.reloaded, tc.want)
			}
		})
	}
}
