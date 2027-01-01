package deploy_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func shellHome(t *testing.T, change func(*deploy.Deps)) (*deploy.Service, string) {
	t.Helper()
	home := t.TempDir()
	deps := deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateDir:  filepath.Join(home, ".local", "state", "kaiki"),
		Runner:    &fakeRunner{},
		LookPath:  func(name string) (string, error) { return "/usr/bin/" + name, nil },
	}
	if change != nil {
		change(&deps)
	}
	return deploy.New(deps), home
}

func readOrEmpty(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // a path of the test
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(raw)
}

func applied(t *testing.T, svc *deploy.Service, opts deploy.ApplyOptions, name string) deploy.ActionResult {
	t.Helper()
	opts.SkipSystemd = true
	rep, err := svc.Apply(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(rep.Actions, func(a deploy.ActionResult) bool { return a.Name == name })
	if i < 0 {
		t.Fatalf("no action %q in %+v", name, rep.Actions)
	}
	return rep.Actions[i]
}

func zshAndFish() []deploy.Shell { return []deploy.Shell{deploy.Zsh, deploy.Fish} }

func TestParseShells(t *testing.T) {
	got, err := deploy.ParseShells("zsh, Fish,zsh")
	if err != nil || !slices.Equal(got, zshAndFish()) {
		t.Errorf("ParseShells = %v, %v", got, err)
	}
	for _, bad := range []string{"", "tcsh", "zsh,,fish"} {
		if _, err := deploy.ParseShells(bad); !errors.Is(err, deploy.ErrUnknownShell) {
			t.Errorf("ParseShells(%q) = %v, want ErrUnknownShell", bad, err)
		}
	}
	for path, want := range map[string]deploy.Shell{"/usr/bin/zsh": deploy.Zsh, "/bin/fish": deploy.Fish, "/bin/bash": deploy.Bash, "/bin/dash": deploy.Bash, "": deploy.Bash} {
		if got := deploy.LoginShell(path); got != want {
			t.Errorf("LoginShell(%q) = %q, want %q", path, got, want)
		}
	}
}

// Only the files of the shells that were named are written.
func TestApplyWritesTheNamedShellsOnly(t *testing.T) {
	svc, home := shellHome(t, nil)
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Zsh}})
	if !strings.Contains(readOrEmpty(t, filepath.Join(home, ".zshrc")), "starship init zsh") {
		t.Error("no block in ~/.zshrc")
	}
	for _, other := range []string{".bashrc", ".oh-my-bash", ".config/fish"} {
		if _, err := os.Lstat(filepath.Join(home, other)); err == nil {
			t.Errorf("%s was written for zsh", other)
		}
	}
}

func TestShellSetupIsRepeatableAndUndone(t *testing.T) {
	for name, zshrc := range map[string]string{"no zshrc": "", "own zshrc": "alias ll='ls -l'\nbindkey -v"} {
		t.Run(name, func(t *testing.T) {
			svc, home := shellHome(t, nil)
			path, fish := filepath.Join(home, ".zshrc"), filepath.Join(home, ".config", "fish", "conf.d", "kaiki.fish")
			if zshrc != "" {
				mustWriteFile(t, path, zshrc)
			}
			mustApply(t, svc, deploy.ApplyOptions{Shells: zshAndFish()})
			first := readOrEmpty(t, path)
			if zshrc != "" && !strings.HasPrefix(first, zshrc+"\n") {
				t.Errorf("the user's lines changed:\n%s", first)
			}
			if got := strings.Contains(first, "SAVEHIST="); got != (zshrc == "") {
				t.Errorf("history settings written = %v; they belong in a new file only", got)
			}
			mustApply(t, svc, deploy.ApplyOptions{Shells: zshAndFish()})
			if again := readOrEmpty(t, path); again != first {
				t.Errorf("a second apply changed ~/.zshrc:\n%s", again)
			}
			status, err := svc.Status(t.Context())
			if err != nil || !status.ZshrcFenced || !status.FishConfigured || status.BashrcFenced {
				t.Errorf("status = %+v, %v", status, err)
			}
			rollbackAll(t, svc, false)
			if got := readOrEmpty(t, path); got != zshrc {
				t.Errorf("~/.zshrc after rollback = %q, want %q", got, zshrc)
			}
			if _, err := os.Lstat(path); zshrc == "" && err == nil {
				t.Error("a ~/.zshrc KaikiDE created is still there")
			}
			if _, err := os.Lstat(fish); err == nil {
				t.Error("kaiki.fish is still there")
			}
		})
	}
}

// Lines added after the install are the user's and outlive a rollback.
func TestRollbackKeepsLaterZshLines(t *testing.T) {
	svc, home := shellHome(t, nil)
	path := filepath.Join(home, ".zshrc")
	mustWriteFile(t, path, "one\n")
	mustApply(t, svc, deploy.ApplyOptions{Shells: zshAndFish()})
	mustWriteFile(t, path, readOrEmpty(t, path)+"two\n")
	rollbackAll(t, svc, false)
	if got := readOrEmpty(t, path); got != "one\ntwo\n" {
		t.Errorf("~/.zshrc = %q", got)
	}
}

// zsh reads $ZDOTDIR/.zshrc. A rollback run without that variable still finds it.
func TestZDotDir(t *testing.T) {
	zdot := t.TempDir()
	var deps deploy.Deps
	svc, home := shellHome(t, func(d *deploy.Deps) { d.ZDotDir = zdot; deps = *d })
	mustWriteFile(t, filepath.Join(zdot, ".zshrc"), "mine\n")
	mustApply(t, svc, deploy.ApplyOptions{Shells: zshAndFish()})
	if !strings.Contains(readOrEmpty(t, filepath.Join(zdot, ".zshrc")), "kaiki shell") {
		t.Error("no block in $ZDOTDIR/.zshrc")
	}
	if _, err := os.Lstat(filepath.Join(home, ".zshrc")); err == nil {
		t.Error("~/.zshrc was written, which zsh does not read")
	}
	deps.ZDotDir = ""
	rollbackAll(t, deploy.New(deps), false)
	if got := readOrEmpty(t, filepath.Join(zdot, ".zshrc")); got != "mine\n" {
		t.Errorf("$ZDOTDIR/.zshrc after rollback = %q", got)
	}
}

func TestZshenvThatMovesTheFilesStopsTheZshStep(t *testing.T) {
	svc, home := shellHome(t, nil)
	mustWriteFile(t, filepath.Join(home, ".zshenv"), "# ZDOTDIR=old\nexport ZDOTDIR=~/.config/zsh\n")
	act := applied(t, svc, deploy.ApplyOptions{Shells: zshAndFish()}, "zshrc")
	if act.Status != "skipped" || !strings.Contains(act.Detail, "ZDOTDIR") {
		t.Errorf("zshrc action = %+v", act)
	}
	if _, err := os.Lstat(filepath.Join(home, ".zshrc")); err == nil {
		t.Error("~/.zshrc was written")
	}
}

func TestFishFileTheUserTookOverStays(t *testing.T) {
	svc, home := shellHome(t, nil)
	path := filepath.Join(home, ".config", "fish", "conf.d", "kaiki.fish")
	mustWriteFile(t, path, "# mine\n")
	if act := applied(t, svc, deploy.ApplyOptions{Shells: zshAndFish()}, "fish"); act.Status != "skipped" {
		t.Errorf("fish action = %+v", act)
	}
	rollbackAll(t, svc, false)
	if got := readOrEmpty(t, path); got != "# mine\n" {
		t.Errorf("kaiki.fish = %q", got)
	}
}

func TestDamagedZshBlockStopsTheRun(t *testing.T) {
	svc, home := shellHome(t, nil)
	mustWriteFile(t, filepath.Join(home, ".zshrc"), "a\n# >>> kaiki shell >>>\n")
	_, err := svc.Apply(t.Context(), deploy.ApplyOptions{Shells: zshAndFish(), SkipSystemd: true})
	if !errors.Is(err, deploy.ErrDamagedFence) || !strings.Contains(err.Error(), ".zshrc:2") {
		t.Errorf("Apply = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".config", "fish")); err == nil {
		t.Error("fish was set up before the run stopped")
	}
}

// KaikiDE installs no shell and does not run chsh: it names the command.
func TestShellHints(t *testing.T) {
	opts := deploy.ApplyOptions{Shells: zshAndFish(), DryRun: true}
	svc, _ := shellHome(t, func(d *deploy.Deps) { d.LoginShell = "/usr/bin/zsh" })
	if got := applied(t, svc, opts, "zshrc").Detail; got != "" {
		t.Errorf("hint for the login shell = %q", got)
	}
	if got := applied(t, svc, opts, "fish").Detail; !strings.Contains(got, "chsh -s /usr/bin/fish") {
		t.Errorf("hint for another shell = %q", got)
	}
	svc, _ = shellHome(t, func(d *deploy.Deps) {
		d.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	})
	if got := applied(t, svc, opts, "fish").Detail; !strings.Contains(got, "pacman -S fish") {
		t.Errorf("hint for a missing shell = %q", got)
	}
}

// fish and zsh do not read ~/.bash_profile.
func TestAutostartIsNotWrittenForAnotherLoginShell(t *testing.T) {
	svc, home := shellHome(t, func(d *deploy.Deps) { d.LoginShell = "/usr/bin/fish" })
	act := applied(t, svc, deploy.ApplyOptions{Autostart: true}, "bash-profile")
	if act.Status != "skipped" || !strings.Contains(act.Detail, "fish") {
		t.Errorf("bash-profile action = %+v", act)
	}
	if _, err := os.Lstat(filepath.Join(home, ".bash_profile")); err == nil {
		t.Error("~/.bash_profile was written")
	}
}

// The files must at least parse; the clean Arch container runs them for real.
func TestShellFilesParse(t *testing.T) {
	svc, home := shellHome(t, nil)
	mustApply(t, svc, deploy.ApplyOptions{Shells: zshAndFish()})
	for shell, file := range map[string]string{"zsh": ".zshrc", "fish": ".config/fish/conf.d/kaiki.fish"} {
		t.Run(shell, func(t *testing.T) {
			bin, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(shell + " not installed")
			}
			if out, err := exec.CommandContext(t.Context(), bin, "-n", filepath.Join(home, file)).CombinedOutput(); err != nil { //nolint:gosec // fixed test command
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
}
