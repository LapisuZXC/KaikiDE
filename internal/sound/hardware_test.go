package sound_test

import (
	"slices"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// stepClock is a clock the test moves by hand.
type stepClock struct{ now time.Time }

func (c *stepClock) Now() time.Time          { return c.now }
func (c *stepClock) advance(d time.Duration) { c.now = c.now.Add(d) }

func TestDeviceGateIsQuietRightAfterTheStart(t *testing.T) {
	t.Parallel()

	clock := &stepClock{now: time.Unix(1000, 0)}
	gate := sound.NewDeviceGate(clock.Now)

	// The bus enumerates what is already plugged in.
	if gate.Allow("device-added") {
		t.Error("a device sounded at the start")
	}
	clock.advance(2999 * time.Millisecond)
	if gate.Allow("device-added") {
		t.Error("a device sounded 2.999 s after the start")
	}

	clock = &stepClock{now: time.Unix(1000, 0)}
	gate = sound.NewDeviceGate(clock.Now)
	clock.advance(3 * time.Second)
	if !gate.Allow("device-added") {
		t.Error("a device stayed silent 3 s after the start")
	}
}

func TestDeviceGateMakesOneSoundForABurst(t *testing.T) {
	t.Parallel()

	clock := &stepClock{now: time.Unix(1000, 0)}
	gate := sound.NewDeviceGate(clock.Now)
	clock.advance(10 * time.Second)

	// A dock is a hub and everything behind it, each 200 ms after the last.
	got := []bool{gate.Allow("device-added")}
	for range 3 {
		clock.advance(200 * time.Millisecond)
		got = append(got, gate.Allow("device-added"))
	}
	if want := []bool{true, false, false, false}; !slices.Equal(got, want) {
		t.Errorf("a burst of four = %v, want %v", got, want)
	}

	// Pulling it right away is another event with its own sound.
	if !gate.Allow("device-removed") {
		t.Error("the removal was swallowed by the burst of arrivals")
	}

	clock.advance(300 * time.Millisecond)
	if !gate.Allow("device-added") {
		t.Error("a device 300 ms after the burst stayed silent")
	}
}

func TestDeviceGateKeepsABurstSilentAcrossTheEndOfTheQuiet(t *testing.T) {
	t.Parallel()

	clock := &stepClock{now: time.Unix(1000, 0)}
	gate := sound.NewDeviceGate(clock.Now)

	// A dock still enumerating when the quiet period runs out: its last
	// devices belong to the burst that began in silence.
	clock.advance(2900 * time.Millisecond)
	got := []bool{gate.Allow("device-added")}
	for range 2 {
		clock.advance(200 * time.Millisecond)
		got = append(got, gate.Allow("device-added"))
	}
	if want := []bool{false, false, false}; !slices.Equal(got, want) {
		t.Errorf("a burst across the end of the quiet = %v, want %v", got, want)
	}
	clock.advance(300 * time.Millisecond)
	if !gate.Allow("device-added") {
		t.Error("a device after that burst stayed silent")
	}
}

func TestDeviceGateIsQuietAroundASleep(t *testing.T) {
	t.Parallel()

	clock := &stepClock{now: time.Unix(1000, 0)}
	gate := sound.NewDeviceGate(clock.Now)
	clock.advance(time.Hour)

	// The ports power down, the machine sleeps for an hour, and the first
	// events of the wake-up come before the news of it.
	gate.Sleep()
	if gate.Allow("device-removed") {
		t.Error("a device going to sleep sounded")
	}
	clock.advance(time.Hour)
	if gate.Allow("device-added") {
		t.Error("a device sounded before the wake-up was announced")
	}
	gate.Resume()
	clock.advance(2 * time.Second)
	if gate.Allow("device-added") || gate.Allow("device-removed") {
		t.Error("the bus coming back after sleep sounded")
	}
	clock.advance(time.Second)
	if !gate.Allow("device-removed") {
		t.Error("a device stayed silent 3 s after the resume")
	}
}

// The states a laptop's battery goes through.
func charging(percent float64) sound.Power {
	return sound.Power{HasBattery: true, Percent: percent, Charging: true}
}

func discharging(percent float64) sound.Power {
	return sound.Power{OnBattery: true, HasBattery: true, Percent: percent, Discharging: true}
}

func feed(tr *sound.PowerTracker, states ...sound.Power) [][]string {
	out := make([][]string, 0, len(states))
	for _, s := range states {
		out = append(out, tr.Update(s))
	}
	return out
}

func assertEvents(t *testing.T, got [][]string, want ...[]string) {
	t.Helper()
	if !slices.EqualFunc(got, want, func(a, b []string) bool { return slices.Equal(a, b) }) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

func TestPowerTrackerAnnouncesTheCharger(t *testing.T) {
	t.Parallel()

	var tr sound.PowerTracker
	got := feed(&tr,
		charging(80), // what kaikid found at its start: no news
		discharging(80),
		discharging(79),
		charging(79),
	)
	assertEvents(t, got, nil, []string{"power-unplug"}, nil, []string{"power-plug"})
}

func TestPowerTrackerWarnsOncePerDischarge(t *testing.T) {
	t.Parallel()

	var tr sound.PowerTracker
	got := feed(&tr,
		discharging(27),
		discharging(26),
		discharging(25),
		discharging(24),
		discharging(26), // the estimate wobbles around the line
		discharging(25),
		discharging(13),
		discharging(12),
		discharging(11),
		discharging(3),
	)
	assertEvents(t, got,
		nil, nil, []string{"battery-caution"}, nil, nil, nil,
		nil, []string{"battery-low"}, nil, nil)
}

func TestPowerTrackerWarnsAgainAfterCharging(t *testing.T) {
	t.Parallel()

	var tr sound.PowerTracker
	got := feed(&tr,
		discharging(30),
		discharging(10), // straight past both lines: the graver one only
		charging(11),
		discharging(11),
		charging(20),
		discharging(20),
	)
	assertEvents(t, got,
		nil,
		[]string{"battery-low"},
		[]string{"power-plug"},
		[]string{"power-unplug", "battery-low"},
		[]string{"power-plug"},
		[]string{"power-unplug", "battery-caution"})
}

func TestPowerTrackerIsQuietAboutWhatItFindsAtTheStart(t *testing.T) {
	t.Parallel()

	// kaikid restarts at 20%: the warning was given before, or the bar
	// shows it; a restart is not news.
	var tr sound.PowerTracker
	got := feed(&tr, discharging(20), discharging(19), discharging(12))
	assertEvents(t, got, nil, nil, []string{"battery-low"})
}

func TestPowerTrackerFollowsUPowersOwnWarning(t *testing.T) {
	t.Parallel()

	// UPower can warn by time left, above the percentage lines.
	var tr sound.PowerTracker
	low := discharging(40)
	low.Warning = sound.PowerWarningLow
	critical := discharging(30)
	critical.Warning = sound.PowerWarningCritical
	got := feed(&tr, discharging(50), low, low, critical, critical)
	assertEvents(t, got, nil, []string{"battery-caution"}, nil, []string{"battery-low"}, nil)
}

func TestPowerTrackerNeedsABatteryThatDischarges(t *testing.T) {
	t.Parallel()

	var tr sound.PowerTracker
	got := feed(&tr,
		sound.Power{}, // a desktop
		sound.Power{Percent: 0, Discharging: true}, // no battery, whatever the numbers say
		// Plugged in at 10% but not charging yet: nothing drains.
		sound.Power{HasBattery: true, Percent: 10},
	)
	assertEvents(t, got, nil, nil, nil)
}

func TestPowerTrackerKeepsItsMarkThroughAnUnknownState(t *testing.T) {
	t.Parallel()

	// Between two readings UPower can report a state that is neither;
	// that is not a charge, so the warning is not repeated.
	var tr sound.PowerTracker
	unknown := sound.Power{OnBattery: true, HasBattery: true, Percent: 24}
	got := feed(&tr, discharging(30), discharging(25), unknown, discharging(24))
	assertEvents(t, got, nil, []string{"battery-caution"}, nil, nil)
}
