package app

import (
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// IncomingFromRequest exposes the D-Bus request mapping to the tests: the
// session bus it normally arrives on is not available to them.
func IncomingFromRequest(req dbus.NotifyRequest) notify.Incoming {
	return incomingFromRequest(req)
}

// SoundPower exposes the mapping from UPower's states to the sound
// tracker's reading.
func SoundPower(p dbus.Power) sound.Power {
	return soundPower(p)
}

// UISettingsSections are the section names `kaiki ui settings` accepts.
func UISettingsSections() []string { return uiSettingsSectionIDs() }
