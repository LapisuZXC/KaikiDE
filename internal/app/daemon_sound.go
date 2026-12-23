package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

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

// newSoundService builds the sound service; Do Not Disturb is the
// notification service's.
func (d *daemonRuntime) newSoundService() *sound.Service {
	return sound.NewService(sound.Deps{
		Player:   execSoundPlayer{},
		Resolver: soundResolver(),
		DND:      func() bool { return d.notifySvc.DND() },
		Log:      d.stderr,
	})
}

// reloadSoundSettings hands the files' settings to the service. What is
// broken is reported and keeps its default, so one typo does not undo the
// other settings.
func (d *daemonRuntime) reloadSoundSettings() {
	settings, err := loadSoundSettings()
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: sound settings: %v; using the defaults for what is broken\n", err)
	}
	d.soundSvc.SetSettings(settings)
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
		return d.soundSvc.Status(), nil
	})
	d.srv.Handle(protocol.MethodSoundSet, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var ch sound.Change
		if rpcErr := decodeRequiredParams(raw, &ch); rpcErr != nil {
			return nil, rpcErr
		}
		settings, _, err := editSoundSettings(ch, false)
		if err != nil {
			if isBadSoundChange(err) {
				return nil, invalidParams(err.Error())
			}
			return nil, mapDomainRPCError(err)
		}
		// The watcher would pick the file up too; the reply should already
		// show the new state.
		d.soundSvc.SetSettings(settings)
		return d.soundSvc.Status(), nil
	})
	d.srv.Handle(protocol.MethodSoundPlay, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p soundPlayParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if _, ok := sound.FindEvent(p.Event); !ok {
			return nil, invalidParams(sound.ErrUnknownEvent.Error() + ": " + p.Event)
		}
		// The mark is taken even if the sound then stays silent (switched
		// off, Do Not Disturb): the moment has passed either way.
		if p.Once && !soundOnce(p.Event) {
			return soundPlayResult{Outcome: soundOutcomeOnce}, nil
		}
		return soundPlayResult{Outcome: string(d.soundSvc.Play(p.Event))}, nil
	})
}
