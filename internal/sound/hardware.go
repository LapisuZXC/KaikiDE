package sound

import (
	"sync"
	"time"
)

const (
	// deviceQuiet is how long devices stay silent after kaikid starts and
	// after the machine wakes: the bus enumerates everything again.
	deviceQuiet = 3 * time.Second
	// deviceBurst joins the devices of one plug into one sound: a dock is
	// a hub and everything behind it.
	deviceBurst = 300 * time.Millisecond

	// The battery lines are the ones the Waybar module colours by.
	batteryCautionPercent = 25
	batteryLowPercent     = 12
)

// DeviceGate decides which device events sound: none right after a start,
// around a sleep or right after the wake-up, and one for a burst.
type DeviceGate struct {
	now func() time.Time

	mu         sync.Mutex
	asleep     bool
	quietUntil time.Time
	last       map[string]time.Time
}

// NewDeviceGate returns a gate whose quiet period starts now. A nil clock
// is time.Now.
func NewDeviceGate(now func() time.Time) *DeviceGate {
	if now == nil {
		now = time.Now
	}
	return &DeviceGate{now: now, quietUntil: now().Add(deviceQuiet), last: map[string]time.Time{}}
}

// Sleep silences devices until Resume: the machine is about to sleep, and
// the kernel's events of the wake-up can arrive before the news of it.
func (g *DeviceGate) Sleep() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asleep = true
}

// Resume starts a quiet period: the machine woke up.
func (g *DeviceGate) Resume() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asleep = false
	g.quietUntil = g.now().Add(deviceQuiet)
}

// Allow reports whether this event should sound now.
func (g *DeviceGate) Allow(event string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	last, seen := g.last[event]
	// A silenced event extends the burst, so a slow dock is still one, and
	// so is a burst that began in a quiet period and outlasts it.
	g.last[event] = now
	if g.asleep || now.Before(g.quietUntil) {
		return false
	}
	return !seen || now.Sub(last) >= deviceBurst
}

// PowerWarning is the power daemon's own verdict on the battery.
type PowerWarning int

// The warnings a Power can carry.
const (
	PowerWarningNone PowerWarning = iota
	PowerWarningLow
	PowerWarningCritical
)

// Power is the machine's power supply at one moment.
type Power struct {
	// OnBattery is false while a charger feeds the machine.
	OnBattery  bool
	HasBattery bool
	Percent    float64
	// Discharging and Charging are both false in the states between
	// (unknown, waiting to discharge).
	Discharging bool
	// Charging also covers a full battery on the charger.
	Charging bool
	Warning  PowerWarning
}

// PowerTracker turns readings of the power supply into events: the charger
// coming and going, and each battery warning once per discharge. The zero
// value is ready; it is not safe for concurrent use.
type PowerTracker struct {
	seen      bool
	onBattery bool
	cautioned bool
	low       bool
}

// Update takes the next reading and returns the events it makes. The first
// reading only sets the baseline: what kaikid finds at its start is not
// news.
func (t *PowerTracker) Update(p Power) []string {
	var events []string
	if t.seen && p.OnBattery != t.onBattery {
		if p.OnBattery {
			events = append(events, EventPowerUnplug)
		} else {
			events = append(events, EventPowerPlug)
		}
	}
	t.onBattery = p.OnBattery
	if warning := t.batteryWarning(p); warning != "" && t.seen {
		events = append(events, warning)
	}
	t.seen = true
	return events
}

// batteryWarning marks the lines the reading has crossed and returns the
// gravest one crossed for the first time in this discharge.
func (t *PowerTracker) batteryWarning(p Power) string {
	if p.Charging {
		t.cautioned, t.low = false, false
	}
	switch line := batteryLine(p); {
	case line == PowerWarningCritical && !t.low:
		// The graver warning stands for both.
		t.cautioned, t.low = true, true
		return EventBatteryLow
	case line == PowerWarningLow && !t.cautioned:
		t.cautioned = true
		return EventBatteryCaution
	}
	return ""
}

// batteryLine is the gravest line a draining battery is under, by its
// percentage or by the power daemon's own warning, which can come earlier
// (it may judge by the time left).
func batteryLine(p Power) PowerWarning {
	switch {
	case !p.HasBattery || !p.Discharging:
		return PowerWarningNone
	case p.Percent <= batteryLowPercent || p.Warning == PowerWarningCritical:
		return PowerWarningCritical
	case p.Percent <= batteryCautionPercent || p.Warning == PowerWarningLow:
		return PowerWarningLow
	}
	return PowerWarningNone
}
