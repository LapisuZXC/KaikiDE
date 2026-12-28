package app

import (
	"io"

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

// SoundDesk is kaikid's hold on the sound settings, without the daemon around
// it: a test cannot make the settings watcher read at a given moment.
type SoundDesk struct{ d *daemonRuntime }

// NewSoundDesk reads the settings files once, as kaikid does when it starts.
func NewSoundDesk(sock string) SoundDesk {
	d := newDaemonRuntime(sock, nil, io.Discard)
	d.soundSvc = d.newSoundService()
	d.reloadSoundSettings()
	return SoundDesk{d}
}

// Reload is what the watcher does after a change of the files.
func (s SoundDesk) Reload() { s.d.reloadSoundSettings() }

// Change is what v1/sound.set does.
func (s SoundDesk) Change(ch sound.Change) error { return s.d.changeSoundSettings(ch) }

// Status is what v1/sound.status answers.
func (s SoundDesk) Status() sound.Status { return s.d.soundStatus() }
