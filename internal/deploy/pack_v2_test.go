package deploy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// packV2Home is a temp HOME with a persistent write ledger, so "KaikiDE wrote
// this" survives from one ApplyPack call to the next as it does on a machine.
func packV2Home(t *testing.T) (*deploy.Service, string) {
	t.Helper()
	home := t.TempDir()
	cfg := filepath.Join(home, ".config")
	return deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfg,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateDir:  filepath.Join(home, ".local", "state", "kaiki"),
	}), cfg
}

func v2Pack(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	mustWriteFile(t, filepath.Join(root, "pack.json"), `{"version": 2, "name": "`+name+`"}`)
	for rel, body := range files {
		mustWriteFile(t, filepath.Join(root, filepath.FromSlash(rel)), body)
	}
	return root
}

func applyPack(t *testing.T, svc *deploy.Service, opts deploy.PackOptions) deploy.PackReport {
	t.Helper()
	opts.ExcludeLocal = true
	rep, err := svc.ApplyPack(context.Background(), opts)
	if err != nil {
		t.Fatalf("ApplyPack(%+v): %v", opts, err)
	}
	return rep
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s exists (err=%v), want it absent", path, err)
	}
}

// Two packs each bring a Hyprland file of their own, so the second no longer
// replaces what the first put in user.lua, and the user's user.lua stays.
func TestPackV2HyprFilesOfTwoPacksCoexist(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, userLua, "-- mine\n")
	jp := v2Pack(t, "kaiki-jp", map[string]string{"wm/hypr/user.d/jp.lua": "-- jp\n"})
	nvim := v2Pack(t, "kaiki-nvim", map[string]string{"wm/hypr/user.d/nvim.lua": "-- nvim\n"})

	plan := applyPack(t, svc, deploy.PackOptions{Path: jp, DryRun: true})
	if len(plan.Actions) != 1 || plan.Actions[0].Path != filepath.Join(cfg, "hypr", "user.d", "jp.lua") || plan.Actions[0].Status != "dry-run" {
		t.Errorf("plan actions = %+v", plan.Actions)
	}
	assertMissing(t, filepath.Join(cfg, "hypr", "user.d"))

	applyPack(t, svc, deploy.PackOptions{Path: jp})
	rep := applyPack(t, svc, deploy.PackOptions{Path: nvim})
	if got := readStr(t, filepath.Join(cfg, "hypr", "user.d", "jp.lua")); got != "-- jp\n" {
		t.Errorf("jp.lua = %q after the second pack", got)
	}
	if got := readStr(t, filepath.Join(cfg, "hypr", "user.d", "nvim.lua")); got != "-- nvim\n" {
		t.Errorf("nvim.lua = %q", got)
	}
	if got := readStr(t, userLua); got != "-- mine\n" {
		t.Errorf("user.lua = %q, want it untouched", got)
	}
	if len(rep.Backups) != 0 || rep.SnapshotID == "" {
		t.Errorf("report = %+v, want a snapshot and no backups", rep)
	}

	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	assertMissing(t, filepath.Join(cfg, "hypr", "user.d", "nvim.lua"))
	if got := readStr(t, filepath.Join(cfg, "hypr", "user.d", "jp.lua")); got != "-- jp\n" {
		t.Errorf("rollback of the second pack touched the first: %q", got)
	}
}

// The default hyprland.lua loads only plain lowercase names, so a file it
// would never run makes the pack invalid instead of installing dead weight.
func TestPackV2RefusesBadHyprFileNames(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{
		"wm/hypr/user.d/Bad.lua",
		"wm/hypr/user.d/a b.lua",
		"wm/hypr/user.d/run.sh",
		"wm/hypr/user.d/-x.lua",
		"wm/hypr/user.d/sub/x.lua",
	} {
		svc, cfg := packV2Home(t)
		pack := v2Pack(t, "p", map[string]string{rel: "-- x\n"})
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, ExcludeLocal: true})
		if !errors.Is(err, deploy.ErrInvalidPack) {
			t.Errorf("%s: err = %v, want ErrInvalidPack", rel, err)
		}
		assertMissing(t, filepath.Join(cfg, "hypr"))
	}
}

func TestPackV2RefusesSymlinkedHyprFile(t *testing.T) {
	t.Parallel()
	svc, _ := packV2Home(t)
	outside := filepath.Join(t.TempDir(), "secret.lua")
	mustWriteFile(t, outside, "-- secret\n")
	pack := v2Pack(t, "p", nil)
	if err := os.MkdirAll(filepath.Join(pack, "wm", "hypr", "user.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(pack, "wm", "hypr", "user.d", "x.lua")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack}); !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("err = %v, want ErrInvalidPack", err)
	}
}

// A user's own hyprland.lua does not load user.d/, and the plan says so
// before the user agrees to a file that would never run.
func TestPackV2NotesHyprlandThatDoesNotLoadUserD(t *testing.T) {
	t.Parallel()
	pack := v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": "-- p\n"})

	svc, cfg := packV2Home(t)
	mustWriteFile(t, filepath.Join(cfg, "hypr", "hyprland.lua"), "-- my own config\n")
	rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], "does not load") || !strings.Contains(rep.Notes[0], "user.d") {
		t.Errorf("Notes = %q, want one about user.d not being loaded", rep.Notes)
	}

	svc, cfg = packV2Home(t)
	mustWriteFile(t, filepath.Join(cfg, "hypr", "hyprland.lua"), `local userD = xdgConfig .. "/hypr/user.d"`+"\n")
	if rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true}); len(rep.Notes) != 0 {
		t.Errorf("Notes = %q, want none when hyprland.lua loads user.d", rep.Notes)
	}
	svc, _ = packV2Home(t)
	if rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true}); len(rep.Notes) != 0 {
		t.Errorf("Notes = %q, want none without a hyprland.lua", rep.Notes)
	}
}

// The default config loads user.d after user.lua and survives a broken file.
func TestDefaultHyprlandLoadsUserD(t *testing.T) {
	t.Parallel()
	svc, cfgDir := newDefaultsService(t)
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	lua := readStr(t, filepath.Join(cfgDir, "hypr", "hyprland.lua"))
	userLua := strings.Index(lua, `"/hypr/user.lua"`)
	userD := strings.Index(lua, `"/hypr/user.d"`)
	if userLua < 0 || userD < userLua {
		t.Fatalf("user.lua at %d, user.d at %d: want user.d loaded after user.lua", userLua, userD)
	}
	if !strings.Contains(lua[userD:], "pcall(dofile, userD") || !strings.Contains(lua[userD:], "hl.notification.create") {
		t.Errorf("user.d files are not loaded under pcall with a notification:\n%s", lua[userD:])
	}
}

// A version 1 pack means what it meant before: the parts only version 2
// carries are not read, and the plan names them so the author bumps "version".
func TestPackV1IgnoresVersion2Parts(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pack.json"), `{"version": 1, "name": "old"}`)
	mustWriteFile(t, filepath.Join(root, "wm", "hypr", "user.lua"), "-- v1\n")
	mustWriteFile(t, filepath.Join(root, "wm", "hypr", "user.d", "old.lua"), "-- v2 only\n")
	mustWriteFile(t, filepath.Join(root, "config", "nvim", "init.lua"), "-- v2 only\n")
	mustWriteFile(t, filepath.Join(root, "packages", "pkg_user.lst"), "neovim\n")
	mustWriteFile(t, filepath.Join(root, "packages", "pkg_aur.lst"), "mcomix\n")

	rep := applyPack(t, svc, deploy.PackOptions{Path: root})
	if got := readStr(t, filepath.Join(cfg, "hypr", "user.lua")); got != "-- v1\n" {
		t.Errorf("user.lua = %q, want the v1 pack's", got)
	}
	assertMissing(t, filepath.Join(cfg, "hypr", "user.d"))
	assertMissing(t, filepath.Join(cfg, "nvim"))
	if !slices.Equal(rep.Packages, []string{"neovim"}) || len(rep.AURPackages) != 0 {
		t.Errorf("Packages = %v AUR = %v", rep.Packages, rep.AURPackages)
	}
	if want := []string{"themes", "wm", "apps", "packages"}; !slices.Equal(rep.Modules, want) {
		t.Errorf("Modules = %v, want %v", rep.Modules, want)
	}
	notes := strings.Join(rep.Notes, "\n")
	for _, want := range []string{"config/", "wm/hypr/user.d/", "packages/pkg_aur.lst", `"version": 2`} {
		if !strings.Contains(notes, want) {
			t.Errorf("Notes lack %q:\n%s", want, notes)
		}
	}
}

func TestPackManifestVersions(t *testing.T) {
	t.Parallel()
	for version, wantErr := range map[string]bool{"1": false, "2": false, "0": true, "3": true} {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "pack.json"), `{"version": `+version+`, "name": "p"}`)
		svc, _ := packV2Home(t)
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, DryRun: true})
		if wantErr != errors.Is(err, deploy.ErrInvalidPack) {
			t.Errorf("version %s: err = %v, want invalid=%v", version, err, wantErr)
		}
		if wantErr && !strings.Contains(err.Error(), "version "+version) {
			t.Errorf("version %s: err = %v, want it to name the version", version, err)
		}
	}
	// The config module exists only in version 2; a version 1 manifest that
	// names it is a mistake, not something to skip quietly.
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pack.json"), `{"version": 1, "modules": {"config": {"enabled": true}}}`)
	svc, _ := packV2Home(t)
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, DryRun: true}); !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("v1 with config module: err = %v, want ErrInvalidPack", err)
	}
}

// AUR packages are listed apart from repo packages, so the pacman line the
// plan prints holds only names pacman can find.
func TestPackV2SplitsAURPackages(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	pack := v2Pack(t, "kaiki-jp", map[string]string{
		"packages/pkg_user.lst": "fcitx5-im\ntesseract # ocr\n",
		"packages/pkg_aur.lst":  "# readers\nmcomix\nmcomix\n",
	})
	rep := applyPack(t, svc, deploy.PackOptions{Path: pack})
	if want := []string{"fcitx5-im", "tesseract"}; !slices.Equal(rep.Packages, want) {
		t.Errorf("Packages = %v, want %v", rep.Packages, want)
	}
	if want := []string{"mcomix"}; !slices.Equal(rep.AURPackages, want) {
		t.Errorf("AURPackages = %v, want %v", rep.AURPackages, want)
	}
	if got := readStr(t, filepath.Join(cfg, "kaiki", "pkg_user.lst")); got != "fcitx5-im\ntesseract # ocr\n" {
		t.Errorf("pkg_user.lst = %q", got)
	}

	// An AUR list alone still shows in the plan.
	onlyAUR := v2Pack(t, "aur", map[string]string{"packages/pkg_aur.lst": "mcomix\n"})
	if rep := applyPack(t, svc, deploy.PackOptions{Path: onlyAUR, DryRun: true}); !slices.Equal(rep.AURPackages, []string{"mcomix"}) {
		t.Errorf("AUR-only pack: AURPackages = %v", rep.AURPackages)
	}
	if rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true, Modules: []string{"wm"}}); len(rep.AURPackages) != 0 {
		t.Errorf("AURPackages = %v without the packages module", rep.AURPackages)
	}

	for name, files := range map[string]map[string]string{
		"not a package name": {"packages/pkg_aur.lst": "mcomix; rm -rf ~\n"},
		"in both lists":      {"packages/pkg_user.lst": "foliate\n", "packages/pkg_aur.lst": "foliate\n"},
	} {
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: v2Pack(t, "bad", files), DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "pkg_aur.lst") {
			t.Errorf("%s: err = %v, want ErrInvalidPack naming pkg_aur.lst", name, err)
		}
	}
}

func TestListPacksShowsWhatAPackCarries(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "packs", "nvim", "pack.json"), `{"version": 2, "name": "kaiki-nvim", "modules": {"wm": {"enabled": false}}}`)
	mustWriteFile(t, filepath.Join(root, "packs", "nvim", "config", "nvim", "init.lua"), "-- x\n")
	mustWriteFile(t, filepath.Join(root, "packs", "nvim", "config", "lazygit", "config.yml"), "x: 1\n")
	mustWriteFile(t, filepath.Join(root, "packs", "nvim", "packages", "pkg_user.lst"), "neovim\n")
	mustWriteFile(t, filepath.Join(root, "packs", "nvim", "wm", "hypr", "user.d", "nvim.lua"), "-- x\n")
	mustWriteFile(t, filepath.Join(root, "packs", "old", "pack.json"), `{"version": 1, "name": "old"}`)
	mustWriteFile(t, filepath.Join(root, "packs", "old", "themes", "a.json"), `{"id":"a"}`)
	mustWriteFile(t, filepath.Join(root, "packs", "old", "config", "nvim", "init.lua"), "-- ignored in v1\n")
	mustWriteFile(t, filepath.Join(root, "packs", "evil", "pack.json"), `{"version": 2, "name": "evil"}`)
	mustWriteFile(t, filepath.Join(root, "packs", "evil", "config", "systemd", "user", "x.service"), "[Service]\n")

	listing, err := deploy.ListPacks(root)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	got := map[string]deploy.PackInfo{}
	for _, p := range listing.Packs {
		got[p.Name] = p
	}
	if p := got["nvim"]; !slices.Equal(p.Modules, []string{"packages", "config"}) || !slices.Equal(p.ConfigDirs, []string{"lazygit", "nvim"}) || p.Error != "" {
		t.Errorf("nvim = %+v", p)
	}
	if p := got["old"]; !slices.Equal(p.Modules, []string{"themes"}) || len(p.ConfigDirs) != 0 {
		t.Errorf("old = %+v", p)
	}
	if p := got["evil"]; !strings.Contains(p.Error, "systemd") {
		t.Errorf("evil = %+v, want an error naming systemd", p)
	}
}
