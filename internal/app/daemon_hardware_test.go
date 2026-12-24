package app_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/uevent"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// testClock is the hardware clock a test moves by hand.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeUEvents is the kernel's socket: the test sends the datagrams. The
// channel is unbuffered, so once a later send returns, kaikid has handled
// every earlier one.
type fakeUEvents struct {
	msgs   chan []byte
	closed chan struct{}
	once   sync.Once
}

func newFakeUEvents() *fakeUEvents {
	return &fakeUEvents{msgs: make(chan []byte), closed: make(chan struct{})}
}

func (f *fakeUEvents) Receive() ([]byte, bool, error) {
	select {
	case msg := <-f.msgs:
		return msg, true, nil
	case <-f.closed:
		return nil, false, os.ErrClosed
	}
}

func (f *fakeUEvents) Close() error {
	f.once.Do(func() { close(f.closed) })
	return nil
}

func (f *fakeUEvents) send(t *testing.T, action, devPath string) {
	t.Helper()
	msg := strings.Join([]string{action + "@" + devPath, "ACTION=" + action, "DEVPATH=" + devPath, "SUBSYSTEM=usb", "DEVTYPE=usb_device", ""}, "\x00")
	f.deliver(t, []byte(msg))
}

// settle returns once everything sent before has been handled.
func (f *fakeUEvents) settle(t *testing.T) {
	t.Helper()
	f.deliver(t, []byte("noise"))
}

func (f *fakeUEvents) deliver(t *testing.T, msg []byte) {
	t.Helper()
	select {
	case f.msgs <- msg:
	case <-time.After(3 * time.Second):
		t.Fatal("kaikid does not read device events")
	}
}

// fakeSystemBus is the system bus: the test calls kaikid's callbacks, one
// at a time, on the watching goroutine.
type fakeSystemBus struct {
	steps chan func(dbus.SystemEvents)
	// lost ends the watch with an error, as a bus that went away does.
	lost   chan error
	closed chan struct{}
}

func newFakeSystemBus() *fakeSystemBus {
	return &fakeSystemBus{steps: make(chan func(dbus.SystemEvents)), lost: make(chan error), closed: make(chan struct{})}
}

func (f *fakeSystemBus) Watch(ctx context.Context, ev dbus.SystemEvents) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case step := <-f.steps:
			step(ev)
		case err := <-f.lost:
			return err
		}
	}
}

func (f *fakeSystemBus) Close() error {
	close(f.closed)
	return nil
}

// do runs step in the watcher and returns when it has run.
func (f *fakeSystemBus) do(t *testing.T, step func(dbus.SystemEvents)) {
	t.Helper()
	for _, s := range []func(dbus.SystemEvents){step, func(dbus.SystemEvents) {}} {
		select {
		case f.steps <- s:
		case <-time.After(3 * time.Second):
			t.Fatal("kaikid does not watch the system bus")
		}
	}
}

// lockedLog is kaikid's stderr. A sound still playing when kaikid stops
// can report its player's error afterwards, so reads are locked too.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// startHardwareDaemon runs kaikid on the given hardware, with the theme
// files the hardware events need, and returns its log once it has stopped.
func startHardwareDaemon(t *testing.T, env soundEnv, hw app.Hardware) (stop func() string) {
	t.Helper()
	for _, name := range []string{"device-removed", "power-plug", "power-unplug", "battery-caution", "battery-low"} {
		writeTestFile(t, filepath.Join(env.stereo, name+".wav"), "wav")
	}
	ctx, cancel := context.WithCancel(context.Background())
	var stdout bytes.Buffer
	stderr := &lockedLog{}
	done := make(chan int, 1)
	go func() { done <- app.RunDaemon(ctx, nil, &stdout, stderr, hw) }()
	c := dialTestDaemon(t, env.sock)
	_ = c.Close()
	var once sync.Once
	stop = func() string {
		once.Do(func() {
			cancel()
			if code := <-done; code != 0 {
				t.Errorf("kaikid exited with %d: %s", code, stderr.String())
			}
		})
		return stderr.String()
	}
	t.Cleanup(func() { stop() })
	return stop
}

// countPlays is how many times the fake player ran.
func countPlays(t *testing.T, env soundEnv) int {
	t.Helper()
	n := 0
	for _, word := range env.plays(t) {
		if word == "pw-play" {
			n++
		}
	}
	return n
}

func TestDaemonSoundsUSBDevices(t *testing.T) {
	env := setupSoundEnv(t)
	clock := &testClock{now: time.Unix(1000, 0)}
	events := newFakeUEvents()
	bus := newFakeSystemBus()
	startHardwareDaemon(t, env, app.Hardware{
		UEvents: func() (uevent.Conn, error) { return events, nil },
		System:  func() (app.SystemBus, error) { return bus, nil },
		Sysfs:   filepath.Join(env.tmp, "sys"),
		Now:     clock.Now,
	})
	const stick = "/devices/pci0000:00/0000:00:14.0/usb1/1-2"

	// Each event reaches the sound service once: its own limit of one
	// sound per event in 80 ms runs on the real clock.

	// The bus enumerates at the start: silence, but the device counts.
	events.send(t, "add", stick)
	events.settle(t)
	clock.advance(3 * time.Second)

	// Around a sleep the ports go down and the bus enumerates again.
	bus.do(t, func(ev dbus.SystemEvents) { ev.Sleep() })
	events.send(t, "remove", stick)
	events.settle(t)
	clock.advance(time.Hour)
	bus.do(t, func(ev dbus.SystemEvents) { ev.Resume() })
	events.send(t, "add", stick)
	events.settle(t)
	clock.advance(3 * time.Second)

	// A root hub never sounds; a device that came during the silence can
	// be pulled with a sound.
	events.send(t, "add", "/devices/pci0000:00/0000:00:14.0/usb2")
	events.send(t, "remove", stick)
	env.waitForPlay(t, filepath.Join(env.stereo, "device-removed.wav"))
	events.send(t, "add", stick)
	env.waitForPlay(t, filepath.Join(env.stereo, "device-added.wav"))
	events.settle(t)
	if n := countPlays(t, env); n != 2 {
		t.Errorf("%d sounds, want 2: %q", n, env.plays(t))
	}
}

// The shell's desktop clock wakes once a minute, on a timer that stands still
// during a sleep: it needs to hear of the wake-up.
func TestDaemonTellsTheShellOfAWakeUp(t *testing.T) {
	env := setupSoundEnv(t)
	bus := newFakeSystemBus()
	startHardwareDaemon(t, env, app.Hardware{
		System: func() (app.SystemBus, error) { return bus, nil },
	})
	c := dialTestDaemon(t, env.sock)
	defer func() { _ = c.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sub, err := c.Subscribe(ctx, []protocol.Topic{"desktop"})
	if err != nil {
		t.Fatalf("subscribe desktop: %v", err)
	}

	bus.do(t, func(ev dbus.SystemEvents) {
		ev.Sleep()
		ev.Resume()
	})
	ev, err := sub.Next(ctx)
	if err != nil {
		t.Fatalf("no event after the wake-up: %v", err)
	}
	if ev.Topic != "desktop" || ev.Type != "resumed" || len(ev.Data) != 0 {
		t.Errorf("event = %s/%s with data %q, want desktop/resumed without data", ev.Topic, ev.Type, ev.Data)
	}
}

func TestDaemonSoundsUSBDevicesAgainWhenTheBusGoesDuringASleep(t *testing.T) {
	env := setupSoundEnv(t)
	clock := &testClock{now: time.Unix(1000, 0)}
	events := newFakeUEvents()
	bus := newFakeSystemBus()
	stop := startHardwareDaemon(t, env, app.Hardware{
		UEvents: func() (uevent.Conn, error) { return events, nil },
		System:  func() (app.SystemBus, error) { return bus, nil },
		Sysfs:   filepath.Join(env.tmp, "sys"),
		Now:     clock.Now,
	})
	clock.advance(time.Minute)

	// The sleep is announced, and then the bus goes: nobody is left to
	// announce the wake-up.
	bus.do(t, func(ev dbus.SystemEvents) { ev.Sleep() })
	bus.lost <- errNoBus
	<-bus.closed
	clock.advance(3 * time.Second)

	events.send(t, "add", "/devices/pci0000:00/0000:00:14.0/usb1/1-2")
	env.waitForPlay(t, filepath.Join(env.stereo, "device-added.wav"))
	if log := stop(); !strings.Contains(log, "no more power sounds") {
		t.Errorf("the lost bus is not in the log: %q", log)
	}
}

func TestDaemonSoundsTheChargerAndTheBattery(t *testing.T) {
	env := setupSoundEnv(t)
	bus := newFakeSystemBus()
	stop := startHardwareDaemon(t, env, app.Hardware{System: func() (app.SystemBus, error) { return bus, nil }})

	reading := func(p dbus.Power) {
		bus.do(t, func(ev dbus.SystemEvents) { ev.Power(p) })
	}
	reading(dbus.Power{BatteryPresent: true, Percentage: 80, State: dbus.BatteryCharging})
	reading(dbus.Power{OnBattery: true, BatteryPresent: true, Percentage: 80, State: dbus.BatteryDischarging})
	env.waitForPlay(t, filepath.Join(env.stereo, "power-unplug.wav"))
	reading(dbus.Power{OnBattery: true, BatteryPresent: true, Percentage: 25, State: dbus.BatteryDischarging})
	env.waitForPlay(t, filepath.Join(env.stereo, "battery-caution.wav"))
	reading(dbus.Power{OnBattery: true, BatteryPresent: true, Percentage: 12, State: dbus.BatteryDischarging})
	env.waitForPlay(t, filepath.Join(env.stereo, "battery-low.wav"))
	reading(dbus.Power{BatteryPresent: true, Percentage: 12, State: dbus.BatteryCharging})
	env.waitForPlay(t, filepath.Join(env.stereo, "power-plug.wav"))

	stop()
	select {
	case <-bus.closed:
	default:
		t.Error("kaikid left the system bus connection open")
	}
	if n := countPlays(t, env); n != 4 {
		t.Errorf("%d sounds, want 4: %q", n, env.plays(t))
	}
}

var (
	errNoNetlink = errors.New("socket: operation not permitted")
	errNoBus     = errors.New("dial unix /run/dbus/system_bus_socket: no such file")
)

func TestDaemonRunsWithoutItsHardware(t *testing.T) {
	env := setupSoundEnv(t)
	// The socket answers before the device loops start, so a stop right after
	// an answer could come before kaikid has looked for its hardware.
	var asked sync.WaitGroup
	asked.Add(2)
	stop := startHardwareDaemon(t, env, app.Hardware{
		UEvents: func() (uevent.Conn, error) { asked.Done(); return nil, errNoNetlink },
		System:  func() (app.SystemBus, error) { asked.Done(); return nil, errNoBus },
	})
	c := dialTestDaemon(t, env.sock)
	if got := playOutcome(t, c, map[string]any{"event": "screen-capture"}); got != "played" {
		t.Fatalf("outcome = %q, want played", got)
	}
	_ = c.Close()

	asked.Wait()
	log := stop()
	for _, want := range []string{
		"kaikid: no USB sounds: socket: operation not permitted\n",
		"kaikid: no power sounds: dial unix /run/dbus/system_bus_socket: no such file\n",
	} {
		if strings.Count(log, want) != 1 {
			t.Errorf("log = %q, want one %q", log, want)
		}
	}
}

func TestDaemonSaysOnceThatUPowerIsMissing(t *testing.T) {
	env := setupSoundEnv(t)
	bus := newFakeSystemBus()
	stop := startHardwareDaemon(t, env, app.Hardware{System: func() (app.SystemBus, error) { return bus, nil }})
	bus.do(t, func(ev dbus.SystemEvents) { ev.PowerUnavailable(dbus.ErrNoUPower) })

	if log := stop(); !strings.Contains(log, "kaikid: no power sounds: UPower does not answer\n") {
		t.Errorf("log = %q", log)
	}
}

func TestSoundPowerReadsUPowersStates(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   dbus.Power
		want sound.Power
	}{
		{"a desktop", dbus.Power{}, sound.Power{}},
		{"draining", dbus.Power{OnBattery: true, BatteryPresent: true, Percentage: 40, State: dbus.BatteryDischarging, Warning: dbus.BatteryWarningNone},
			sound.Power{OnBattery: true, HasBattery: true, Percent: 40, Discharging: true}},
		{"charging", dbus.Power{BatteryPresent: true, Percentage: 40, State: dbus.BatteryCharging}, sound.Power{HasBattery: true, Percent: 40, Charging: true}},
		{"full", dbus.Power{BatteryPresent: true, Percentage: 100, State: dbus.BatteryFull}, sound.Power{HasBattery: true, Percent: 100, Charging: true}},
		{"held at a charge limit", dbus.Power{BatteryPresent: true, Percentage: 80, State: dbus.BatteryPendingCharge}, sound.Power{HasBattery: true, Percent: 80, Charging: true}},
		{"about to drain", dbus.Power{OnBattery: true, BatteryPresent: true, Percentage: 80, State: dbus.BatteryPendingDischarge}, sound.Power{OnBattery: true, HasBattery: true, Percent: 80}},
		{"UPower warns", dbus.Power{BatteryPresent: true, State: dbus.BatteryDischarging, Warning: dbus.BatteryWarningLow}, sound.Power{HasBattery: true, Discharging: true, Warning: sound.PowerWarningLow}},
		{"UPower is about to act", dbus.Power{BatteryPresent: true, State: dbus.BatteryDischarging, Warning: dbus.BatteryWarningAction}, sound.Power{HasBattery: true, Discharging: true, Warning: sound.PowerWarningCritical}},
	}
	for _, tc := range cases {
		if got := app.SoundPower(tc.in); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
