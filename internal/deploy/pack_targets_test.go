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
	]}`)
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
