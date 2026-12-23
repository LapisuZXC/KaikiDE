package dbus_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	godbus "github.com/godbus/dbus/v5"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

const (
	upowerPath  = "/org/freedesktop/UPower"
	displayPath = "/org/freedesktop/UPower/devices/DisplayDevice"
	logindPath  = "/org/freedesktop/login1"
)

var errNoService = errors.New("org.freedesktop.DBus.Error.ServiceUnknown")

// systemConn is a system bus with UPower's two objects: GetAll answers per
// object path, and the test sends the signals.
type systemConn struct {
	props   map[string]map[string]godbus.Variant
	matches []string
	ch      chan<- *godbus.Signal
	// subscribed is closed once the watcher listens, so the test can send.
	subscribed chan struct{}
}

func newSystemConn(props map[string]map[string]godbus.Variant) *systemConn {
	return &systemConn{props: props, subscribed: make(chan struct{})}
}

func (c *systemConn) CallWithContext(_ context.Context, _, path, method string, _ ...any) ([]any, error) {
	if method != "org.freedesktop.DBus.Properties.GetAll" {
		return nil, errNoService
	}
	p, ok := c.props[path]
	if !ok {
		return nil, errNoService
	}
	return []any{p}, nil
}

func (c *systemConn) AddMatchSignal(sender, path, iface, member string) error {
	c.matches = append(c.matches, sender+" "+path+" "+iface+"."+member)
	return nil
}

func (c *systemConn) Signal(ch chan<- *godbus.Signal) {
	c.ch = ch
	close(c.subscribed)
}

func (c *systemConn) Close() error { return nil }

func variants(kv map[string]any) map[string]godbus.Variant {
	out := make(map[string]godbus.Variant, len(kv))
	for k, v := range kv {
		out[k] = godbus.MakeVariant(v)
	}
	return out
}

// laptopProps is what `busctl introspect` shows for a laptop on its charger
// (UPower 1.91): State 4 is fully charged, WarningLevel 1 is none.
func laptopProps() map[string]map[string]godbus.Variant {
	return map[string]map[string]godbus.Variant{
		upowerPath:  variants(map[string]any{"OnBattery": false, "LidIsPresent": true, "DaemonVersion": "1.91.6"}),
		displayPath: variants(map[string]any{"IsPresent": true, "Type": uint32(2), "Percentage": float64(100), "State": uint32(4), "WarningLevel": uint32(1)}),
	}
}

func propsChanged(path, iface string, changed map[string]any) *godbus.Signal {
	return &godbus.Signal{
		Sender: ":1.7",
		Path:   godbus.ObjectPath(path),
		Name:   "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body:   []any{iface, variants(changed), []string{}},
	}
}

func prepareForSleep(start bool) *godbus.Signal {
	return &godbus.Signal{Sender: ":1.3", Path: logindPath, Name: "org.freedesktop.login1.Manager.PrepareForSleep", Body: []any{start}}
}

// watched is what the watcher reported: every power reading, the number of
// sleeps and resumes and the UPower error.
type watched struct {
	power       []dbus.Power
	sleeps      int
	resumes     int
	unavailable error
}

// watch runs Watch on conn and sends the signals. Signals are handled in
// order, so it sends one more resume after them and waits for that one.
func watch(t *testing.T, conn *systemConn, signals ...*godbus.Signal) watched {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var got watched
	resumed := make(chan struct{}, len(signals)+1)
	done := make(chan error, 1)
	go func() {
		done <- dbus.NewSystem(conn).Watch(ctx, dbus.SystemEvents{
			Power:            func(p dbus.Power) { got.power = append(got.power, p) },
			PowerUnavailable: func(err error) { got.unavailable = err },
			Sleep:            func() { got.sleeps++ },
			Resume:           func() { resumed <- struct{}{} },
		})
	}()
	<-conn.subscribed
	wantResumes := 1
	for _, sig := range signals {
		if sig.Name == "org.freedesktop.login1.Manager.PrepareForSleep" && sig.Body[0] == false {
			wantResumes++
		}
		conn.ch <- sig
	}
	conn.ch <- prepareForSleep(false)
	for range wantResumes {
		<-resumed
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Watch: %v", err)
	}
	got.resumes = wantResumes - 1
	return got
}

func TestSystemWatchReadsThePowerSupplyAtTheStart(t *testing.T) {
	t.Parallel()

	conn := newSystemConn(laptopProps())
	got := watch(t, conn)

	want := []dbus.Power{{OnBattery: false, BatteryPresent: true, Percentage: 100, State: dbus.BatteryFull, Warning: dbus.BatteryWarningNone}}
	if !slices.Equal(got.power, want) {
		t.Errorf("power = %+v, want %+v", got.power, want)
	}
	if got.unavailable != nil {
		t.Errorf("unavailable = %v", got.unavailable)
	}
	wantMatches := []string{
		"org.freedesktop.UPower /org/freedesktop/UPower org.freedesktop.DBus.Properties.PropertiesChanged",
		"org.freedesktop.UPower /org/freedesktop/UPower/devices/DisplayDevice org.freedesktop.DBus.Properties.PropertiesChanged",
		"org.freedesktop.login1 /org/freedesktop/login1 org.freedesktop.login1.Manager.PrepareForSleep",
	}
	if !slices.Equal(conn.matches, wantMatches) {
		t.Errorf("matches = %q, want %q", conn.matches, wantMatches)
	}
}

func TestSystemWatchFollowsPropertyChanges(t *testing.T) {
	t.Parallel()

	got := watch(t, newSystemConn(laptopProps()),
		propsChanged(upowerPath, "org.freedesktop.UPower", map[string]any{"OnBattery": true}),
		propsChanged(displayPath, "org.freedesktop.UPower.Device", map[string]any{"State": uint32(2), "TimeToEmpty": int64(7200)}),
		propsChanged(displayPath, "org.freedesktop.UPower.Device", map[string]any{"Percentage": float64(12), "WarningLevel": uint32(3)}),
	)

	want := []dbus.Power{
		{BatteryPresent: true, Percentage: 100, State: dbus.BatteryFull, Warning: dbus.BatteryWarningNone},
		{OnBattery: true, BatteryPresent: true, Percentage: 100, State: dbus.BatteryFull, Warning: dbus.BatteryWarningNone},
		{OnBattery: true, BatteryPresent: true, Percentage: 100, State: dbus.BatteryDischarging, Warning: dbus.BatteryWarningNone},
		{OnBattery: true, BatteryPresent: true, Percentage: 12, State: dbus.BatteryDischarging, Warning: dbus.BatteryWarningLow},
	}
	if !slices.Equal(got.power, want) {
		t.Errorf("power = %+v\nwant    %+v", got.power, want)
	}
}

func TestSystemWatchIgnoresWhatItDidNotAskFor(t *testing.T) {
	t.Parallel()

	got := watch(t, newSystemConn(laptopProps()),
		// Another device's battery (a mouse) is not the machine's.
		propsChanged("/org/freedesktop/UPower/devices/mouse_dev", "org.freedesktop.UPower.Device", map[string]any{"Percentage": float64(5)}),
		// Another interface on the same object.
		propsChanged(displayPath, "org.example.Other", map[string]any{"Percentage": float64(5)}),
		// A value of the wrong type keeps the old one.
		propsChanged(displayPath, "org.freedesktop.UPower.Device", map[string]any{"Percentage": "five"}),
		&godbus.Signal{Path: displayPath, Name: "org.freedesktop.DBus.Properties.PropertiesChanged", Body: []any{"short"}},
	)

	if len(got.power) != 2 || got.power[1].Percentage != 100 {
		t.Errorf("power = %+v, want the start and one unchanged reading", got.power)
	}
}

func TestSystemWatchReportsSleepAndResume(t *testing.T) {
	t.Parallel()

	got := watch(t, newSystemConn(laptopProps()),
		prepareForSleep(true), prepareForSleep(false), prepareForSleep(true),
		&godbus.Signal{Path: logindPath, Name: "org.freedesktop.login1.Manager.PrepareForSleep", Body: []any{"yes"}},
	)
	if got.sleeps != 2 || got.resumes != 1 {
		t.Errorf("sleeps = %d, resumes = %d; want 2 and 1", got.sleeps, got.resumes)
	}
}

func TestSystemWatchWorksWithoutUPower(t *testing.T) {
	t.Parallel()

	conn := newSystemConn(nil)
	got := watch(t, conn,
		// UPower started later: without a first reading its changes say
		// too little, so they stay ignored.
		propsChanged(upowerPath, "org.freedesktop.UPower", map[string]any{"OnBattery": true}),
		prepareForSleep(false),
	)

	if !errors.Is(got.unavailable, dbus.ErrNoUPower) {
		t.Errorf("unavailable = %v, want ErrNoUPower", got.unavailable)
	}
	if len(got.power) != 0 {
		t.Errorf("power = %+v, want none", got.power)
	}
	if got.resumes != 1 {
		t.Errorf("resumes = %d, want 1: logind works without UPower", got.resumes)
	}
}

func TestSystemWatchEndsWhenTheBusGoes(t *testing.T) {
	t.Parallel()

	conn := newSystemConn(laptopProps())
	done := make(chan error, 1)
	go func() { done <- dbus.NewSystem(conn).Watch(context.Background(), dbus.SystemEvents{}) }()
	<-conn.subscribed
	close(conn.ch) // godbus closes the channel with the connection
	if err := <-done; !errors.Is(err, dbus.ErrSystemUnavailable) {
		t.Fatalf("Watch = %v, want ErrSystemUnavailable", err)
	}
}
