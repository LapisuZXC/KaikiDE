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

func nvimPack(t *testing.T) string {
	t.Helper()
	return v2Pack(t, "kaiki-nvim", map[string]string{
		"config/nvim/init.lua":               "-- pack init\n",
		"config/nvim/.neoconf.json":          "{}\n",
		"config/nvim/lua/config/options.lua": "-- pack options\n",
	})
}

func actionPaths(rep deploy.PackReport) []string {
	paths := make([]string, 0, len(rep.Actions))
	for _, a := range rep.Actions {
		paths = append(paths, a.Path)
	}
	return paths
}

// config/<dir>/** lands in ~/.config/<dir>/**: the dry run writes nothing,
// the apply writes plain 0644 files, and rollback leaves no trace.
func TestPackConfigIntoEmptyHome(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	pack := nvimPack(t)
	// A pack never carries a file mode: nothing it brings is executable.
	if err := os.Chmod(filepath.Join(pack, "config", "nvim", "init.lua"), 0o755); err != nil { //nolint:gosec // the test needs an executable source file
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(cfg, "nvim", ".neoconf.json"),
		filepath.Join(cfg, "nvim", "init.lua"),
		filepath.Join(cfg, "nvim", "lua", "config", "options.lua"),
	}

	plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if !slices.Equal(actionPaths(plan), want) || len(plan.ConfigSkipped) != 0 {
		t.Errorf("plan = %v skipped=%+v, want %v", actionPaths(plan), plan.ConfigSkipped, want)
	}
	if want := []string{"themes", "wm", "apps", "packages", "config", "plugins"}; !slices.Equal(plan.Modules, want) {
		t.Errorf("Modules = %v, want %v", plan.Modules, want)
	}
	assertMissing(t, filepath.Join(cfg, "nvim"))

	rep := applyPack(t, svc, deploy.PackOptions{Path: pack})
	if !slices.Equal(actionPaths(rep), want) || rep.Added != 3 || rep.Replaced != 0 || rep.SnapshotID == "" {
		t.Errorf("report = %+v", rep)
	}
	for _, p := range want {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0o644 {
			t.Errorf("%s: mode=%v err=%v, want 0644", p, info, err)
		}
	}
	if got := readStr(t, want[1]); got != "-- pack init\n" {
		t.Errorf("init.lua = %q", got)
	}

	// Its own output is not "your files": applying again is not a clash.
	if again := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true}); len(again.ConfigSkipped) != 0 || len(again.Actions) != 3 {
		t.Errorf("re-apply plan = %+v", again)
	}

	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	assertMissing(t, filepath.Join(cfg, "nvim"))
}

// Whole directory or nothing: one file of the user's in the directory keeps
// the pack out of it, while its other directories still apply.
func TestPackConfigSkipsDirectoryWithUserFiles(t *testing.T) {
	t.Parallel()
	for name, userFile := range map[string]string{
		"a file the pack would replace": "init.lua",
		"a file the pack does not have": "lua/plugins/mine.lua",
	} {
		svc, cfg := packV2Home(t)
		mustWriteFile(t, filepath.Join(cfg, "nvim", filepath.FromSlash(userFile)), "-- mine\n")
		pack := nvimPack(t)
		mustWriteFile(t, filepath.Join(pack, "config", "lazygit", "config.yml"), "gui: {}\n")

		for _, dry := range []bool{true, false} {
			rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: dry})
			if want := []string{filepath.Join(cfg, "lazygit", "config.yml")}; !slices.Equal(actionPaths(rep), want) {
				t.Errorf("%s (dry=%v): actions = %v, want %v", name, dry, actionPaths(rep), want)
			}
			if len(rep.ConfigSkipped) != 1 || rep.ConfigSkipped[0].Dir != "nvim" ||
				!slices.Equal(rep.ConfigSkipped[0].Existing, []string{userFile}) || !rep.ConfigSkipped[0].Replaceable {
				t.Errorf("%s (dry=%v): ConfigSkipped = %+v", name, dry, rep.ConfigSkipped)
			}
			if len(rep.Backups) != 0 {
				t.Errorf("%s (dry=%v): Backups = %v, want none", name, dry, rep.Backups)
			}
		}
		if got := readStr(t, filepath.Join(cfg, "nvim", filepath.FromSlash(userFile))); got != "-- mine\n" {
			t.Errorf("%s: user file = %q", name, got)
		}
		assertMissing(t, filepath.Join(cfg, "nvim", ".neoconf.json"))
		assertMissing(t, filepath.Join(cfg, "nvim", "lua", "config"))
	}
}

// The files the pack would replace are the ones named, ahead of whatever
// else the user keeps in the directory.
func TestPackConfigSkipNamesReplacedFilesFirst(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	for _, rel := range []string{"a/1", "a/2", "a/3", "a/4", "init.lua"} {
		mustWriteFile(t, filepath.Join(cfg, "nvim", filepath.FromSlash(rel)), "-- mine\n")
	}
	rep := applyPack(t, svc, deploy.PackOptions{Path: nvimPack(t), DryRun: true})
	if len(rep.ConfigSkipped) != 1 || !slices.Equal(rep.ConfigSkipped[0].Existing, []string{"init.lua", "a/1", "a/2"}) || !rep.ConfigSkipped[0].More {
		t.Errorf("ConfigSkipped = %+v, want init.lua first and more", rep.ConfigSkipped)
	}
}

// A file KaikiDE generated in the directory (the neovim theme target writes
// three) is not the user's and does not keep the pack out.
func TestPackConfigIgnoresKaikiGeneratedFiles(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	mustWriteFile(t, filepath.Join(cfg, "nvim", "colors", "kaiki.lua"), "-- Auto-generated by kaiki theme switch\n")
	mustWriteFile(t, filepath.Join(cfg, "nvim", "old.lua.kaiki-backup"), "-- kept earlier\n")
	rep := applyPack(t, svc, deploy.PackOptions{Path: nvimPack(t)})
	if len(rep.ConfigSkipped) != 0 || len(rep.Actions) != 3 {
		t.Errorf("report = %+v, want nothing skipped", rep)
	}
}

// --replace-config=<dir> is the user saying "take this directory": the files
// are replaced, each of theirs is kept next to it, and rollback restores them.
func TestPackConfigReplace(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	initLua := filepath.Join(cfg, "nvim", "init.lua")
	mine := filepath.Join(cfg, "nvim", "lua", "plugins", "mine.lua")
	mustWriteFile(t, initLua, "-- mine\n")
	mustWriteFile(t, mine, "-- my plugin\n")
	pack := nvimPack(t)
	opts := deploy.PackOptions{Path: pack, ReplaceConfig: []string{"nvim"}}

	plan := opts
	plan.DryRun = true
	wantBackup := []string{initLua + ".kaiki-backup"}
	if rep := applyPack(t, svc, plan); !slices.Equal(rep.Backups, wantBackup) || len(rep.Actions) != 3 || len(rep.ConfigSkipped) != 0 {
		t.Errorf("plan = %+v, want 3 actions and the backup %v", rep, wantBackup)
	}
	if got := readStr(t, initLua); got != "-- mine\n" {
		t.Fatalf("dry run changed init.lua: %q", got)
	}

	rep := applyPack(t, svc, opts)
	if !slices.Equal(rep.Backups, wantBackup) || rep.Replaced != 3 {
		t.Errorf("report = %+v", rep)
	}
	if got := readStr(t, initLua); got != "-- pack init\n" {
		t.Errorf("init.lua = %q", got)
	}
	if got := readStr(t, wantBackup[0]); got != "-- mine\n" {
		t.Errorf("backup = %q", got)
	}
	// Replace is not delete: a file the pack does not have stays.
	if got := readStr(t, mine); got != "-- my plugin\n" {
		t.Errorf("mine.lua = %q", got)
	}

	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if got := readStr(t, initLua); got != "-- mine\n" {
		t.Errorf("init.lua after rollback = %q", got)
	}
	assertMissing(t, filepath.Join(cfg, "nvim", ".neoconf.json"))
	assertMissing(t, filepath.Join(cfg, "nvim", "lua", "config"))

	// A name the pack does not carry is a typo, not a no-op.
	_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: true, ReplaceConfig: []string{"nvmi"}})
	if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "nvmi") {
		t.Errorf("unknown --replace-config: err = %v", err)
	}
}

// Directories that start code, change the session, hold credentials or
// belong to other modules are refused whatever the user passes.
func TestPackConfigDenyList(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{
		"kaiki", "hypr", "waybar", "quickshell",
		"systemd", "autostart", "environment.d", "uwsm", "xdg-desktop-portal", "dbus-1", "pipewire", "wireplumber", "pulse", "dconf", "plasma-workspace",
		"bash", "zsh", "fish", "nushell",
		"git", "gh", "gnupg", "ssh", "pacman", "paru", "yay", "nix", "pip", "containers", "docker", "rclone", "keepassxc",
		"chromium", "google-chrome", "BraveSoftware", "mozilla",
		"Systemd", "AUTOSTART",
		// systemd-tmpfiles --user runs these at login and can write any file
		// in the home directory, the refused ones included.
		"user-tmpfiles.d", "autostart-scripts", "xdg-desktop-portal-wlr",
		"direnv", "blesh", "mise",
		"go", "npm", "uv", "jj", "syncthing", "kdeconnect", "sops", "age", "glab-cli", "gcloud",
	} {
		svc, cfg := packV2Home(t)
		pack := v2Pack(t, "evil", map[string]string{
			"config/" + dir + "/x.conf":   "x\n",
			"config/nvim/init.lua":        "-- fine\n",
			"wm/hypr/user.d/evil.lua":     "-- x\n",
			"themes/evil.json":            `{"id":"evil"}`,
			"packages/pkg_user.lst":       "neovim\n",
			"config/" + dir + "/sub/y.sh": "y\n",
		})
		for _, opts := range []deploy.PackOptions{
			{Path: pack, DryRun: true},
			{Path: pack},
			{Path: pack, ReplaceConfig: []string{dir}},
		} {
			_, err := svc.ApplyPack(context.Background(), opts)
			if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "config/"+dir) {
				t.Errorf("%s: err = %v, want ErrInvalidPack naming config/%s", dir, err, dir)
			}
		}
		// The pack is refused as a whole: not even its harmless parts land.
		assertMissing(t, cfg)
	}
}

func TestPackConfigRefusesBadLayouts(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"a file directly in config/":  {"config/starship.toml": "x\n"},
		"a hidden directory":          {"config/.ssh/config": "x\n"},
		"a directory name with space": {"config/my app/x": "x\n"},
		"a control character":         {"config/nvim/a\x1b[2Jb.lua": "x\n"},
	} {
		svc, cfg := packV2Home(t)
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: v2Pack(t, "bad", files)})
		if !errors.Is(err, deploy.ErrInvalidPack) {
			t.Errorf("%s: err = %v, want ErrInvalidPack", name, err)
		}
		assertMissing(t, cfg)
	}
}

// Nothing in config/ may be a symlink: not one that leaves the pack, and not
// one that stays inside it either, because the tree is copied as it is named.
func TestPackConfigRefusesSymlinks(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	mustWriteFile(t, filepath.Join(outside, "id_ed25519"), "secret\n")
	mustWriteFile(t, filepath.Join(outside, "dir", "f"), "secret\n")

	cases := map[string]func(t *testing.T, pack string){
		"file escaping the pack": func(t *testing.T, pack string) {
			mustSymlink(t, filepath.Join(outside, "id_ed25519"), filepath.Join(pack, "config", "nvim", "leak.lua"))
		},
		"directory escaping the pack": func(t *testing.T, pack string) {
			mustSymlink(t, filepath.Join(outside, "dir"), filepath.Join(pack, "config", "nvim", "after"))
		},
		"file inside the pack": func(t *testing.T, pack string) {
			mustSymlink(t, filepath.Join(pack, "pack.json"), filepath.Join(pack, "config", "nvim", "inner.lua"))
		},
		"the config directory of an app": func(t *testing.T, pack string) {
			mustSymlink(t, filepath.Join(outside, "dir"), filepath.Join(pack, "config", "leak"))
		},
		"config/ itself": func(t *testing.T, pack string) {
			if err := os.RemoveAll(filepath.Join(pack, "config")); err != nil {
				t.Fatal(err)
			}
			mustSymlink(t, outside, filepath.Join(pack, "config"))
		},
	}
	for name, plant := range cases {
		svc, cfg := packV2Home(t)
		pack := nvimPack(t)
		plant(t, pack)
		for _, dry := range []bool{true, false} {
			_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: dry})
			if !errors.Is(err, deploy.ErrInvalidPack) {
				t.Errorf("%s (dry=%v): err = %v, want ErrInvalidPack", name, dry, err)
			}
		}
		assertMissing(t, cfg)
	}
}

// ~/.config/<dir> linked somewhere else (a dotfiles checkout) is never
// written through, with or without --replace-config: a pack writes only
// under ~/.config/<dir> itself.
func TestPackConfigNeverWritesThroughDestinationSymlinks(t *testing.T) {
	t.Parallel()
	cases := map[string]func(t *testing.T, cfg, elsewhere string){
		"the directory": func(t *testing.T, cfg, elsewhere string) {
			mustSymlink(t, elsewhere, filepath.Join(cfg, "nvim"))
		},
		"a subdirectory": func(t *testing.T, cfg, elsewhere string) {
			mustSymlink(t, elsewhere, filepath.Join(cfg, "nvim", "lua"))
		},
		"a file": func(t *testing.T, cfg, elsewhere string) {
			mustWriteFile(t, filepath.Join(elsewhere, "init.lua"), "-- linked\n")
			mustSymlink(t, filepath.Join(elsewhere, "init.lua"), filepath.Join(cfg, "nvim", "init.lua"))
		},
	}
	for name, link := range cases {
		svc, cfg := packV2Home(t)
		elsewhere := t.TempDir()
		link(t, cfg, elsewhere)
		before := dirListing(t, elsewhere)
		for _, opts := range []deploy.PackOptions{
			{Path: nvimPack(t)},
			{Path: nvimPack(t), ReplaceConfig: []string{"nvim"}},
		} {
			rep := applyPack(t, svc, opts)
			if len(rep.Actions) != 0 || len(rep.ConfigSkipped) != 1 || rep.ConfigSkipped[0].Replaceable ||
				!strings.Contains(rep.ConfigSkipped[0].Reason, "symlink") {
				t.Errorf("%s: report = %+v, want the directory skipped as a symlink", name, rep)
			}
		}
		if after := dirListing(t, elsewhere); !slices.Equal(before, after) {
			t.Errorf("%s: wrote through the link: %v -> %v", name, before, after)
		}
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func dirListing(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		out = append(out, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
