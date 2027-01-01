package deploy_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// uninstallHome is a home with a write ledger and a runner that clones
// oh-my-bash; gitStatus is what `git status` prints in that clone.
func uninstallHome(t *testing.T, gitStatus string) (*deploy.Service, string) {
	t.Helper()
	home := t.TempDir()
	runner := &fakeRunner{onRun: func(args []string) (string, string, error) {
		if slices.Contains(args, "clone") {
			mustWriteFile(t, filepath.Join(args[len(args)-1], "oh-my-bash.sh"), "# omb\n")
		}
		if slices.Contains(args, "status") {
			return gitStatus, "", nil
		}
		return "", "", nil
	}}
	return deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateDir:  filepath.Join(home, ".local", "state", "kaiki"),
		Runner:    runner,
		LookPath:  func(string) (string, error) { return "/usr/bin/true", nil },
	}), home
}

func mustApply(t *testing.T, svc *deploy.Service, opts deploy.ApplyOptions) {
	t.Helper()
	opts.SkipSystemd = true
	if _, err := svc.Apply(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
}

func rollbackAll(t *testing.T, svc *deploy.Service, dry bool) deploy.RollbackReport {
	t.Helper()
	rep, err := svc.Rollback(t.Context(), deploy.RollbackOptions{All: true, DryRun: dry})
	if err != nil {
		t.Fatalf("Rollback(All, dry=%v): %v", dry, err)
	}
	return rep
}

func keptPaths(rep deploy.RollbackReport) []string {
	var out []string
	for _, a := range rep.Actions {
		if a.Status == "kept" {
			out = append(out, a.Path)
		}
	}
	slices.Sort(out)
	return out
}

// homeFiles lists every file under home except KaikiDE's state and data.
func homeFiles(t *testing.T, home string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(home, path)
		if err == nil && !strings.HasPrefix(rel, ".local") {
			out = append(out, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The uninstall steps end with deleting the snapshots, so this one command has
// to undo every run: the install with its opt-ins, an update, and a pack.
func TestRollbackAllUndoesInstallUpdateAndPacks(t *testing.T) {
	t.Parallel()
	svc, home := uninstallHome(t, "")
	cfg := filepath.Join(home, ".config")
	bashrc := filepath.Join(home, ".bashrc")
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, bashrc, "alias a=1\n")
	mustWriteFile(t, userLua, "-- mine\n")

	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}, Autostart: true})
	mustApply(t, svc, deploy.ApplyOptions{})
	for _, body := range []string{"one", "two"} {
		rep := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{
			"wm/hypr/user.lua":         "-- " + body + "\n",
			"wm/waybar/config.jsonc":   "// " + body + "\n",
			"config/nvim/init.lua":     "-- " + body + "\n",
			"themes/p.json":            `{"id":"` + body + `"}`,
			"packages/pkg_user.lst":    body + "\n",
			"plugins/demo/plugin.json": `{"api":1,"name":"Demo","bar":[{"id":"b","icon":"x","run":["true"]}]}`,
		})})
		if err := svc.RecordWritten(rep.SnapshotID); err != nil {
			t.Fatal(err)
		}
	}
	mustApply(t, svc, deploy.ApplyOptions{})

	before := homeFiles(t, home)
	dry := rollbackAll(t, svc, true)
	if got := homeFiles(t, home); !slices.Equal(got, before) {
		t.Errorf("dry run changed files: %v, want %v", got, before)
	}
	rep := rollbackAll(t, svc, false)
	if rep.Removed != dry.Removed || rep.Restored != dry.Restored || len(rep.Actions) != len(dry.Actions) {
		t.Errorf("plan (removed=%d restored=%d) and run (removed=%d restored=%d) differ", dry.Removed, dry.Restored, rep.Removed, rep.Restored)
	}
	if kept := keptPaths(rep); len(kept) != 0 {
		t.Errorf("kept %v, want nothing: the user changed no file", kept)
	}
	// The copies a pack keeps next to a file it replaces stay, as after any rollback.
	want := []string{".bashrc", ".config/hypr/user.lua", ".config/hypr/user.lua.kaiki-backup", ".config/waybar/config.jsonc.kaiki-backup"}
	if got := homeFiles(t, home); !slices.Equal(got, want) {
		t.Errorf("files left = %v, want %v", got, want)
	}
	if got := readStr(t, bashrc); got != "alias a=1\n" {
		t.Errorf(".bashrc = %q", got)
	}
	if got := readStr(t, userLua); got != "-- mine\n" {
		t.Errorf("user.lua = %q, want the user's original", got)
	}
	if !rep.OMBRemoved || rep.Snapshots != 5 {
		t.Errorf("OMBRemoved=%v Snapshots=%d, want true and 5", rep.OMBRemoved, rep.Snapshots)
	}
	assertMissing(t, filepath.Join(cfg, "nvim"))
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{All: true}); !errors.Is(err, deploy.ErrNoSnapshots) {
		t.Errorf("second Rollback(All) err = %v, want ErrNoSnapshots", err)
	}
}

func TestRollbackAllKeepsAndNamesFilesTheUserChanged(t *testing.T) {
	t.Parallel()
	svc, home := uninstallHome(t, "")
	cfg := filepath.Join(home, ".config")
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}, Autostart: true})
	rep := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{
		"wm/hypr/user.lua": "-- pack\n", "wm/anim.json": "{}\n", "wm/overlay.json": "{}\n",
	})})
	if err := svc.RecordWritten(rep.SnapshotID); err != nil {
		t.Fatal(err)
	}
	mustApply(t, svc, deploy.ApplyOptions{})

	edited := []string{
		filepath.Join(cfg, "hypr", "hypridle.conf"),
		filepath.Join(cfg, "hypr", "keybinds", "apps.lua"),
		filepath.Join(cfg, "hypr", "user.lua"),
		filepath.Join(cfg, "kaiki", "anim.json"),
		filepath.Join(cfg, "kitty", "kitty.conf"),
	}
	for _, path := range edited {
		mustWriteFile(t, path, "edited\n")
	}
	mustWriteFile(t, filepath.Join(home, ".bashrc"), "above\n"+readStr(t, filepath.Join(home, ".bashrc"))+"below\n")

	if got := keptPaths(rollbackAll(t, svc, true)); !slices.Equal(got, edited) {
		t.Errorf("plan keeps %v, want %v", got, edited)
	}
	if got := keptPaths(rollbackAll(t, svc, false)); !slices.Equal(got, edited) {
		t.Errorf("kept %v, want %v", got, edited)
	}
	for _, path := range edited {
		if got := readStr(t, path); got != "edited\n" {
			t.Errorf("%s = %q, want the user's edit", path, got)
		}
	}
	if got := readStr(t, filepath.Join(home, ".bashrc")); got != "above\nbelow\n" {
		t.Errorf(".bashrc = %q, want the user's lines without the block", got)
	}
	for _, gone := range []string{"hypr/hyprland.lua", "kaiki/overlay.json", "kaiki/generated"} {
		assertMissing(t, filepath.Join(cfg, gone))
	}
	assertMissing(t, filepath.Join(home, ".bash_profile"))
}

// An edit the user made between two runs is theirs even when a pack replaced it later.
func TestRollbackAllStopsAtTheUsersEdit(t *testing.T) {
	t.Parallel()
	svc, home := uninstallHome(t, "")
	style := filepath.Join(home, ".config", "waybar", "style.css")
	mustApply(t, svc, deploy.ApplyOptions{})
	mustWriteFile(t, style, "/* edited */\n")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/waybar/style.css": "/* pack */\n"})})

	rep := rollbackAll(t, svc, false)
	if got := readStr(t, style); got != "/* edited */\n" {
		t.Errorf("style.css = %q, want the user's edit back", got)
	}
	if got := keptPaths(rep); !slices.Equal(got, []string{style}) {
		t.Errorf("kept %v, want style.css named", got)
	}
}

// Snapshots of an older KaikiDE do not say what the run wrote.
func TestRollbackAllWithSnapshotsWithoutHashes(t *testing.T) {
	t.Parallel()
	svc, home := uninstallHome(t, "")
	cfg := filepath.Join(home, ".config")
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}, Autostart: true})
	manifests, err := filepath.Glob(filepath.Join(home, ".local/share/kaiki/deploy/backups/*/manifest.json"))
	if err != nil || len(manifests) != 1 {
		t.Fatalf("manifests = %v (%v)", manifests, err)
	}
	old := regexp.MustCompile(`,\s*"written_sha256": "[0-9a-f]+"`).ReplaceAllString(readStr(t, manifests[0]), "")
	if strings.Contains(old, "written_sha256") {
		t.Fatalf("hashes still there:\n%s", old)
	}
	mustWriteFile(t, manifests[0], old)
	kitty := filepath.Join(cfg, "kitty", "kitty.conf")
	mustWriteFile(t, kitty, "edited\n")

	rep := rollbackAll(t, svc, false)
	if got := keptPaths(rep); !slices.Equal(got, []string{kitty}) {
		t.Errorf("kept %v, want kitty.conf", got)
	}
	if got := homeFiles(t, home); !slices.Equal(got, []string{".config/kitty/kitty.conf"}) {
		t.Errorf("files left = %v", got)
	}
}

func TestRollbackAllKeepsOhMyBashWithFilesOfTheUser(t *testing.T) {
	t.Parallel()
	for status, removed := range map[string]bool{
		"!! cache/x\n!! log/\n":          true,
		"!! custom/themes/mine/\n":       false,
		" M themes/font/font.theme.sh\n": false,
	} {
		svc, home := uninstallHome(t, status)
		omb := filepath.Join(home, ".oh-my-bash")
		mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}})
		rep := rollbackAll(t, svc, false)
		if rep.OMBRemoved != removed {
			t.Errorf("git status %q: OMBRemoved = %v, want %v", status, rep.OMBRemoved, removed)
		}
		if kept := slices.Contains(keptPaths(rep), omb); kept == removed {
			t.Errorf("git status %q: kept = %v, want %v", status, kept, !removed)
		}
		if _, err := os.Stat(omb); os.IsNotExist(err) != removed {
			t.Errorf("git status %q: stat = %v, removed want %v", status, err, removed)
		}
	}
}

func TestRollbackAllLeavesOhMyBashOfTheUser(t *testing.T) {
	t.Parallel()
	svc, home := uninstallHome(t, "")
	entry := filepath.Join(home, ".oh-my-bash", "oh-my-bash.sh")
	mustWriteFile(t, entry, "# mine\n")
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}})
	rollbackAll(t, svc, false)
	if got := readStr(t, entry); got != "# mine\n" {
		t.Errorf("oh-my-bash.sh = %q", got)
	}
}

// Everything is planned first: a damaged block stops the run with nothing undone.
func TestRollbackAllRefusesDamagedFence(t *testing.T) {
	t.Parallel()
	svc, home := uninstallHome(t, "")
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}})
	mustWriteFile(t, filepath.Join(home, ".bashrc"), "# >>> kaiki shell >>>\nalias a=1\n")
	before := homeFiles(t, home)
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{All: true}); !errors.Is(err, deploy.ErrDamagedFence) {
		t.Errorf("err = %v, want ErrDamagedFence", err)
	}
	if got := homeFiles(t, home); !slices.Equal(got, before) {
		t.Errorf("files after the refusal = %v, want %v", got, before)
	}
}

// A template of the user's may have no marker line; what it renders is still
// KaikiDE's output, for both kinds of rollback.
func TestRollbackRemovesHypridleFromATemplateWithoutMarker(t *testing.T) {
	t.Parallel()
	for _, all := range []bool{false, true} {
		svc, home := uninstallHome(t, "")
		cfg := filepath.Join(home, ".config")
		mustWriteFile(t, filepath.Join(cfg, "kaiki", "templates", "hypridle.conf.tmpl"), "general {}\n")
		mustApply(t, svc, deploy.ApplyOptions{})
		if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{All: all}); err != nil {
			t.Fatal(err)
		}
		assertMissing(t, filepath.Join(cfg, "hypr", "hypridle.conf"))
	}
}
