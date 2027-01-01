package deploy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

type fakeRunner struct {
	calls [][]string
	onRun func(args []string) (string, string, error)
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	full := append([]string{name}, args...)
	f.calls = append(f.calls, full)
	if f.onRun != nil {
		return f.onRun(full)
	}
	return "", "", nil
}

func TestParseProfiles(t *testing.T) {
	t.Parallel()

	p, err := deploy.ParseProfiles(nil)
	if err != nil || len(p) != 1 || p[0] != "base" {
		t.Fatalf("empty ParseProfiles = (%v, %v), want [base]", p, err)
	}
	p, err = deploy.ParseProfiles([]string{"extras"})
	if err != nil || len(p) != 2 || p[0] != "base" || p[1] != "extras" {
		t.Fatalf("extras ParseProfiles = (%v, %v), want [base extras]", p, err)
	}
	p, err = deploy.ParseProfiles([]string{"base,extras", "base"})
	if err != nil || len(p) != 2 || p[0] != "base" || p[1] != "extras" {
		t.Fatalf("dedup ParseProfiles = (%v, %v), want [base extras]", p, err)
	}

	for _, bad := range []string{"reading", "jp", "drawing", "gaming"} {
		if _, err := deploy.ParseProfiles([]string{bad}); !errors.Is(err, deploy.ErrUnknownProfile) {
			t.Errorf("ParseProfiles(%q) err = %v, want ErrUnknownProfile", bad, err)
		}
	}
}

func TestApplyAndRollbackCleanHome(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfgDir := filepath.Join(home, ".config")
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}

	themeCalled, animCalled := false, false
	runner := &fakeRunner{
		onRun: func(args []string) (string, string, error) {
			if len(args) == 5 && args[0] == "git" && args[1] == "clone" {
				target := args[4]
				if err := os.MkdirAll(target, 0o700); err != nil {
					return "", "", err
				}
				if err := os.WriteFile(filepath.Join(target, "oh-my-bash.sh"), []byte("# fake omb\n"), 0o600); err != nil {
					return "", "", err
				}
			}
			if len(args) >= 2 && args[0] == "fc-match" {
				return args[3], "", nil
			}
			return "", "", nil
		},
	}

	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   dataDir,
		Version:   "0.1.0-test",
		Runner:    runner,
		LookPath: func(bin string) (string, error) {
			if bin == "git" || bin == "fc-match" {
				return "/usr/bin/" + bin, nil
			}
			return "", os.ErrNotExist
		},
		ApplyTheme: func(_ context.Context, dryRun bool) error {
			if !dryRun {
				themeCalled = true
			}
			return nil
		},
		ApplyAnim: func(_ context.Context, dryRun bool) error {
			if !dryRun {
				animCalled = true
			}
			return nil
		},
	})

	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}, Autostart: true, SkipSystemd: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if !rep.OMBCloned || rep.SnapshotID == "" || !themeCalled || !animCalled {
		t.Fatalf("unexpected apply state: rep=%+v theme=%v anim=%v", rep, themeCalled, animCalled)
	}

	bashrc := readStr(t, filepath.Join(home, ".bashrc"))
	if !strings.Contains(bashrc, "# >>> kaiki shell >>>") || !strings.Contains(bashrc, "oh-my-bash.sh") {
		t.Errorf("bashrc missing fenced shell block:\n%s", bashrc)
	}
	bashProfile := readStr(t, filepath.Join(home, ".bash_profile"))
	if !strings.Contains(bashProfile, "# >>> kaiki uwsm >>>") || !strings.Contains(bashProfile, "uwsm start hyprland-uwsm.desktop") {
		t.Errorf("bash_profile missing fenced uwsm block:\n%s", bashProfile)
	}
	hyprLua := readStr(t, filepath.Join(cfgDir, "kaiki", "generated", "hypr-kaiki.lua"))
	for _, needle := range []string{`hl.on("hyprland.start"`, "allow_session_lock_restore = true", "UWSM_FINALIZE_VARNAMES", "hypridle", "pidof kaikid", `pgrep -fx \"qs -c kaiki\"`} {
		if !strings.Contains(hyprLua, needle) {
			t.Errorf("hypr-kaiki.lua missing %q:\n%s", needle, hyprLua)
		}
	}

	st, err := svc.Status(context.Background())
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if !st.Configured || !st.OMBInstalled || !st.BashrcFenced || st.SnapshotCount != 1 {
		t.Errorf("unexpected status: %+v", st)
	}

	rb, err := svc.Rollback(context.Background(), deploy.RollbackOptions{})
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if !rb.OMBRemoved || rb.Removed != 19 || rb.Restored != 0 {
		t.Errorf("unexpected rollback report: %+v", rb)
	}
	for _, removedDefault := range []string{
		filepath.Join(cfgDir, "hypr", "hyprland.lua"),
		filepath.Join(cfgDir, "waybar", "config.jsonc"),
		filepath.Join(cfgDir, "waybar", "style.css"),
		filepath.Join(cfgDir, "kitty", "kitty.conf"),
		filepath.Join(cfgDir, "tmux", "tmux.conf"),
	} {
		if _, err := os.Stat(removedDefault); !os.IsNotExist(err) {
			t.Errorf("newly created default %s still exists after rollback", removedDefault)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".bash_profile")); !os.IsNotExist(err) {
		t.Errorf("newly created .bash_profile still exists after rollback")
	}
	if _, err := os.Stat(filepath.Join(home, ".oh-my-bash")); !os.IsNotExist(err) {
		t.Errorf("cloned .oh-my-bash still exists after rollback")
	}
	if _, err := os.Stat(filepath.Join(home, ".bashrc")); !os.IsNotExist(err) {
		t.Errorf("newly created .bashrc still exists after rollback")
	}
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); !errors.Is(err, deploy.ErrNoSnapshots) {
		t.Errorf("second rollback err = %v, want ErrNoSnapshots", err)
	}
}

func TestApplyAndRollbackExistingOMB(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfgDir := filepath.Join(home, ".config")
	ombDir := filepath.Join(home, ".oh-my-bash")
	if err := os.MkdirAll(ombDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ombDir, "oh-my-bash.sh"), []byte("# user omb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(ombDir, "custom-marker")
	if err := os.WriteFile(markerPath, []byte("keep-me\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	origBashrc := "export OSH=\"$HOME/.oh-my-bash\"\nOSH_THEME=\"font\"\nalias custom_ok='echo preserved'\nsource \"$OSH/oh-my-bash.sh\"\neval \"$(starship init bash)\"\n"
	bashrcPath := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(bashrcPath, []byte(origBashrc), 0o600); err != nil {
		t.Fatal(err)
	}
	origProfile := "[[ -f ~/.bashrc ]] && . ~/.bashrc\nexport PATH=\"$HOME/.local/bin:$PATH\"\n"
	profilePath := filepath.Join(home, ".bash_profile")
	if err := os.WriteFile(profilePath, []byte(origProfile), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}, Autostart: true, SkipSystemd: true})
	if err != nil {
		t.Fatalf("Apply 1 failed: %v", err)
	}
	if rep.OMBCloned {
		t.Errorf("OMBCloned = true, want false for pre-existing OMB")
	}
	// Re-apply should update the existing fenced block rather than duplicating it.
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}, Autostart: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply 2 failed: %v", err)
	}

	gotBashrc := readStr(t, bashrcPath)
	if strings.Count(gotBashrc, "# >>> kaiki shell >>>") != 1 {
		t.Errorf("fenced block duplicated:\n%s", gotBashrc)
	}
	if !strings.Contains(gotBashrc, `OSH_THEME="font"`) || !strings.Contains(gotBashrc, "custom_ok") {
		t.Errorf("user bashrc lines lost:\n%s", gotBashrc)
	}
	gotProfile := readStr(t, profilePath)
	if strings.Count(gotProfile, "# >>> kaiki uwsm >>>") != 1 || !strings.Contains(gotProfile, `export PATH="$HOME/.local/bin:$PATH"`) {
		t.Errorf("bash_profile merge broken:\n%s", gotProfile)
	}

	// Rollback twice to unwind both snapshots back to origBashrc and origProfile.
	for i := range 2 {
		if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
			t.Fatalf("Rollback %d failed: %v", i+1, err)
		}
	}
	if got := readStr(t, bashrcPath); got != origBashrc {
		t.Errorf("restored .bashrc = %q, want %q", got, origBashrc)
	}
	if got := readStr(t, profilePath); got != origProfile {
		t.Errorf("restored .bash_profile = %q, want %q", got, origProfile)
	}
	if got := readStr(t, markerPath); got != "keep-me\n" {
		t.Errorf("pre-existing .oh-my-bash marker damaged: %q", got)
	}
}

func TestApplyDryRunTouchesNothing(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	dataDir := filepath.Join(home, ".local", "share", "kaiki")

	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   dataDir,
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{DryRun: true, Shells: []deploy.Shell{deploy.Bash}, Autostart: true, SkipSystemd: true})
	if err != nil {
		t.Fatalf("dry-run Apply failed: %v", err)
	}
	if !rep.DryRun || rep.SnapshotID != "" {
		t.Errorf("unexpected dry-run report: %+v", rep)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Errorf("dry-run created files in home: entries=%v err=%v", entries, err)
	}
}

// The extras profile carried one thing, a flag for the removed watermark that
// nothing read. The name is still accepted for a release, does nothing, and
// says so in the report.
func TestApplyExtrasProfileIsDeprecatedNoOp(t *testing.T) {
	t.Parallel()

	for _, dryRun := range []bool{false, true} {
		home := t.TempDir()
		cfgDir := filepath.Join(home, ".config")
		svc := deploy.New(deploy.Deps{
			HomeDir:   home,
			ConfigDir: cfgDir,
			DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
			LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
		})

		rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{
			Profiles:    []string{"extras"},
			DryRun:      dryRun,
			SkipOMB:     true,
			SkipSystemd: true,
		})
		if err != nil {
			t.Fatalf("dryRun=%v: Apply extras failed: %v", dryRun, err)
		}
		if len(rep.Profiles) != 2 || rep.Profiles[0] != "base" || rep.Profiles[1] != "extras" {
			t.Errorf("dryRun=%v: profiles = %v, want [base extras]", dryRun, rep.Profiles)
		}
		var notes []deploy.ActionResult
		for _, a := range rep.Actions {
			if a.Name == "extras-profile" {
				notes = append(notes, a)
			}
			if strings.Contains(a.Path, "extras.json") {
				t.Errorf("dryRun=%v: action still names extras.json: %+v", dryRun, a)
			}
		}
		if len(notes) != 1 || notes[0].Status != "skipped" || !strings.Contains(notes[0].Detail, "deprecated") {
			t.Errorf("dryRun=%v: extras-profile actions = %+v, want one skipped deprecation note", dryRun, notes)
		}
		if _, err := os.Stat(filepath.Join(cfgDir, "kaiki", "extras.json")); !os.IsNotExist(err) {
			t.Errorf("dryRun=%v: extras.json was written (stat err = %v)", dryRun, err)
		}
	}
}

func TestApplyHypridleGenerationPreservesUserFileAndRollsBack(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	// Fresh apply creates marker-tagged hypridle.conf and rollback removes it cleanly.
	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true, SkipSystemd: true})
	if err != nil {
		t.Fatalf("fresh Apply failed: %v", err)
	}
	hypridlePath := filepath.Join(cfgDir, "hypr", "hypridle.conf")
	got := readStr(t, hypridlePath)
	if !strings.Contains(got, "inhibit_sleep = 2") || !strings.Contains(got, "loginctl lock-session") {
		t.Errorf("generated hypridle.conf invalid:\n%s", got)
	}
	// The header must not promise what deploy does not keep: while its first
	// line stays, the next apply rewrites the file.
	if strings.Contains(got, "Safe to edit") || !strings.HasPrefix(got, "# Auto-generated by kaiki deploy.") || !strings.Contains(got, "delete the line above") {
		t.Errorf("hypridle.conf header does not state the marker rule:\n%s", got)
	}
	var hypridleStatus string
	for _, act := range rep.Actions {
		if act.Name == "hypridle" {
			hypridleStatus = act.Status
		}
	}
	if hypridleStatus != "applied" {
		t.Errorf("fresh hypridle action status = %q, want applied", hypridleStatus)
	}
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("fresh Rollback failed: %v", err)
	}
	if _, err := os.Stat(hypridlePath); !os.IsNotExist(err) {
		t.Errorf("freshly created hypridle.conf still exists after rollback")
	}

	// Pre-existing user-authored hypridle.conf without marker must be skipped and kept intact across apply & rollback.
	if err := os.MkdirAll(filepath.Dir(hypridlePath), 0o750); err != nil {
		t.Fatal(err)
	}
	userCustom := "# custom user idle rules\ngeneral {\n    lock_cmd = swaylock\n}\n"
	if err := os.WriteFile(hypridlePath, []byte(userCustom), 0o600); err != nil {
		t.Fatal(err)
	}
	rep2, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true, SkipSystemd: true})
	if err != nil {
		t.Fatalf("Apply with custom hypridle failed: %v", err)
	}
	for _, act := range rep2.Actions {
		if act.Name == "hypridle" && act.Status != "skipped" {
			t.Errorf("custom hypridle action = %+v, want skipped", act)
		}
	}
	if gotAfter := readStr(t, hypridlePath); gotAfter != userCustom {
		t.Errorf("custom hypridle.conf modified by Apply:\n%s", gotAfter)
	}
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback with custom hypridle failed: %v", err)
	}
	if gotRB := readStr(t, hypridlePath); gotRB != userCustom {
		t.Errorf("custom hypridle.conf modified by Rollback:\n%s", gotRB)
	}
}

func TestApplyDefaultBundlePreservesExistingFiles(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	hyprPath := filepath.Join(cfgDir, "hypr", "hyprland.lua")
	kittyPath := filepath.Join(cfgDir, "kitty", "kitty.conf")
	mustWriteFile(t, hyprPath, "-- user custom hyprland.lua\n")
	mustWriteFile(t, kittyPath, "# user custom kitty.conf\n")

	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true, SkipSystemd: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	actionByName := make(map[string]deploy.ActionResult, len(rep.Actions))
	for _, a := range rep.Actions {
		actionByName[a.Name] = a
	}
	if actionByName["default-hyprland"].Status != "skipped" || actionByName["default-kitty"].Status != "skipped" {
		t.Errorf("existing default targets were not skipped: hypr=%+v kitty=%+v", actionByName["default-hyprland"], actionByName["default-kitty"])
	}
	if actionByName["default-waybar-config"].Status != "applied" || actionByName["default-tmux"].Status != "applied" {
		t.Errorf("missing default targets were not applied: waybar=%+v tmux=%+v", actionByName["default-waybar-config"], actionByName["default-tmux"])
	}
	if got := readStr(t, hyprPath); got != "-- user custom hyprland.lua\n" {
		t.Errorf("custom hyprland.lua overwritten: %q", got)
	}
	if got := readStr(t, kittyPath); got != "# user custom kitty.conf\n" {
		t.Errorf("custom kitty.conf overwritten: %q", got)
	}
	if got := readStr(t, filepath.Join(cfgDir, "waybar", "style.css")); !strings.Contains(got, `@import "theme.css";`) {
		t.Errorf("starter waybar style.css invalid:\n%s", got)
	}
	// The battery cup toggles caffeine mode, and one button serves themes and the hub.
	if got := readStr(t, filepath.Join(cfgDir, "waybar", "config.jsonc")); !strings.Contains(got, `"on-click": "kaiki caffeine toggle"`) ||
		!strings.Contains(got, `"on-click-right": "kaiki ui settings"`) || strings.Contains(got, `"idle_inhibitor"`) {
		t.Errorf("starter waybar config.jsonc: want the caffeine cup and the merged theme button:\n%s", got)
	}

	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := readStr(t, hyprPath); got != "-- user custom hyprland.lua\n" {
		t.Errorf("custom hyprland.lua altered by rollback: %q", got)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "tmux", "tmux.conf")); !os.IsNotExist(err) {
		t.Errorf("newly created default tmux.conf survived rollback")
	}
}

func TestApplyPackReplaceAdditiveIdempotentAndRollback(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfgDir := filepath.Join(home, ".config")
	dataDir := filepath.Join(home, ".local", "share", "kaiki")

	// Pre-seed user state to verify replace restores old file and additive preserves alongside files.
	origWaybar := `{"old": true}` + "\n"
	mustWriteFile(t, filepath.Join(cfgDir, "waybar", "config.jsonc"), origWaybar)
	mustWriteFile(t, filepath.Join(cfgDir, "kaiki", "themes", "core.json"), `{"id":"core"}`+"\n")
	origPkg := "neovim\nripgrep\n"
	mustWriteFile(t, filepath.Join(cfgDir, "kaiki", "pkg_user.lst"), origPkg)

	packDir := filepath.Join(tmp, "my-rice-pack")
	mustWriteFile(t, filepath.Join(packDir, "hypr", "user.lua"), "hl.env(\"EDITOR\", \"nvim\")\n")
	mustWriteFile(t, filepath.Join(packDir, "local.json"), `{"vault":"obsidian"}`+"\n")
	mustWriteFile(t, filepath.Join(packDir, "templates", "kitty.conf.tmpl"), "# custom {{ .ID }}\n")
	mustWriteFile(t, filepath.Join(packDir, "waybar", "config.jsonc"), `{"height": 30}`+"\n")
	mustWriteFile(t, filepath.Join(packDir, "anim.json"), `{"engine":"hyprimate"}`+"\n")
	mustWriteFile(t, filepath.Join(packDir, "overlay.json"), `{"clock":{"enabled":true}}`+"\n")
	mustWriteFile(t, filepath.Join(packDir, "hypridle.conf"), "general {\n}\n")
	mustWriteFile(t, filepath.Join(packDir, "themes", "orchid.json"), `{"id":"orchid"}`+"\n")
	mustWriteFile(t, filepath.Join(packDir, "wallpapers", "yomi", "night.jpg"), "fakejpg")
	mustWriteFile(t, filepath.Join(packDir, "emblems", "rune.svg"), "<svg/>")
	mustWriteFile(t, filepath.Join(packDir, "pkg_user.lst"), "ripgrep\nfd\n")

	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   dataDir,
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	dryRep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: packDir, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run ApplyPack failed: %v", err)
	}
	if !dryRep.DryRun || dryRep.Replaced != 6 || dryRep.Added != 4 || dryRep.SnapshotID != "" {
		t.Fatalf("unexpected dry-run PackReport: %+v", dryRep)
	}
	if got := readStr(t, filepath.Join(cfgDir, "waybar", "config.jsonc")); got != origWaybar {
		t.Errorf("dry-run modified waybar/config.jsonc")
	}

	rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: packDir})
	if err != nil {
		t.Fatalf("ApplyPack failed: %v", err)
	}
	if rep.DryRun || rep.SnapshotID == "" || rep.Replaced != 6 || rep.Added != 4 {
		t.Fatalf("unexpected PackReport: %+v", rep)
	}
	if got := readStr(t, filepath.Join(cfgDir, "waybar", "config.jsonc")); got != `{"height": 30}`+"\n" {
		t.Errorf("waybar/config.jsonc not replaced: %q", got)
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "themes", "core.json")); got != `{"id":"core"}`+"\n" {
		t.Errorf("existing theme overwritten: %q", got)
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "themes", "orchid.json")); got != `{"id":"orchid"}`+"\n" {
		t.Errorf("pack theme not added: %q", got)
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "anim.json")); got != `{"engine":"hyprimate"}`+"\n" {
		t.Errorf("anim.json not replaced: %q", got)
	}
	// local.json is machine-local: no pack writes it, with a manifest or without.
	if _, err := os.Stat(filepath.Join(cfgDir, "kaiki", "local.json")); !os.IsNotExist(err) {
		t.Errorf("a pack's local.json was applied (err=%v)", err)
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "overlay.json")); got != `{"clock":{"enabled":true}}`+"\n" {
		t.Errorf("overlay.json not applied to the config dir: %q", got)
	}
	if got := readStr(t, filepath.Join(dataDir, "wallpapers", "yomi", "night.jpg")); got != "fakejpg" {
		t.Errorf("wallpaper not added: %q", got)
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "pkg_user.lst")); got != "neovim\nripgrep\nfd\n" {
		t.Errorf("pkg_user.lst merged = %q, want neovim/ripgrep/fd", got)
	}

	// Second ApplyPack must be idempotent for pkg_user.lst.
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: packDir}); err != nil {
		t.Fatalf("second ApplyPack failed: %v", err)
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "pkg_user.lst")); got != "neovim\nripgrep\nfd\n" {
		t.Errorf("second ApplyPack duplicated lines: %q", got)
	}

	// Rollback latest + previous pack snapshot returns files to initial state.
	for range 2 {
		if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
			t.Fatalf("Rollback after pack failed: %v", err)
		}
	}
	if got := readStr(t, filepath.Join(cfgDir, "waybar", "config.jsonc")); got != origWaybar {
		t.Errorf("waybar/config.jsonc after rollback = %q, want %q", got, origWaybar)
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "pkg_user.lst")); got != origPkg {
		t.Errorf("pkg_user.lst after rollback = %q, want %q", got, origPkg)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "kaiki", "themes", "orchid.json")); !os.IsNotExist(err) {
		t.Errorf("added pack theme still exists after rollback")
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "kaiki", "anim.json")); !os.IsNotExist(err) {
		t.Errorf("added pack anim.json still exists after rollback")
	}
	if got := readStr(t, filepath.Join(cfgDir, "kaiki", "themes", "core.json")); got != `{"id":"core"}`+"\n" {
		t.Errorf("pre-existing unrelated theme damaged after rollback: %q", got)
	}

	// Escaping symlink in pack must fail with ErrInvalidPack.
	outside := filepath.Join(tmp, "secret.txt")
	mustWriteFile(t, outside, "nope\n")
	escapePack := filepath.Join(tmp, "escape-pack")
	if err := os.MkdirAll(filepath.Join(escapePack, "hypr"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(escapePack, "hypr", "user.lua")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: escapePack}); !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("escaping symlink err = %v, want ErrInvalidPack", err)
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	// Whether gosec flags this depends on what else it analyzes, so nolint would
	// at times be reported as unused.
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { // #nosec G703 -- test helper, paths under t.TempDir()
		t.Fatalf("write %s: %v", path, err)
	}
}

func readStr(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}
