package app

import (
	"context"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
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

// NewSessionNotifier is what kaikid shows reminders with.
func NewSessionNotifier(bus *dbus.Client, log io.Writer) calendar.Notifier {
	return &sessionNotifier{client: bus, log: log}
}

// SwitchTheme switches as kaikid does, without the daemon around it.
func SwitchTheme(ctx context.Context, themes *theme.Service, anims *anim.Service, target string, opts theme.ApplyOptions) (theme.ApplyReport, error) {
	d := newDaemonRuntime("", nil, io.Discard)
	d.themeSvc, d.animSvc = themes, anims
	rep, animSync, err := d.applyTheme(ctx, target, opts)
	if err != nil {
		return rep, err
	}
	resolved, err := themes.Load(rep.ThemeID)
	d.finishThemeAnimations(ctx, resolved, animSync)
	return rep, err
}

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

// AnnounceBrokenWithNotificationsOff is kaikid with the part off that finds a
// broken engine, and looks twice more after retry: the check itself runs once a minute, too late for a test.
func AnnounceBrokenWithNotificationsOff(bus *dbus.Client, broken syshealth.Broken, retry func()) (kept int) {
	d := newDaemonRuntime("", bus, io.Discard)
	d.parts.parts[feature.Notifications].set(false, nil)
	d.announceBroken([]syshealth.Broken{broken})
	retry()
	d.sendUnsent()
	d.sendUnsent()
	d.soundSvc.Wait()
	return len(d.notifySvc.State().History)
}

// FormatAnimApply is the text `kaiki anim apply` prints.
func FormatAnimApply(w io.Writer, rep anim.ApplyReport) { formatAnimApply(w, rep) }
