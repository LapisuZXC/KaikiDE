package deploy_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// A pack's AUR list is recorded next to pkg_user.lst, so scripts/install.sh
// can install it later; rollback takes the lines back.
func TestPackV2RecordsAURPackages(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	aurList := filepath.Join(cfg, "kaiki", "pkg_aur.lst")
	mustWriteFile(t, aurList, "paru-bin\n")
	pack := v2Pack(t, "kaiki-jp", map[string]string{
		"packages/pkg_user.lst": "tesseract\n",
		"packages/pkg_aur.lst":  "mcomix # reader\nparu-bin\n",
	})

	plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if got := readStr(t, aurList); got != "paru-bin\n" {
		t.Errorf("dry run changed pkg_aur.lst: %q", got)
	}
	if !slices.ContainsFunc(plan.Actions, func(a deploy.ActionResult) bool {
		return a.Name == "pkg-aur-list" && a.Path == aurList && a.Status == "dry-run" && a.Detail == "additive"
	}) {
		t.Errorf("plan has no pkg-aur-list action: %+v", plan.Actions)
	}

	for range 2 { // the second apply adds nothing
		applyPack(t, svc, deploy.PackOptions{Path: pack})
		if got := readStr(t, aurList); got != "paru-bin\nmcomix # reader\n" {
			t.Errorf("pkg_aur.lst = %q", got)
		}
	}
	if got := readStr(t, filepath.Join(cfg, "kaiki", "pkg_user.lst")); got != "tesseract\n" {
		t.Errorf("pkg_user.lst = %q, the AUR names must stay out of it", got)
	}

	for range 2 {
		if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
			t.Fatalf("Rollback: %v", err)
		}
	}
	if got := readStr(t, aurList); got != "paru-bin\n" {
		t.Errorf("pkg_aur.lst after rollback = %q", got)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "pkg_user.lst"))

	// Without the packages module the list is left alone.
	applyPack(t, svc, deploy.PackOptions{Path: pack, Modules: []string{"wm"}})
	if got := readStr(t, aurList); got != "paru-bin\n" {
		t.Errorf("pkg_aur.lst with --only=wm = %q", got)
	}
}

// An export carries the recorded AUR list and says version 2, the only
// version that reads it; applied elsewhere, the names are still AUR names.
func TestPackExportCarriesAURList(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "pkg_user.lst"), "tesseract\n")
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "pkg_aur.lst"), "mcomix\n")
	out := filepath.Join(t.TempDir(), "exported")
	if _, err := svc.ExportPack(context.Background(), deploy.PackExportOptions{Output: out, Name: "mine"}); err != nil {
		t.Fatalf("ExportPack: %v", err)
	}
	if got := readStr(t, filepath.Join(out, "packages", "pkg_aur.lst")); got != "mcomix\n" {
		t.Errorf("exported pkg_aur.lst = %q", got)
	}
	var manifest deploy.PackManifest
	if err := json.Unmarshal([]byte(readStr(t, filepath.Join(out, "pack.json"))), &manifest); err != nil || manifest.Version != 2 {
		t.Errorf("exported pack.json version = %d (err=%v), want 2", manifest.Version, err)
	}

	other, otherCfg := packV2Home(t)
	rep := applyPack(t, other, deploy.PackOptions{Path: out})
	if !slices.Equal(rep.Packages, []string{"tesseract"}) || !slices.Equal(rep.AURPackages, []string{"mcomix"}) {
		t.Errorf("Packages = %v AUR = %v", rep.Packages, rep.AURPackages)
	}
	if got := readStr(t, filepath.Join(otherCfg, "kaiki", "pkg_aur.lst")); got != "mcomix\n" {
		t.Errorf("pkg_aur.lst on the other machine = %q", got)
	}
}
