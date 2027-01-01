package deploy_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// A plain rollback undoes KaikiDE's block, not the lines the user wrote since.
func TestPlainRollbackKeepsLaterLinesOfRcFiles(t *testing.T) {
	t.Parallel()
	for file, shell := range map[string]deploy.Shell{".bashrc": deploy.Bash, ".zshrc": deploy.Zsh} {
		for name, before := range map[string]string{"new file": "", "own file": "mine\n"} {
			t.Run(file+" "+name, func(t *testing.T) {
				t.Parallel()
				svc, home := shellHome(t, nil)
				path := filepath.Join(home, file)
				if before != "" {
					mustWriteFile(t, path, before)
				}
				mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{shell}, SkipOMB: true})
				mustWriteFile(t, path, readOrEmpty(t, path)+"later\n")
				rollback(t, svc, "")
				got := readOrEmpty(t, path)
				if !strings.HasPrefix(got, before) || !strings.HasSuffix(got, "later\n") || strings.Contains(got, "kaiki shell") {
					t.Errorf("%s = %q", file, got)
				}
			})
		}
	}
}

// Undoing a later run brings its predecessor's block back, next to the new lines.
func TestPlainRollbackPutsTheEarlierBlockBack(t *testing.T) {
	t.Parallel()
	svc, home := shellHome(t, nil)
	path := filepath.Join(home, ".zshrc")
	old := "# >>> kaiki shell >>>\nold\n# <<< kaiki shell <<<\n"
	mustWriteFile(t, path, "mine\n"+old)
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Zsh}})
	mustWriteFile(t, path, readOrEmpty(t, path)+"later\n")
	rollback(t, svc, "")
	if got := readOrEmpty(t, path); got != "mine\n"+old+"later\n" {
		t.Errorf("~/.zshrc = %q", got)
	}
}

func TestPlainRollbackLeavesADamagedRcFileAlone(t *testing.T) {
	t.Parallel()
	svc, home := shellHome(t, nil)
	path := filepath.Join(home, ".zshrc")
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Zsh}})
	damaged := strings.Replace(readOrEmpty(t, path), "# <<< kaiki shell <<<", "", 1) + "later\n"
	mustWriteFile(t, path, damaged)
	rollback(t, svc, "")
	if got := readOrEmpty(t, path); got != damaged {
		t.Errorf("~/.zshrc = %q", got)
	}
}

// A pack may own the .zshrc KaikiDE put its block in: both are undone.
func TestRollbackAllUndoesAPackUnderTheZshBlock(t *testing.T) {
	t.Parallel()
	const packRC = "pack rc" // no newline at the end: the block adds one
	for name, tc := range map[string]struct{ before, later, want string }{
		"own file":             {"MY RC\n", "", "MY RC\n"},
		"no file":              {"", "", ""},
		"own file, later line": {"MY RC\n", "later\n", packRC + "\nlater\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var zdot string
			svc, _ := shellHome(t, func(d *deploy.Deps) {
				zdot = filepath.Join(d.ConfigDir, "zdot")
				d.ZDotDir = zdot
			})
			path := filepath.Join(zdot, ".zshrc")
			if tc.before != "" {
				mustWriteFile(t, path, tc.before)
			}
			pack := v2Pack(t, "p", map[string]string{"config/zdot/.zshrc": packRC})
			applyPack(t, svc, deploy.PackOptions{Path: pack, ReplaceConfig: []string{"zdot"}})
			mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Zsh}})
			if tc.later != "" {
				mustWriteFile(t, path, readOrEmpty(t, path)+tc.later)
			}
			rep := rollbackAll(t, svc, false)
			if got := readOrEmpty(t, path); got != tc.want {
				t.Errorf(".zshrc = %q, want %q", got, tc.want)
			}
			if _, err := os.Lstat(path); tc.want == "" && err == nil {
				t.Error("an empty .zshrc was left")
			}
			if kept := len(keptPaths(rep)) > 0; kept != (tc.later != "") {
				t.Errorf("kept = %v", keptPaths(rep))
			}
		})
	}
}

// ~/.zshrc is often a link into $ZDOTDIR: one file with two names, undone once.
func TestRollbackAllWithALinkedZshrc(t *testing.T) {
	t.Parallel()
	for name, before := range map[string]string{"own file": "mine\n", "no file": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var zdot string
			change := func(d *deploy.Deps) { zdot = filepath.Join(d.ConfigDir, "zsh"); d.ZDotDir = zdot }
			svc, home := shellHome(t, change)
			target, link := filepath.Join(zdot, ".zshrc"), filepath.Join(home, ".zshrc")
			if err := os.MkdirAll(zdot, 0o750); err != nil {
				t.Fatal(err)
			}
			if before != "" {
				mustWriteFile(t, target, before)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			mustApply(t, svc, deploy.ApplyOptions{Shells: zshAndFish()})
			rollbackAll(t, svc, false)
			if got := readOrEmpty(t, target); got != before {
				t.Errorf(".zshrc = %q, want %q", got, before)
			}
			if _, err := os.Lstat(link); err != nil {
				t.Errorf("the user's link is gone: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(home, ".config", "fish", "conf.d", "kaiki.fish")); err == nil {
				t.Error("the run stopped halfway: kaiki.fish is still there")
			}
		})
	}
}

// Some link ~/.bash_profile to ~/.bashrc: one file with both of KaikiDE's blocks.
func TestRollbackOfOneFileWithBothBlocks(t *testing.T) {
	t.Parallel()
	for _, names := range [][2]string{{".bashrc", ".bash_profile"}, {".bash_profile", ".bashrc"}} {
		for _, shells := range [][]deploy.Shell{nil, {deploy.Bash}} {
			for _, before := range []string{"mine\n", ""} {
				for _, later := range []string{"", "later\n"} {
					for _, all := range []bool{true, false} {
						t.Run(names[0]+" "+before+later, func(t *testing.T) {
							t.Parallel()
							svc, home := shellHome(t, nil)
							target, link := filepath.Join(home, names[0]), filepath.Join(home, names[1])
							if before != "" {
								mustWriteFile(t, target, before)
							}
							if err := os.Symlink(names[0], link); err != nil {
								t.Fatal(err)
							}
							mustApply(t, svc, deploy.ApplyOptions{Shells: shells, Autostart: true, SkipOMB: true})
							if later != "" {
								mustWriteFile(t, target, readOrEmpty(t, target)+later)
							}
							if all {
								if plan := rollbackAll(t, svc, true); plan.Restored+plan.Removed == 0 {
									t.Error("the plan does not name the file")
								}
								rollbackAll(t, svc, false)
							} else {
								rollback(t, svc, "")
							}
							got := readOrEmpty(t, target)
							if strings.Contains(got, ">>> kaiki") || !strings.HasPrefix(got, before) || !strings.HasSuffix(got, later) {
								t.Errorf("shells %v, all %v: %q", shells, all, got)
							}
							if later == "" && got != before {
								t.Errorf("shells %v, all %v: %q, want %q", shells, all, got, before)
							}
							if _, err := os.Lstat(link); err != nil {
								t.Errorf("the user's link is gone: %v", err)
							}
						})
					}
				}
			}
		}
	}
}

// The file KaikiDE created may have moved into a dotfiles repository since.
func TestPlainRollbackRemovesTheFileBehindALink(t *testing.T) {
	t.Parallel()
	for file, shell := range map[string]deploy.Shell{".bashrc": deploy.Bash, ".zshrc": deploy.Zsh} {
		for _, movedLater := range []bool{true, false} {
			t.Run(file, func(t *testing.T) {
				t.Parallel()
				svc, home := shellHome(t, nil)
				link, target := filepath.Join(home, file), filepath.Join(home, "dot", "rc")
				if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
					t.Fatal(err)
				}
				if !movedLater {
					if err := os.Symlink(target, link); err != nil {
						t.Fatal(err)
					}
				}
				mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{shell}, SkipOMB: true})
				if movedLater {
					if err := errors.Join(os.Rename(link, target), os.Symlink(target, link)); err != nil {
						t.Fatal(err)
					}
				}
				rollback(t, svc, "")
				if _, err := os.Lstat(target); err == nil {
					t.Error("KaikiDE's file is still in the repository")
				}
				if _, err := os.Lstat(link); err != nil {
					t.Errorf("the user's link is gone: %v", err)
				}
			})
		}
	}
}
