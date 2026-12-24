package deploy_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestPackPlanListsThemeTargets(t *testing.T) {
	t.Parallel()
	svc, home := newPlanService(t)
	pack := t.TempDir()
	mustWriteFile(t, filepath.Join(pack, "apps", "targets.json"), `{"targets":[
		{"name":"unit","template":"x.tmpl","output":"~/a/../.config/systemd/user/x.service","reload_cmd":["sh","-c","id"]},
		{"name":"quiet","template":"y.tmpl","output":"/abs/y"}
	],"font_apps":[{"program":"Pritunl"}]}`)
	for _, modules := range [][]string{nil, {"apps"}} {
		rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: true, Modules: modules})
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Targets) != 2 {
			t.Fatalf("Targets = %+v, want 2", rep.Targets)
		}
		unit, quiet := rep.Targets[0], rep.Targets[1]
		if want := filepath.Join(home, ".config", "systemd", "user", "x.service"); unit.Name != "unit" || unit.Output != want || !slices.Equal(unit.ReloadCmd, []string{"sh", "-c", "id"}) {
			t.Errorf("unit = %+v, want output %s and its command", unit, want)
		}
		if !slices.Equal(rep.FontApps, []string{"Pritunl"}) {
			t.Errorf("FontApps = %v", rep.FontApps)
		}
		if quiet.Output != "/abs/y" || len(quiet.ReloadCmd) != 0 {
			t.Errorf("quiet = %+v", quiet)
		}
	}
	// Nothing of it is installed with another module, so nothing is listed.
	rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: true, Modules: []string{"wm"}})
	if err != nil || len(rep.Targets) != 0 {
		t.Errorf("--only=wm: Targets = %+v, %v, want none", rep.Targets, err)
	}
}

// A file the plan cannot read cannot be shown, so it cannot be agreed to.
func TestPackWithUnreadableTargetsIsRefused(t *testing.T) {
	t.Parallel()
	svc, _ := newPlanService(t)
	repo := t.TempDir()
	pack := filepath.Join(repo, "packs", "p")
	mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 1, "name": "p"}`)
	mustWriteFile(t, filepath.Join(pack, "apps", "targets.json"), `{"targets":[`)
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: true}); !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "targets.json") {
		t.Errorf("err = %v, want ErrInvalidPack naming targets.json", err)
	}
	listing, err := deploy.ListPacks(repo)
	if err != nil || len(listing.Packs) != 1 || listing.Packs[0].Error == "" {
		t.Errorf("ListPacks = (%+v, %v), want the pack listed as one that cannot be applied", listing, err)
	}
}

// A pack's targets.json replaces the user's, so the plan compares the two: a
// switch the pack only leaves out changes as well.
func TestPackPlanListsBuiltinTargetsItSwitches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, mine, pack string
		on, off          []string
	}{
		{name: "no file yet", pack: `{"builtin":{"obsidian":true,"telegram":false,"waybar":false,"kitty":true}}`, on: []string{"obsidian"}, off: []string{"waybar"}},
		{name: "already so", mine: `{"builtin":{"obsidian":true}}`, pack: `{"builtin":{"obsidian":true}}`},
		{name: "left out by the pack", mine: `{"builtin":{"chromium":true,"waybar":false}}`, pack: `{"targets":[]}`, on: []string{"waybar"}, off: []string{"chromium"}},
		{name: "a broken file means the defaults", mine: `{"builtin":`, pack: `{"builtin":{"chromium":true}}`, on: []string{"chromium"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, home := newPlanService(t)
			if tt.mine != "" {
				mustWriteFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"), tt.mine)
			}
			pack := t.TempDir()
			mustWriteFile(t, filepath.Join(pack, "apps", "targets.json"), tt.pack)
			rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			var on, off []string
			for _, b := range rep.BuiltinTargets {
				if b.On {
					on = append(on, b.Name)
				} else {
					off = append(off, b.Name)
				}
				if b.Name == "obsidian" && !strings.Contains(b.Writes, "every Obsidian vault") {
					t.Errorf("obsidian writes %q, want the vaults named", b.Writes)
				}
			}
			if !slices.Equal(on, tt.on) || !slices.Equal(off, tt.off) {
				t.Errorf("on = %v, off = %v, want %v and %v", on, off, tt.on, tt.off)
			}
		})
	}
}
