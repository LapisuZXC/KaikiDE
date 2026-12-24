package deploy_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

const lockHelperEnv = "KAIKI_TEST_REMOVE"

// serviceAt is what a kaiki process of its own would work with.
func serviceAt(home string) *deploy.Service {
	return deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateDir:  filepath.Join(home, ".local", "state", "kaiki"),
	})
}

// TestRemoveHelperProcess is no test: the ones below run it as another process.
func TestRemoveHelperProcess(t *testing.T) {
	name, home, asked := strings.Cut(os.Getenv(lockHelperEnv), "=")
	if !asked {
		t.Skip("run by the lock tests")
	}
	svc := serviceAt(home)
	if name == "impatient" {
		svc.SetLockWait(100 * time.Millisecond)
		name = "pa"
	}
	if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: name}); err != nil {
		t.Fatal(err)
	}
}

func removeInProcess(t *testing.T, home, name string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRemoveHelperProcess$") //nolint:gosec // G204: this very test binary
	cmd.Env = append(os.Environ(), lockHelperEnv+"="+name+"="+home)
	return cmd
}

func TestTwoRemovalsAtOnceInTwoProcesses(t *testing.T) {
	t.Parallel()
	for round := range 8 {
		svc, cfg := packV2Home(t)
		home := filepath.Dir(cfg)
		mustWriteFile(t, filepath.Join(cfg, "kaiki", "pkg_user.lst"), "htop\n")
		before := userTree(t, home)
		for _, name := range []string{"pa", "pb"} {
			files := map[string]string{"packages/pkg_user.lst": "fd\n" + name + "\n"}
			for i := range 20 {
				files[fmt.Sprintf("config/%s/%02d", name, i)] = name
			}
			applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, name, files)})
		}
		var outs [2]strings.Builder
		var cmds [2]*exec.Cmd
		for i, name := range []string{"pa", "pb"} {
			cmds[i] = removeInProcess(t, home, name)
			cmds[i].Stdout, cmds[i].Stderr = &outs[i], &outs[i]
			if err := cmds[i].Start(); err != nil {
				t.Fatal(err)
			}
		}
		for i, cmd := range cmds {
			if err := cmd.Wait(); err != nil {
				t.Errorf("round %d: %v: %s", round, err, outs[i].String())
			}
		}
		if left := packs(t, svc); len(left) != 0 {
			t.Errorf("round %d: still listed: %+v", round, left)
		}
		assertTree(t, fmt.Sprint("round ", round), userTree(t, home), before)
		if t.Failed() {
			return
		}
	}
}

// Every command that changes something waits, for a while; one that only looks
// does not.
func TestARunWaitsForAnotherButNotForever(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	pack := func(name string) string {
		return namedPack(t, name, map[string]string{"config/" + name + "/a": name})
	}
	applied := applyPack(t, svc, deploy.PackOptions{Path: pack("pa")})
	applyPack(t, svc, deploy.PackOptions{Path: pack("pb")})
	other := serviceAt(home)
	other.SetLockWait(20 * time.Millisecond)
	patient := make(chan error, 1)
	svc.BeforeStage(func(stage string) error {
		if stage != "files" {
			return nil
		}
		for what, run := range map[string]func() error{
			"apply":  func() error { _, err := other.ApplyPack(t.Context(), deploy.PackOptions{Path: pack("pc")}); return err },
			"remove": func() error { _, err := other.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pb"}); return err },
			"rollback": func() error {
				_, err := other.Rollback(t.Context(), deploy.RollbackOptions{SnapshotID: applied.SnapshotID})
				return err
			},
			"deploy apply": func() error { _, err := other.Apply(t.Context(), deploy.ApplyOptions{SkipSystemd: true}); return err },
		} {
			if err := run(); !errors.Is(err, deploy.ErrBusy) || !strings.Contains(err.Error(), "nothing was changed") {
				t.Errorf("%s during a removal: %v", what, err)
			}
		}
		if _, err := other.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pb", DryRun: true}); err != nil {
			t.Errorf("dry run during a removal: %v", err)
		}
		out, err := removeInProcess(t, home, "impatient").CombinedOutput()
		if err == nil || !strings.Contains(string(out), deploy.ErrBusy.Error()) {
			t.Errorf("another process: %v: %s", err, out)
		}
		go func() {
			_, err := serviceAt(home).RemovePack(t.Context(), deploy.RemoveOptions{Name: "pb"})
			patient <- err
		}()
		return nil
	})
	removePack(t, svc, "pa")
	if err := <-patient; err != nil {
		t.Errorf("the one that waited: %v", err)
	}
	if left := packs(t, svc); len(left) != 0 {
		t.Errorf("left: %+v", left)
	}
}

// The question is asked without the lock, so what was agreed to may be out of
// date by the time of the answer.
func TestARunStopsWhenThePlanIsNotTheOneShown(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	file := filepath.Join(cfg, "foo", "a")
	pack := namedPack(t, "pa", map[string]string{"config/foo/a": "a", "wm/anim.json": "{}"})
	opts := deploy.PackOptions{Path: pack}
	planApply := func() deploy.PackReport {
		dry := opts
		dry.DryRun = true
		return applyPack(t, svc, dry)
	}
	shown := planApply()
	mustWriteFile(t, file, "mine")
	opts.Shown = &shown
	if _, err := svc.ApplyPack(t.Context(), opts); !errors.Is(err, deploy.ErrPlanChanged) {
		t.Errorf("apply: %v", err)
	}
	if err := os.RemoveAll(filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}
	shown = planApply()
	applyPack(t, svc, opts)

	plan, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pa", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, file, "edited")
	if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pa", Shown: &plan}); !errors.Is(err, deploy.ErrPlanChanged) {
		t.Errorf("remove: %v", err)
	}
	mustWriteFile(t, file, "a")
	if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pa", Shown: &plan}); err != nil {
		t.Errorf("remove with the plan shown: %v", err)
	}

	all, err := svc.Rollback(t.Context(), deploy.RollbackOptions{All: true, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{All: true, Shown: &all}); !errors.Is(err, deploy.ErrPlanChanged) {
		t.Errorf("rollback --all: %v", err)
	}
}

// Looking needs no write access, in a home that KaikiDE never wrote to either.
func TestDryRunsNeedNoWriteAccess(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	pack := namedPack(t, "pa", map[string]string{"config/foo/a": "a"})
	readOnly := func(mode os.FileMode) {
		for _, dir := range []string{home, filepath.Join(home, ".local", "share", "kaiki"), filepath.Join(home, ".local", "share", "kaiki", "deploy"), filepath.Join(home, ".local", "state", "kaiki")} {
			if err := os.Chmod(dir, mode); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() { readOnly(0o700) })
	readOnly(0o500)
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: pack, DryRun: true}); err != nil {
		t.Errorf("apply: %v", err)
	}
	readOnly(0o700)
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	readOnly(0o500)
	if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pa", DryRun: true}); err != nil {
		t.Errorf("remove: %v", err)
	}
	for _, all := range []bool{false, true} {
		if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{All: all, DryRun: true}); err != nil {
			t.Errorf("rollback (all %v): %v", all, err)
		}
	}
}
