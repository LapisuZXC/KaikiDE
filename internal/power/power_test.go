package power_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/power"
)

func writeSupply(t *testing.T, dir, name string, files map[string]string) {
	t.Helper()
	d := filepath.Join(dir, name)
	if err := os.MkdirAll(d, 0o750); err != nil {
		t.Fatal(err)
	}
	for f, v := range files {
		if err := os.WriteFile(filepath.Join(d, f), []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadBatteryPicksTheFirstBattery(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeSupply(t, dir, "AC", map[string]string{"type": "Mains", "online": "1"})
	writeSupply(t, dir, "BAT1", map[string]string{"type": "Battery", "capacity": "87", "status": "Discharging"})
	writeSupply(t, dir, "hidpp_battery_0", map[string]string{"type": "Battery", "capacity": "40", "status": "Discharging", "scope": "Device"})

	b, err := power.ReadBattery(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !b.Present || b.Capacity != 87 || b.Status != "Discharging" {
		t.Fatalf("ReadBattery = %+v, want BAT1 at 87%% discharging", b)
	}
}

func TestReadBatteryWithoutBattery(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeSupply(t, dir, "AC", map[string]string{"type": "Mains", "online": "1"})

	b, err := power.ReadBattery(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b.Present {
		t.Fatalf("ReadBattery = %+v, want no battery", b)
	}
	if b, err := power.ReadBattery(filepath.Join(dir, "missing")); err != nil || b.Present {
		t.Fatalf("missing dir: %+v, %v; want no battery and no error", b, err)
	}
}

func TestWaybarModule(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		b        power.Battery
		caffeine bool
		text     string
		classes  []string
	}{
		{"idle cup", power.Battery{Present: true, Capacity: 87, Status: "Discharging"}, false, "󰛊 87%", nil},
		{"caffeine fills the cup", power.Battery{Present: true, Capacity: 87, Status: "Discharging"}, true, "󰅶 87%", []string{"caffeine"}},
		{"charging", power.Battery{Present: true, Capacity: 50, Status: "Charging"}, false, "󰛊󱐋 50%", []string{"charging"}},
		{"warning", power.Battery{Present: true, Capacity: 20, Status: "Discharging"}, false, "󰛊 20%", []string{"warning"}},
		{"critical", power.Battery{Present: true, Capacity: 9, Status: "Discharging"}, true, "󰅶 9%", []string{"caffeine", "critical"}},
		{"no battery", power.Battery{}, true, "󰅶", []string{"caffeine", "no-battery"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := power.WaybarModule(tc.b, tc.caffeine)
			if m.Text != tc.text {
				t.Errorf("Text = %q, want %q", m.Text, tc.text)
			}
			if !slices.Equal(m.Class, tc.classes) && (len(m.Class) != 0 || len(tc.classes) != 0) {
				t.Errorf("Class = %v, want %v", m.Class, tc.classes)
			}
			if tc.b.Present && m.Percentage != tc.b.Capacity {
				t.Errorf("Percentage = %d, want %d", m.Percentage, tc.b.Capacity)
			}
			if m.Tooltip == "" {
				t.Error("Tooltip is empty")
			}
		})
	}
}

// fakeProc records started and killed holders and serves /proc/<pid>/cmdline.
type fakeProc struct {
	t       *testing.T
	procDir string
	next    int
	killed  []int
}

func (f *fakeProc) start() (int, error) {
	f.next++
	pid := 4000 + f.next
	d := filepath.Join(f.procDir, strconv.Itoa(pid))
	if err := os.MkdirAll(d, 0o750); err != nil {
		f.t.Fatal(err)
	}
	cmdline := "systemd-inhibit\x00--what=idle\x00--who=KaikiDE\x00sleep\x00infinity\x00"
	if err := os.WriteFile(filepath.Join(d, "cmdline"), []byte(cmdline), 0o600); err != nil {
		f.t.Fatal(err)
	}
	return pid, nil
}

func (f *fakeProc) kill(pid int) error {
	f.killed = append(f.killed, pid)
	return os.RemoveAll(filepath.Join(f.procDir, strconv.Itoa(pid)))
}

func newCaffeine(t *testing.T) (*power.Caffeine, *fakeProc) {
	t.Helper()
	root := t.TempDir()
	fp := &fakeProc{t: t, procDir: filepath.Join(root, "proc")}
	return &power.Caffeine{
		StateFile: filepath.Join(root, "run", "kaiki-caffeine.pid"),
		ProcDir:   fp.procDir,
		Start:     fp.start,
		Kill:      fp.kill,
	}, fp
}

func TestCaffeineToggle(t *testing.T) {
	t.Parallel()
	c, fp := newCaffeine(t)

	if c.Active() {
		t.Fatal("Active before any toggle")
	}
	on, err := c.Toggle()
	if err != nil || !on || !c.Active() {
		t.Fatalf("first Toggle = %v, %v; Active = %v; want on", on, err, c.Active())
	}
	// Turning it on again keeps the one holder.
	if err := c.Set(true); err != nil || fp.next != 1 {
		t.Fatalf("Set(true) while on: err=%v, holders started=%d, want 1", err, fp.next)
	}
	on, err = c.Toggle()
	if err != nil || on || c.Active() {
		t.Fatalf("second Toggle = %v, %v; Active = %v; want off", on, err, c.Active())
	}
	if len(fp.killed) != 1 || fp.killed[0] != 4001 {
		t.Fatalf("killed = %v, want [4001]", fp.killed)
	}
	if _, err := os.Stat(c.StateFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state file left behind: %v", err)
	}
}

func TestCaffeineReportsAHolderThatDiesAtOnce(t *testing.T) {
	t.Parallel()
	c, _ := newCaffeine(t)
	c.PollStep = time.Millisecond
	c.Start = func() (int, error) { return 31337, nil } // never shows up under /proc

	if err := c.Set(true); err == nil {
		t.Fatal("Set(true) with a holder that never runs: want an error")
	}
	if c.Active() {
		t.Fatal("Active after a failed start")
	}
}

func TestCaffeineIgnoresAStaleOrForeignPid(t *testing.T) {
	t.Parallel()
	c, fp := newCaffeine(t)
	if err := os.MkdirAll(filepath.Dir(c.StateFile), 0o750); err != nil {
		t.Fatal(err)
	}

	// A pid that no longer runs.
	if err := os.WriteFile(c.StateFile, []byte("999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c.Active() {
		t.Fatal("stale pid counted as active")
	}

	// A pid reused by an unrelated process must never be killed.
	d := filepath.Join(fp.procDir, "1234")
	if err := os.MkdirAll(d, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "cmdline"), []byte("firefox\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.StateFile, []byte("1234\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c.Active() {
		t.Fatal("foreign pid counted as active")
	}
	if err := c.Set(false); err != nil {
		t.Fatal(err)
	}
	if len(fp.killed) != 0 {
		t.Fatalf("killed a foreign process: %v", fp.killed)
	}
}

func TestCaffeineRefreshesTheBarOnChangesOnly(t *testing.T) {
	t.Parallel()
	c, _ := newCaffeine(t)
	refreshed := 0
	c.Refresh = func() { refreshed++ }

	if _, err := c.Toggle(); err != nil {
		t.Fatal(err)
	}
	if err := c.Set(true); err != nil { // already on: nothing changes
		t.Fatal(err)
	}
	if _, err := c.Toggle(); err != nil {
		t.Fatal(err)
	}
	if err := c.Set(false); err != nil { // already off
		t.Fatal(err)
	}
	if refreshed != 2 {
		t.Fatalf("Refresh called %d times, want 2 (on, then off)", refreshed)
	}
}

func TestPIDsByComm(t *testing.T) {
	t.Parallel()
	proc := t.TempDir()
	for pid, comm := range map[string]string{"10": "waybar", "11": "kitty", "12": "waybar", "self": "waybar"} {
		d := filepath.Join(proc, pid)
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "comm"), []byte(comm+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := power.PIDsByComm(proc, "waybar")
	slices.Sort(got)
	if !slices.Equal(got, []int{10, 12}) {
		t.Fatalf("PIDsByComm = %v, want [10 12]", got)
	}
}
