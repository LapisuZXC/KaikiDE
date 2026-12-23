package app

import (
	"context"
	"fmt"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/uevent"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// SystemBus is the part of the system bus kaikid follows: the power supply
// and the wake-ups.
type SystemBus interface {
	Watch(ctx context.Context, ev dbus.SystemEvents) error
	Close() error
}

// Hardware is where kaikid hears about devices and power, for the sounds
// they make. The zero value hears nothing, which is what a test wants.
type Hardware struct {
	// UEvents opens the kernel's device events; nil means no device sounds.
	UEvents func() (uevent.Conn, error)
	// System connects to the system bus; nil means no power sounds, and
	// no quiet period after a resume.
	System func() (SystemBus, error)
	// Sysfs is where /sys is mounted.
	Sysfs string
	// Now is the clock of the quiet periods; nil means time.Now.
	Now func() time.Time
}

// HostHardware is the machine kaikid runs on.
func HostHardware() Hardware {
	return Hardware{
		UEvents: uevent.Open,
		System: func() (SystemBus, error) {
			return dbus.ConnectSystem()
		},
		Sysfs: "/sys",
	}
}

// runDeviceWatch sounds USB devices coming and going. Without the socket
// (a sandbox that forbids netlink) kaikid says so once and goes on.
func (d *daemonRuntime) runDeviceWatch(ctx context.Context) {
	if d.hardware.UEvents == nil {
		return
	}
	conn, err := d.hardware.UEvents()
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: no USB sounds: %v\n", err)
		return
	}
	usb := uevent.NewUSBDevices(d.hardware.Sysfs)
	err = uevent.Listen(ctx, conn, func(ev uevent.Event) {
		// Counted even while the gate is quiet: a device that arrived
		// then can still be pulled later.
		event, ok := deviceSoundEvent(usb.Change(ev))
		if ok && d.deviceGate.Allow(event) {
			d.soundSvc.Play(event)
		}
	})
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: no more USB sounds: %v\n", err)
	}
}

func deviceSoundEvent(change uevent.USBChange) (string, bool) {
	switch change {
	case uevent.USBAdded:
		return sound.EventDeviceAdded, true
	case uevent.USBRemoved:
		return sound.EventDeviceRemoved, true
	case uevent.USBNone:
	}
	return "", false
}

// runPowerWatch sounds the charger and the battery warnings, and tells the
// device gate about sleeps and wake-ups. A machine without a system bus or without
// UPower gets one line in the log and no such sounds.
func (d *daemonRuntime) runPowerWatch(ctx context.Context) {
	if d.hardware.System == nil {
		return
	}
	bus, err := d.hardware.System()
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: no power sounds: %v\n", err)
		return
	}
	defer func() { _ = bus.Close() }()
	var tracker sound.PowerTracker
	err = bus.Watch(ctx, dbus.SystemEvents{
		Power: func(p dbus.Power) {
			for _, event := range tracker.Update(soundPower(p)) {
				d.soundSvc.Play(event)
			}
		},
		PowerUnavailable: func(err error) {
			_, _ = fmt.Fprintf(d.stderr, "kaikid: no power sounds: %v\n", err)
		},
		Sleep: d.deviceGate.Sleep,
		Resume: func() {
			d.deviceGate.Resume()
			// Timers stand still during a sleep, so the shell's desktop
			// clock would show the old minute for up to a minute more.
			d.publishEvent(protocol.TopicDesktop, "resumed", nil)
		},
	})
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: no more power sounds: %v\n", err)
		// Nobody is left to announce a wake-up: a sleep announced before
		// the bus went must not silence devices for good.
		d.deviceGate.Resume()
	}
}

// soundPower reads UPower's states the way the sounds need them.
func soundPower(p dbus.Power) sound.Power {
	out := sound.Power{
		OnBattery:   p.OnBattery,
		HasBattery:  p.BatteryPresent,
		Percent:     p.Percentage,
		Discharging: p.State == dbus.BatteryDischarging,
		// Waiting to charge is a battery on its charger too: a charge
		// limit holds it there.
		Charging: p.State == dbus.BatteryCharging || p.State == dbus.BatteryFull || p.State == dbus.BatteryPendingCharge,
	}
	switch p.Warning {
	case dbus.BatteryWarningLow:
		out.Warning = sound.PowerWarningLow
	case dbus.BatteryWarningCritical, dbus.BatteryWarningAction:
		out.Warning = sound.PowerWarningCritical
	case dbus.BatteryWarningUnknown, dbus.BatteryWarningNone:
	}
	return out
}
