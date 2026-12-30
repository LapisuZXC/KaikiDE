package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// execSoundPlayer plays a file with PipeWire's pw-play, or paplay.
type execSoundPlayer struct{}

func (execSoundPlayer) Play(ctx context.Context, file string, volume int) error {
	argv, err := sound.PlayerCommand(exec.LookPath, file, volume)
	if err != nil {
		return err
	}
	if err := exec.CommandContext(ctx, argv[0], argv[1:]...).Run(); err != nil { //nolint:gosec // G204: a fixed player; file is a resolved sound path
		return fmt.Errorf("%s: %w", filepath.Base(argv[0]), err)
	}
	return nil
}

// notifySoundPlayer is the notification service's Player: its sounds go
// through the sound service, so the master switch, the volume and the
// player limit hold for them too.
type notifySoundPlayer struct {
	svc *sound.Service
}

func (p notifySoundPlayer) Play(name string)       { p.svc.PlayNamed(name) }
func (p notifySoundPlayer) PlayEvent(event string) { p.svc.Play(event) }
func (p notifySoundPlayer) PlaySender(sound, event string) {
	p.svc.PlayInstead(event, sound)
}

// newSoundService builds the sound service; Do Not Disturb is the
// notification service's. With notifications off nobody could switch it off, so
// it does not count then.
func (d *daemonRuntime) newSoundService() *sound.Service {
	return sound.NewService(sound.Deps{
		Player:   execSoundPlayer{},
		Resolver: soundResolver(),
		DND:      func() bool { return d.parts.isOn(feature.Notifications) && d.notifySvc.DND() },
		Log:      d.stderr,
	})
}

// reloadSoundSettings hands the files' settings to the service. What is
// broken is reported and keeps its default, so one typo does not undo the
// other settings.
func (d *daemonRuntime) reloadSoundSettings() {
	d.soundLoad.Lock()
	settings, err := loadSoundSettings()
	d.soundSvc.SetSettings(settings)
	d.soundLoad.Unlock()
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: sound settings: %v; using the defaults for what is broken\n", err)
	}
	problem := ""
	if err != nil {
		problem = err.Error()
	}
	d.soundNews.mu.Lock()
	d.soundNews.problem = problem
	d.soundNews.mu.Unlock()
	d.announceSoundStatus()
}

// changeSoundSettings writes one change and puts it in force. The watcher would
// pick the file up too; the reply should already show the new state.
func (d *daemonRuntime) changeSoundSettings(ch sound.Change) error {
	d.soundLoad.Lock()
	defer d.soundLoad.Unlock()
	settings, _, err := editSoundSettings(ch, false)
	if err != nil {
		return err
	}
	d.soundSvc.SetSettings(settings)
	return nil
}

// soundNews is what kaikid tells its clients about the sound settings beside
// the settings themselves.
type soundNews struct {
	mu sync.Mutex
	// problem is what was wrong with the files when they were last read.
	problem string
	// announced is the status last published, so that one change is
	// announced once.
	announced []byte
}

// soundStatus is the settings in force, with what was wrong in the files
// when they were last read.
func (d *daemonRuntime) soundStatus() sound.Status {
	st := d.soundSvc.Status()
	d.soundNews.mu.Lock()
	st.Problem = d.soundNews.problem
	d.soundNews.mu.Unlock()
	return st
}

// announceSoundStatus publishes the status when it differs from the last one
// published. A change made over RPC is read back a second time by the file
// watcher, and an open settings hub should hear of it once. The status is
// read and published under one lock, so of two announcements at the same
// moment the later status is the one published last.
func (d *daemonRuntime) announceSoundStatus() {
	d.soundNews.mu.Lock()
	defer d.soundNews.mu.Unlock()
	st := d.soundSvc.Status()
	st.Problem = d.soundNews.problem
	raw, err := json.Marshal(st)
	if err != nil || bytes.Equal(raw, d.soundNews.announced) {
		return
	}
	d.soundNews.announced = raw
	d.publishEvent(protocol.TopicSound, "updated", st)
}

// soundOnce reports whether the event has not sounded yet in this login
// session, and marks it. The mark lives in the runtime directory, which
// goes with the session: a restart of the shell or of kaikid finds it and
// stays quiet. Without a runtime directory there is nowhere to remember,
// and the event does not sound at all rather than on every restart.
func soundOnce(event string) bool {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return false
	}
	dir := filepath.Join(runtime, "kaiki")
	if err := os.MkdirAll(dir, 0o700); err != nil { //nolint:gosec // G703: the session's own runtime directory
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, "sound-once-"+event), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // G304: event is a known event id, checked by the caller
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// soundOutcomeOnce is the outcome of a once-per-session event that already
// sounded.
const soundOutcomeOnce = "already-played"

func (d *daemonRuntime) registerSoundHandlers() {
	d.srv.Handle(protocol.MethodSoundStatus, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return d.soundStatus(), nil
	})
	d.srv.Handle(protocol.MethodSoundSet, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var ch sound.Change
		if rpcErr := decodeRequiredParams(raw, &ch); rpcErr != nil {
			return nil, rpcErr
		}
		err := d.changeSoundSettings(ch)
		switch {
		case err == nil:
		case isBadSoundChange(err):
			return nil, invalidParams(err.Error())
		case errors.Is(err, errSoundSettingsBroken):
			// As the other settings writes answer for a file they will not
			// write over.
			return nil, &protocol.RPCError{Code: protocol.CodeValidationFailed, Message: err.Error()}
		default:
			return nil, mapDomainRPCError(err)
		}
		d.announceSoundStatus()
		return d.soundStatus(), nil
	})
	d.srv.Handle(protocol.MethodSoundPlay, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p soundPlayParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if _, ok := sound.FindEvent(p.Event); !ok {
			return nil, invalidParams(sound.ErrUnknownEvent.Error() + ": " + p.Event)
		}
		// A preview is not the event, so it neither asks about the once
		// mark nor takes it.
		if p.Preview {
			return soundPlayResult{Outcome: string(d.soundSvc.Preview(p.Event))}, nil
		}
		// The mark is taken even if the sound then stays silent (switched
		// off, Do Not Disturb): the moment has passed either way.
		if p.Once && !soundOnce(p.Event) {
			return soundPlayResult{Outcome: soundOutcomeOnce}, nil
		}
		return soundPlayResult{Outcome: string(d.soundSvc.Play(p.Event))}, nil
	})
}
