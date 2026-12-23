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

// kaiki deploy pack writes without a plan or a question, so a version 2
// pack, which brings app config and a Hyprland file, is refused there and
// sent to kaiki pack apply; a version 1 pack still applies.
func TestRunCLIDeployPackRefusesVersion2(t *testing.T) {
	pack := filepath.Join(jpPackRepo(t), "packs", "jp")
	home := isolateThemeHome(t)

	for _, args := range [][]string{{"deploy", "pack", pack}, {"deploy", "pack", "--dry-run", pack}} {
		var stdout, stderr bytes.Buffer
		code := app.RunCLI(context.Background(), args, &stdout, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), "kaiki pack apply") {
			t.Errorf("%v = (%d, %q), want exit 2 pointing to kaiki pack apply", args, code, stderr.String())
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); !os.IsNotExist(err) {
		t.Errorf("deploy pack wrote a version 2 pack (err=%v)", err)
	}

	old := filepath.Join(t.TempDir(), "old")
	mustWriteAppFile(t, filepath.Join(old, "pack.json"), `{"version": 1, "name": "old"}`)
	mustWriteAppFile(t, filepath.Join(old, "wm", "hypr", "user.lua"), "-- v1\n")
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"deploy", "pack", old}, &stdout, &stderr); code != 0 {
		t.Fatalf("version 1 pack: code=%d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "hypr", "user.lua")); err != nil {
		t.Errorf("version 1 pack was not applied: %v", err)
	}
}
