package wine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/wine"
)

var errBoom = errors.New("boom")

const userReg = `WINE REGISTRY Version 2

[Control Panel\\Desktop] 1798332677
"LogPixels"=dword:00000090

[Software\\Wine\\Drivers] 1798332677
"Graphics"="wayland,x11"
`

// fakeWine acts like the Wine programs: wineboot fills the prefix.
type fakeWine struct {
	prefix  string
	calls   []string
	fail    string // a call containing this fails
	running bool
}

func (f *fakeWine) Run(_ context.Context, name string, args ...string) (string, string, error) {
	call := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, call)
	if strings.Contains(call, "wineserver -k0") {
		if f.running {
			return "", "", nil
		}
		return "", "", errBoom
	}
	if f.fail != "" && strings.Contains(call, f.fail) {
		return "", "it broke", errBoom
	}
	if strings.Contains(call, "wineboot") {
		for _, reg := range []string{"system.reg", "user.reg"} {
			if err := os.WriteFile(filepath.Join(f.prefix, reg), []byte(userReg), 0o600); err != nil {
				return "", "", err
			}
		}
	}
	return "", "", nil
}

type env struct {
	svc    *wine.Service
	fake   *fakeWine
	prefix string
	data   string
}

func setup(t *testing.T) env {
	t.Helper()
	home, data := t.TempDir(), t.TempDir()
	for _, dir := range []string{"mono", "gecko"} {
		if err := os.Mkdir(filepath.Join(data, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	prefix := filepath.Join(home, ".wine")
	fake := &fakeWine{prefix: prefix}
	return env{fake: fake, prefix: prefix, data: data, svc: wine.New(wine.Deps{
		Prefix: prefix, DataDir: data, NTSync: filepath.Join(data, "ntsync"), Runner: fake,
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Now:      func() time.Time { return time.Date(2026, 12, 27, 4, 5, 6, 0, time.UTC) },
	})}
}

func (e env) state(t *testing.T, want string) {
	t.Helper()
	if got := e.svc.Status().State; got != want {
		t.Errorf("state = %q, want %q", got, want)
	}
}

func callsWith(f *fakeWine, part string) []string {
	var found []string
	for _, call := range f.calls {
		if strings.Contains(call, part) {
			found = append(found, call)
		}
	}
	return found
}

func TestSetupCreatesThePrefix(t *testing.T) {
	e := setup(t)
	e.state(t, "none")
	if _, err := e.svc.Setup(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	e.state(t, "ready")
	st := e.svc.Status()
	if st.Driver != "wayland,x11" || st.DPI != 144 || !st.Installed || st.NTSync {
		t.Errorf("status = %+v, want the driver and DPI of user.reg, installed, no NTSync", st)
	}
	want := `env WINEPREFIX=` + e.prefix + ` WINEDEBUG=-all wine reg add HKCU\Software\Wine\Drivers /v Graphics /t REG_SZ /d wayland,x11 /f`
	if !slices.Contains(e.fake.calls, want) {
		t.Errorf("calls = %q, want %q", e.fake.calls, want)
	}

	e.fake.calls = nil
	rep, err := e.svc.Setup(t.Context(), false)
	if err != nil || len(rep.Steps) != 0 || len(e.fake.calls) != 0 {
		t.Errorf("second setup = %+v, %v, calls %q; want nothing done", rep, err, e.fake.calls)
	}
}

func TestSetupTakesAnEmptyDirectory(t *testing.T) {
	e := setup(t)
	if err := os.Mkdir(e.prefix, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Setup(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	e.state(t, "ready")
}

func TestAPrefixOfTheUserIsLeftAlone(t *testing.T) {
	e := setup(t)
	if err := os.Mkdir(e.prefix, 0o750); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(e.prefix, "user.reg")
	if err := os.WriteFile(own, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := e.svc.Setup(t.Context(), false)
	if err != nil || len(rep.Steps) != 0 || len(rep.Notes) != 1 {
		t.Errorf("setup = %+v, %v, want no steps and a note", rep, err)
	}
	if _, err := e.svc.SetDriver(t.Context(), "x11", false); !errors.Is(err, wine.ErrForeign) {
		t.Errorf("driver error = %v, want ErrForeign", err)
	}
	if _, err := e.svc.Reset(t.Context(), false); !errors.Is(err, wine.ErrForeign) {
		t.Errorf("reset error = %v, want ErrForeign", err)
	}
	e.state(t, "foreign")
	entries, err := os.ReadDir(e.prefix)
	if err != nil || len(entries) != 1 || len(e.fake.calls) != 0 {
		t.Errorf("entries = %v, %v, calls %q; want only user.reg and no calls", entries, err, e.fake.calls)
	}
	if raw, err := os.ReadFile(filepath.Clean(own)); err != nil || string(raw) != "mine" {
		t.Errorf("user.reg = %q, %v, want it untouched", raw, err)
	}
}

func TestAFailedSetupCanBeRepeated(t *testing.T) {
	for _, step := range []string{"wineboot", "reg add", "wineserver -w"} {
		t.Run(step, func(t *testing.T) {
			e := setup(t)
			e.fake.fail = step
			if _, err := e.svc.Setup(t.Context(), false); !errors.Is(err, wine.ErrStep) || !strings.Contains(err.Error(), "it broke") {
				t.Fatalf("error = %v, want ErrStep with Wine's message", err)
			}
			e.state(t, "pending")
			e.fake.fail = ""
			if _, err := e.svc.Setup(t.Context(), false); err != nil {
				t.Fatal(err)
			}
			e.state(t, "ready")
		})
	}
}

func TestSetupNamesWhatIsMissing(t *testing.T) {
	e := setup(t)
	if err := os.Remove(filepath.Join(e.data, "gecko")); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Setup(t.Context(), false)
	if !errors.Is(err, wine.ErrNotInstalled) || !strings.Contains(err.Error(), "sudo pacman -S --needed wine-gecko") {
		t.Errorf("error = %v, want ErrNotInstalled with the pacman command", err)
	}
	if _, err := os.Lstat(e.prefix); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("prefix = %v, want none", err)
	}
}

func TestDryRunsChangeNothing(t *testing.T) {
	e := setup(t)
	rep, err := e.svc.Setup(t.Context(), true)
	if err != nil || len(rep.Steps) == 0 || len(e.fake.calls) != 0 {
		t.Errorf("setup = %+v, %v, calls %q; want a plan only", rep, err, e.fake.calls)
	}
	e.state(t, "none")

	if _, err := e.svc.Setup(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if rep, err := e.svc.Reset(t.Context(), true); err != nil || len(rep.Steps) != 1 {
		t.Errorf("reset = %+v, %v, want one step", rep, err)
	}
	e.fake.calls = nil
	if rep, err := e.svc.SetDriver(t.Context(), "x11", true); err != nil || len(rep.Steps) == 0 || len(callsWith(e.fake, "reg add")) != 0 {
		t.Errorf("driver = %+v, %v, calls %q; want a plan only", rep, err, e.fake.calls)
	}
	e.state(t, "ready")
}

func TestSetDriver(t *testing.T) {
	e := setup(t)
	if _, err := e.svc.SetDriver(t.Context(), "x11", false); !errors.Is(err, wine.ErrNotSetUp) {
		t.Errorf("error without a prefix = %v, want ErrNotSetUp", err)
	}
	if _, err := e.svc.Setup(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetDriver(t.Context(), "mac", false); !errors.Is(err, wine.ErrDriver) {
		t.Errorf("error = %v, want ErrDriver", err)
	}
	// Waiting for Wine to save would last as long as an open program does.
	for running, waits := range map[bool]int{false: 1, true: 0} {
		e.fake.calls, e.fake.running = nil, running
		if _, err := e.svc.SetDriver(t.Context(), "x11", false); err != nil {
			t.Fatal(err)
		}
		if len(callsWith(e.fake, "/d x11,wayland /f")) != 1 || len(callsWith(e.fake, "wineserver -w")) != waits {
			t.Errorf("running %v: calls = %q, want x11 first and %d waits", running, e.fake.calls, waits)
		}
	}
}

func TestResetMovesThePrefixAside(t *testing.T) {
	e := setup(t)
	if _, err := e.svc.Setup(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	e.fake.running = true
	if _, err := e.svc.Reset(t.Context(), false); !errors.Is(err, wine.ErrRunning) {
		t.Errorf("error = %v, want ErrRunning", err)
	}
	e.state(t, "ready")
	e.fake.running = false
	if _, err := e.svc.Reset(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	e.state(t, "none")
	if _, err := os.Stat(e.prefix + ".kaiki-20261227-040506/user.reg"); err != nil {
		t.Errorf("the old prefix is not kept: %v", err)
	}
	if rep, err := e.svc.Reset(t.Context(), false); err != nil || len(rep.Steps) != 0 {
		t.Errorf("second reset = %+v, %v, want nothing to do", rep, err)
	}
}
