package login_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/login"
)

// fakeSudo does to the temporary root what the real commands do to the system.
type fakeSudo struct {
	t     *testing.T
	root  string
	calls []string
	fail  string
}

func (f *fakeSudo) Run(_ context.Context, name string, args ...string) (string, string, error) {
	f.t.Helper()
	line := strings.ReplaceAll(strings.Join(append([]string{name}, args...), " "), f.root, "")
	f.calls = append(f.calls, line)
	if f.fail != "" && strings.Contains(line, f.fail) {
		return "", "boom", errors.New("exit status 1")
	}
	link := filepath.Join(f.root, "etc/systemd/system/display-manager.service")
	last := args[len(args)-1]
	switch {
	case strings.Contains(line, "install -d"):
		must(f.t, os.MkdirAll(last, 0o750))
	case strings.Contains(line, "install -D"):
		raw, err := os.ReadFile(args[len(args)-2])
		must(f.t, err)
		write(f.t, last, string(raw))
	case strings.Contains(line, "systemctl enable"):
		must(f.t, os.MkdirAll(filepath.Dir(link), 0o750))
		must(f.t, os.Symlink("/usr/lib/systemd/system/sddm.service", link))
	case strings.Contains(line, "systemctl disable"):
		must(f.t, os.Remove(link))
	case strings.Contains(line, " rm "):
		must(f.t, os.RemoveAll(last))
	}
	return "", "", nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o750))
	must(t, os.WriteFile(filepath.Clean(path), []byte(content), 0o600)) //nolint:gosec // G703: a path under t.TempDir.
}

func setup(t *testing.T) (string, *fakeSudo, login.Deps) {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "usr/share/sddm/themes/kaiki/Main.qml"), "")
	write(t, filepath.Join(root, "usr/share/kaiki/sddm.conf"), "[Theme]\nCurrent=kaiki\n")
	write(t, filepath.Join(root, "usr/share/wayland-sessions/hyprland-uwsm.desktop"), "")
	sudo := &fakeSudo{t: t, root: root}
	return root, sudo, login.Deps{
		Root: root, ConfigDir: "/home/a/.config", UID: 1000, Runner: sudo,
		LookPath: func(string) (string, error) { return "/usr/bin/sddm", nil },
	}
}

func TestEnableThenDisableLeavesNothing(t *testing.T) {
	root, sudo, deps := setup(t)
	svc := login.New(deps)
	if _, err := svc.Enable(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"sudo install -d -m 0755 -o 1000 /var/lib/kaiki/login",
		"sudo install -D -m 0644 /usr/share/kaiki/sddm.conf /etc/sddm.conf.d/kaiki.conf",
		"sudo systemctl enable sddm.service",
	}
	if !slices.Equal(sudo.calls, want) {
		t.Fatalf("enable ran\n%s\nwant\n%s", strings.Join(sudo.calls, "\n"), strings.Join(want, "\n"))
	}
	if st := svc.Status(); !st.Enabled || svc.ActiveDataDir() != filepath.Join(root, login.DataDir) {
		t.Errorf("status after enable = %+v", st)
	}
	if _, err := svc.Disable(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{login.DataDir, "etc/sddm.conf.d/kaiki.conf", "etc/systemd/system/display-manager.service"} {
		if _, err := os.Lstat(filepath.Join(root, p)); !os.IsNotExist(err) {
			t.Errorf("%s is left after disable (%v)", p, err)
		}
	}
}

func TestDryRunRunsNothing(t *testing.T) {
	_, sudo, deps := setup(t)
	rep, err := login.New(deps).Enable(t.Context(), true)
	if err != nil || len(rep.Steps) != 3 || len(sudo.calls) != 0 {
		t.Errorf("dry run = %+v, %v, ran %v", rep, err, sudo.calls)
	}
}

func TestEnableRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(root string, d *login.Deps)
		want   error
	}{
		"as root":         {func(_ string, d *login.Deps) { d.UID = 0 }, login.ErrRoot},
		"without sddm":    {func(_ string, d *login.Deps) { d.LookPath = func(string) (string, error) { return "", os.ErrNotExist } }, login.ErrNotInstalled},
		"without theme":   {func(r string, _ *login.Deps) { _ = os.RemoveAll(filepath.Join(r, "usr/share/sddm")) }, login.ErrNotInstalled},
		"without session": {func(r string, _ *login.Deps) { _ = os.RemoveAll(filepath.Join(r, "usr/share/wayland-sessions")) }, login.ErrNotInstalled},
		"next to greetd": {func(r string, _ *login.Deps) {
			dir := filepath.Join(r, "etc/systemd/system")
			_ = os.MkdirAll(dir, 0o750)
			_ = os.Symlink("/usr/lib/systemd/system/greetd.service", filepath.Join(dir, "display-manager.service"))
		}, login.ErrOtherDisplayManager},
	} {
		t.Run(name, func(t *testing.T) {
			root, sudo, deps := setup(t)
			tc.change(root, &deps)
			if _, err := login.New(deps).Enable(t.Context(), false); !errors.Is(err, tc.want) || len(sudo.calls) != 0 {
				t.Errorf("err = %v, want %v; ran %v", err, tc.want, sudo.calls)
			}
		})
	}
}

func TestDisableKeepsAnSDDMThatWasEnabledBefore(t *testing.T) {
	root, sudo, deps := setup(t)
	link := filepath.Join(root, "etc/systemd/system/display-manager.service")
	must(t, os.MkdirAll(filepath.Dir(link), 0o750))
	must(t, os.Symlink("/usr/lib/systemd/system/sddm.service", link))
	svc := login.New(deps)
	for range 2 {
		if _, err := svc.Enable(t.Context(), false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Disable(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(sudo.calls, "\n"), "systemctl") {
		t.Errorf("touched a user's own SDDM: %v", sudo.calls)
	}
}

func TestEnablingTwiceStillDisablesSDDM(t *testing.T) {
	_, sudo, deps := setup(t)
	svc := login.New(deps)
	for range 2 {
		if _, err := svc.Enable(t.Context(), false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Disable(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sudo.calls, "sudo systemctl disable sddm.service") {
		t.Errorf("SDDM stays enabled: %v", sudo.calls)
	}
}

func TestDisableUndoesAHalfFinishedEnable(t *testing.T) {
	root, sudo, deps := setup(t)
	sudo.fail = "install -D"
	svc := login.New(deps)
	rep, err := svc.Enable(t.Context(), false)
	if !errors.Is(err, login.ErrStep) || !rep.Steps[0].Done || rep.Steps[1].Done || rep.Steps[2].Done {
		t.Fatalf("enable = %+v, %v", rep, err)
	}
	if _, err := svc.Disable(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, login.DataDir)); !os.IsNotExist(err) {
		t.Errorf("data directory is left: %v", err)
	}
}

func TestActiveDataDirIsOnlyForTheConfigThatEnabledIt(t *testing.T) {
	_, _, deps := setup(t)
	if got := login.New(deps).ActiveDataDir(); got != "" {
		t.Errorf("active before enable: %q", got)
	}
	if _, err := login.New(deps).Enable(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	deps.ConfigDir = "/tmp/test/.config"
	if got := login.New(deps).ActiveDataDir(); got != "" {
		t.Errorf("another config directory would write to %q", got)
	}
}

func TestStatusNamesWhatOverridesIt(t *testing.T) {
	root, _, deps := setup(t)
	svc := login.New(deps)
	if _, err := svc.Enable(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "etc/sddm.conf"), "[Autologin]\nUser=a\n[Theme]\nCurrent=breeze\n")
	must(t, os.Symlink("/usr/lib/systemd/system/multi-user.target", filepath.Join(root, "etc/systemd/system/default.target")))
	st := svc.Status()
	notes := strings.Join(st.Notes, "\n")
	for _, want := range []string{"without a password", `"breeze"`, "multi-user.target"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes %q do not mention %q", notes, want)
		}
	}
	if st.Enabled {
		t.Error("enabled although another theme is selected")
	}
}
