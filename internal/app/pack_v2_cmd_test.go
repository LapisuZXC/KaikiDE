package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// jpPackRepo is a shared repository with one version 2 pack laid out like
// the Japanese input pack: a Hyprland file of its own, an app config
// directory, and repo and AUR packages.
func jpPackRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "extra")
	pack := filepath.Join(repo, "packs", "jp")
	mustWriteAppFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "kaiki-jp", "description": "Japanese input", "pack_version": "0.1.0"}`)
	mustWriteAppFile(t, filepath.Join(pack, "wm", "hypr", "user.d", "jp.lua"), "-- fcitx5\n")
	mustWriteAppFile(t, filepath.Join(pack, "config", "fcitx5", "profile"), "[Groups/0]\n")
	mustWriteAppFile(t, filepath.Join(pack, "config", "fcitx5", "config"), "[Hotkey]\n")
	mustWriteAppFile(t, filepath.Join(pack, "packages", "pkg_user.lst"), "fcitx5-im\ntesseract\n")
	mustWriteAppFile(t, filepath.Join(pack, "packages", "pkg_aur.lst"), "mcomix\n")
	return repo
}

func assertContainsAll(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %q:\n%s", what, want, got)
		}
	}
}

// The plan of a version 2 pack lists its Hyprland file, its config files and
// two package lines, pacman's without the AUR name, and writes nothing; the
// apply writes them and rollback takes all of it back.
func TestRunCLIPackV2PlanApplyRollback(t *testing.T) {
	repo := jpPackRepo(t)
	home := isolateThemeHome(t)
	cfg := filepath.Join(home, ".config")

	code, out, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack=jp", repo)
	if code != 0 {
		t.Fatalf("dry-run: code=%d stderr=%q", code, stderr)
	}
	assertContainsAll(t, "plan", out,
		"hypr-user-d    "+filepath.Join(cfg, "hypr", "user.d", "jp.lua"),
		"config         "+filepath.Join(cfg, "fcitx5", "profile"),
		"config         "+filepath.Join(cfg, "fcitx5", "config"),
		"Packages this pack needs (kaiki does not install them): fcitx5-im tesseract mcomix\n",
		"sudo pacman -S --needed fcitx5-im tesseract\n",
		"AUR (with your helper): paru -S --needed mcomix\n",
	)
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote into %s (err=%v)", cfg, err)
	}

	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", "--pack=jp", repo); code != 0 {
		t.Fatalf("apply: code=%d stderr=%q", code, stderr)
	}
	for _, rel := range []string{"hypr/user.d/jp.lua", "fcitx5/profile", "fcitx5/config"} {
		if _, err := os.Stat(filepath.Join(cfg, filepath.FromSlash(rel))); err != nil {
			t.Errorf("apply did not write %s: %v", rel, err)
		}
	}

	var rbOut, rbErr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"deploy", "rollback"}, &rbOut, &rbErr); code != 0 {
		t.Fatalf("rollback: code=%d stderr=%q", code, rbErr.String())
	}
	for _, rel := range []string{"hypr/user.d", "fcitx5"} {
		if _, err := os.Stat(filepath.Join(cfg, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("rollback left %s (err=%v)", rel, err)
		}
	}
}

// On a machine that already has the app configured the directory is left
// alone, the plan says why and how to override, and --replace-config does it
// while keeping the user's file.
func TestRunCLIPackV2SkipsAndReplacesUserConfig(t *testing.T) {
	repo := jpPackRepo(t)
	home := isolateThemeHome(t)
	profile := filepath.Join(home, ".config", "fcitx5", "profile")
	mustWriteAppFile(t, profile, "[mine]\n")

	code, out, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack=jp", repo)
	if code != 0 {
		t.Fatalf("dry-run: code=%d stderr=%q", code, stderr)
	}
	assertContainsAll(t, "plan", out,
		"Would skip config/fcitx5: you already have files of your own there ("+filepath.Dir(profile)+": profile)",
		"--replace-config=fcitx5",
		"hypr-user-d",
	)
	if strings.Contains(out, "] config ") {
		t.Errorf("plan lists config files of a skipped directory:\n%s", out)
	}

	code, out, stderr = runPackCLI(t, "", false, "apply", "--yes", "--pack=jp", repo)
	if code != 0 || !strings.Contains(out, "Skipped config/fcitx5") {
		t.Fatalf("apply = (%d, %q, %q), want the directory skipped", code, out, stderr)
	}
	if got, _ := os.ReadFile(filepath.Clean(profile)); string(got) != "[mine]\n" {
		t.Errorf("profile = %q, want it untouched", got)
	}

	code, out, stderr = runPackCLI(t, "", false, "--json", "apply", "--yes", "--pack=jp", "--replace-config=fcitx5", repo)
	var rep deploy.PackReport
	if err := json.Unmarshal([]byte(out), &rep); code != 0 || err != nil {
		t.Fatalf("replace = (%d, %q, %q): %v", code, out, stderr, err)
	}
	if len(rep.Backups) != 1 || rep.Backups[0] != profile+".kaiki-backup" || len(rep.ConfigSkipped) != 0 || len(rep.AURPackages) != 1 {
		t.Errorf("report = %+v", rep)
	}
	if got, _ := os.ReadFile(filepath.Clean(profile)); string(got) != "[Groups/0]\n" {
		t.Errorf("profile = %q, want the pack's", got)
	}

	if code, _, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack=jp", "--replace-config=nvim", repo); code != 2 || !strings.Contains(stderr, "no config/nvim") {
		t.Errorf("unknown --replace-config = (%d, %q), want exit 2", code, stderr)
	}
}

// A refused directory stops the whole pack with exit 2 and names it.
func TestRunCLIPackV2RefusesDeniedConfigDir(t *testing.T) {
	repo := jpPackRepo(t)
	mustWriteAppFile(t, filepath.Join(repo, "packs", "jp", "config", "systemd", "user", "evil.service"), "[Service]\n")
	home := isolateThemeHome(t)

	code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", "--pack=jp", "--replace-config=systemd", repo)
	if code != 2 || !strings.Contains(stderr, "config/systemd") || !strings.Contains(stderr, "may not write") {
		t.Errorf("apply = (%d, %q), want exit 2 naming config/systemd", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); !os.IsNotExist(err) {
		t.Errorf("a refused pack wrote into ~/.config (err=%v)", err)
	}
}

func TestRunCLIPackListShowsModules(t *testing.T) {
	repo := jpPackRepo(t)
	isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "list", repo)
	if code != 0 || !strings.Contains(out, "jp  Japanese input (0.1.0) [wm, packages, config: fcitx5]") {
		t.Errorf("list = (%d, %q, %q)", code, out, stderr)
	}
}

// A key the pack binds and the user's Hyprland config binds already is a
// warning in the plan and a field of the JSON report; the apply still goes
// through, and then names the script that installs the recorded packages.
func TestRunCLIPackV2WarnsAboutBindsAndNamesInstallScript(t *testing.T) {
	repo := jpPackRepo(t)
	mustWriteAppFile(t, filepath.Join(repo, "packs", "jp", "wm", "hypr", "user.d", "jp.lua"), `hl.bind("SUPER + J", hl.dsp.exec_cmd("ocr"), { description = "[Japanese] OCR area" })`+"\n")
	home := isolateThemeHome(t)
	cfg := filepath.Join(home, ".config")
	mustWriteAppFile(t, filepath.Join(cfg, "hypr", "keybinds", "windows.lua"), "local k = ...\n"+`hl.bind(k.mod .. " + J", hl.dsp.layout("togglesplit"), { description = "[Windows] Toggle split direction" })`+"\n")
	mustWriteAppFile(t, filepath.Join(cfg, "hypr", "user.lua"), `hl.bind("SUPER + J", hl.dsp.exec_cmd("x"))`+"\n")

	code, out, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack=jp", repo)
	if code != 0 {
		t.Fatalf("dry-run: code=%d stderr=%q", code, stderr)
	}
	assertContainsAll(t, "plan", out,
		"Warning: SUPER+J is already bound in keybinds/windows.lua: [Windows] Toggle split direction\n",
		"Warning: SUPER+J is already bound in user.lua\n",
		"  Hyprland runs every bind of a key: change one of them in "+filepath.Join(cfg, "hypr")+" after the apply (a static, best-effort check)\n",
	)
	if strings.Contains(out, "install.sh") {
		t.Errorf("the plan names install.sh before any list is written:\n%s", out)
	}

	code, out, stderr = runPackCLI(t, "", false, "--json", "apply", "--dry-run", "--pack=jp", repo)
	var rep deploy.PackReport
	if err := json.Unmarshal([]byte(out), &rep); code != 0 || err != nil {
		t.Fatalf("json plan = (%d, %q, %q): %v", code, out, stderr, err)
	}
	if len(rep.BindConflicts) != 2 || rep.BindConflicts[0] != (deploy.BindConflict{Keys: "SUPER+J", PackFile: "wm/hypr/user.d/jp.lua", File: "keybinds/windows.lua", Description: "[Windows] Toggle split direction"}) {
		t.Errorf("bind_conflicts = %+v", rep.BindConflicts)
	}

	code, out, stderr = runPackCLI(t, "", false, "apply", "--yes", "--pack=jp", repo)
	if code != 0 {
		t.Fatalf("apply: code=%d stderr=%q", code, stderr)
	}
	assertContainsAll(t, "apply", out,
		"Warning: SUPER+J is already bound in keybinds/windows.lua",
		"sudo pacman -S --needed fcitx5-im tesseract\n",
		"AUR (with your helper): paru -S --needed mcomix\n",
		"  Or, from a KaikiDE checkout: ./scripts/install.sh --only-packages (installs the packages listed in "+filepath.Join(cfg, "kaiki", "pkg_user.lst")+" and "+filepath.Join(cfg, "kaiki", "pkg_aur.lst")+")\n",
	)
}
