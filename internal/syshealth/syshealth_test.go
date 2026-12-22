package syshealth_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
)

func TestFailedUnitsReadsBothScopes(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "systemctl" {
			t.Fatalf("ran %s", name)
		}
		if slices.Contains(args, "--user") {
			return []byte(`[{"unit":"waybar.service","load":"loaded","active":"failed","sub":"failed","description":"Waybar"}]`), nil
		}
		return []byte(`[{"unit":"nfs.mount","load":"loaded","active":"failed","sub":"failed","description":"NFS share"}]`), nil
	}
	got, answered, err := syshealth.FailedUnits(context.Background(), run)
	if err != nil || len(answered) != 2 {
		t.Fatal(answered, err)
	}
	want := []syshealth.Unit{
		{Name: "nfs.mount", Scope: syshealth.ScopeSystem, Description: "NFS share"},
		{Name: "waybar.service", Scope: syshealth.ScopeUser, Description: "Waybar"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("FailedUnits = %+v, want %+v", got, want)
	}
}

// One scope failing (no user manager in a container) still reports the other.
func TestFailedUnitsKeepsTheScopeThatAnswered(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if slices.Contains(args, "--user") {
			return nil, errors.New("no user bus")
		}
		return []byte(`[]`), nil
	}
	got, answered, err := syshealth.FailedUnits(context.Background(), run)
	if err == nil || len(got) != 0 || !slices.Equal(answered, []string{syshealth.ScopeSystem}) {
		t.Errorf("FailedUnits = %v, %v, %v; want no units, only system answered, and the user error", got, answered, err)
	}
	bad := func(context.Context, string, ...string) ([]byte, error) { return []byte("not json"), nil }
	if _, _, err := syshealth.FailedUnits(context.Background(), bad); err == nil {
		t.Error("garbage from systemctl was accepted")
	}
}

func TestFindPacnewSkipsWhatItCannotRead(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(rel string, at time.Time) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	old, recent := time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour)
	write("pacman.conf.pacnew", old)
	write("ssh/sshd_config.pacnew", recent)
	write("ssh/sshd_config", recent)
	write("locked/secret.pacnew", recent)
	if err := os.Chmod(filepath.Join(root, "locked"), 0); err != nil {
		t.Fatal(err)
	}
	// G302: a directory needs its x bit back to be removed.
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "locked"), 0o700) }) //nolint:gosec // see above

	got := syshealth.FindPacnew(root)
	var paths []string
	for _, p := range got {
		paths = append(paths, strings.TrimPrefix(p.Path, root))
	}
	if want := []string{"/ssh/sshd_config.pacnew", "/pacman.conf.pacnew"}; !slices.Equal(paths, want) {
		t.Errorf("FindPacnew = %v, want %v (newest first)", paths, want)
	}
}

func TestNewProblemsListsOnlyWhatAppeared(t *testing.T) {
	t.Parallel()
	u := func(n string) syshealth.Unit { return syshealth.Unit{Name: n, Scope: syshealth.ScopeSystem} }
	p := func(n string) syshealth.Pacnew { return syshealth.Pacnew{Path: n} }
	before := syshealth.Report{Failed: []syshealth.Unit{u("a.service")}, Pacnew: []syshealth.Pacnew{p("/etc/x.pacnew")}}
	after := syshealth.Report{Failed: []syshealth.Unit{u("a.service"), u("b.service")}, Pacnew: []syshealth.Pacnew{p("/etc/x.pacnew"), p("/etc/y.pacnew")}}
	units, pacnew := syshealth.NewProblems(before, after)
	if len(units) != 1 || units[0].Name != "b.service" || len(pacnew) != 1 || pacnew[0].Path != "/etc/y.pacnew" {
		t.Errorf("NewProblems = %v, %v", units, pacnew)
	}
	if !after.Has(u("b.service")) || after.Has(u("c.service")) || !after.HasPacnew("/etc/y.pacnew") {
		t.Error("Has/HasPacnew wrong")
	}
}

// Merge keeps the units of a scope that did not answer, so a hiccup does not
// make them "new" again.
func TestMergeKeepsUnansweredScopes(t *testing.T) {
	t.Parallel()
	prev := syshealth.Report{Failed: []syshealth.Unit{{Name: "a.service", Scope: syshealth.ScopeUser}, {Name: "b.service", Scope: syshealth.ScopeSystem}}}
	got := syshealth.Merge(prev, nil, []string{syshealth.ScopeSystem}, nil)
	if len(got.Failed) != 1 || got.Failed[0].Name != "a.service" {
		t.Errorf("Merge = %+v, want the user unit kept and the system one gone", got.Failed)
	}
	if !slices.Equal(got.Unanswered, []string{syshealth.ScopeUser}) || got.Pacnew == nil {
		t.Errorf("Merge = %+v, want user unanswered and a non-nil pacnew list", got)
	}
}

// A .pacnew merged and removed by hand leaves the list without waiting for
// the next pacman run.
func TestStillThereDropsRemovedFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	kept := filepath.Join(dir, "a.pacnew")
	if err := os.WriteFile(kept, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := syshealth.StillThere([]syshealth.Pacnew{{Path: kept}, {Path: filepath.Join(dir, "gone.pacnew")}})
	if len(got) != 1 || got[0].Path != kept {
		t.Errorf("StillThere = %+v", got)
	}
}

// The announcer tells about a unit once an hour at most, ignores the first
// answer of each scope, and folds a mass failure into one notification.
func TestAnnouncerCoolsDownAndFolds(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	a := syshealth.NewAnnouncer()
	u := func(n string) syshealth.Unit { return syshealth.Unit{Name: n, Scope: syshealth.ScopeSystem} }
	if got := a.Units([]syshealth.Unit{u("x.service")}, []string{syshealth.ScopeSystem}, now); len(got) != 0 {
		t.Errorf("first answer announced %v", got)
	}
	if got := a.Units([]syshealth.Unit{u("y.service")}, []string{syshealth.ScopeSystem}, now); len(got) != 1 {
		t.Errorf("a new failure = %v, want announced", got)
	}
	if got := a.Units([]syshealth.Unit{u("y.service")}, []string{syshealth.ScopeSystem}, now.Add(10*time.Minute)); len(got) != 0 {
		t.Errorf("a flapping unit announced again within the hour: %v", got)
	}
	if got := a.Units([]syshealth.Unit{u("y.service")}, []string{syshealth.ScopeSystem}, now.Add(2*time.Hour)); len(got) != 1 {
		t.Errorf("after an hour = %v, want announced again", got)
	}
	// A scope whose first answer comes late is not announced either.
	if got := a.Units([]syshealth.Unit{{Name: "w.service", Scope: syshealth.ScopeUser}}, []string{syshealth.ScopeUser}, now); len(got) != 0 {
		t.Errorf("first user answer announced %v", got)
	}
}
