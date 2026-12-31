package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// reloadCounter is a Hyprland that notes which of the files it reads are there
// at each reload.
type reloadCounter struct {
	theme.HyprReloader
	files   []string
	reloads []int
}

func (r *reloadCounter) Reload(context.Context) error {
	n := 0
	for _, f := range r.files {
		if _, err := os.Stat(f); err == nil {
			n++
		}
	}
	r.reloads = append(r.reloads, n)
	return nil
}

func (*reloadCounter) SetCursor(context.Context, string, int) error { return nil }
func (*reloadCounter) Version(context.Context) (hypripc.VersionInfo, error) {
	return hypripc.VersionInfo{}, nil
}
func (*reloadCounter) PluginList(context.Context) ([]hypripc.PluginInfo, error) { return nil, nil }
func (*reloadCounter) PluginLoad(context.Context, string) error                 { return nil }
func (*reloadCounter) PluginUnload(context.Context, string) error               { return nil }
func (*reloadCounter) Eval(context.Context, string) error                       { return nil }
func (*reloadCounter) ConfigErrors(context.Context) ([]string, error)           { return nil, nil }

func TestThemeSwitchReloadsHyprlandOnce(t *testing.T) {
	for name, off := range map[string]bool{"colors and animations": false, "Hyprland's colors turned off": true} {
		t.Run(name, func(t *testing.T) {
			tmp := setupAnimCLIEnv(t)
			config, cache := filepath.Join(tmp, "config"), filepath.Join(tmp, "cache")
			if err := os.MkdirAll(filepath.Join(config, "hypr"), 0o700); err != nil {
				t.Fatal(err)
			}
			themeLua := filepath.Join(config, "hypr", "theme.lua")
			hypr := &reloadCounter{}
			themes := theme.New(theme.Deps{
				HomeDir: tmp, ConfigDir: config, CacheDir: cache,
				WaylandDisplay: "wayland-1", Hypr: hypr, ProcDir: t.TempDir(),
			})
			anims := anim.New(anim.Deps{
				HomeDir: tmp, ConfigDir: config, CacheDir: cache,
				WaylandDisplay: "wayland-1", Hypr: hypr,
			})
			want := 2
			if off {
				path := filepath.Join(config, "kaiki", "targets.json")
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(`{"builtin":{"hyprland":false}}`), 0o600); err != nil {
					t.Fatal(err)
				}
				want = 1 // only the animations are there to read
			}
			hypr.files = []string{themeLua, anims.OutputLuaPath()}

			rep, err := app.SwitchTheme(context.Background(), themes, anims, "kage", theme.ApplyOptions{NoNotify: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(hypr.reloads) != 1 || hypr.reloads[0] != want {
				t.Errorf("files present at each reload = %v, want one reload with %d", hypr.reloads, want)
			}
			lua, err := os.ReadFile(anims.OutputLuaPath())
			if err != nil || !strings.Contains(string(lua), "hl.") {
				t.Errorf("animations.lua of %s: %v", rep.ThemeID, err)
			}
		})
	}
}
