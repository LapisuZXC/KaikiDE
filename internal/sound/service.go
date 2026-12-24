package sound

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	// eventGap is how soon one event may sound again: a held volume key
	// repeats faster than a tick can be told apart.
	eventGap = 80 * time.Millisecond
	// maxPlayers bounds the players alive at once. A request over the limit
	// is dropped, not queued: a late sound is worse than a missing one.
	maxPlayers = 4
	// playTimeout stops a sound that will not end (a long file, a stuck
	// player).
	playTimeout = 15 * time.Second
)

// Outcome says what a request to play did.
type Outcome string

// The outcomes of a play request.
const (
	Played       Outcome = "played"
	Off          Outcome = "off"           // the master switch is off
	Disabled     Outcome = "disabled"      // this event is off, by the user or the theme
	Quiet        Outcome = "dnd"           // Do Not Disturb
	RateLimited  Outcome = "rate-limited"  // the same event sounded a moment ago
	Busy         Outcome = "busy"          // too many sounds are playing
	NoFile       Outcome = "no-file"       // no theme has the sound
	UnknownEvent Outcome = "unknown-event" // not an event id
)

// Player plays one file and returns when it has ended. volume is 0 to 100.
type Player interface {
	Play(ctx context.Context, file string, volume int) error
}

// Deps are the service's ports.
type Deps struct {
	Player   Player
	Resolver Resolver
	// DND reports Do Not Disturb; nil means it is never on.
	DND func() bool
	// Now is the clock for the rate limit; nil means time.Now.
	Now func() time.Time
	// Log receives one line per problem; nil discards them.
	Log io.Writer
}

// Service plays event sounds for kaikid.
type Service struct {
	deps Deps

	mu       sync.Mutex
	settings Settings
	last     map[string]time.Time
	active   int
	warned   map[string]bool
	players  sync.WaitGroup
}

// NewService returns a service with the default settings.
func NewService(deps Deps) *Service {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Log == nil {
		deps.Log = io.Discard
	}
	return &Service{deps: deps, settings: DefaultSettings(), last: map[string]time.Time{}, warned: map[string]bool{}}
}

// SetSettings replaces the settings, after the files changed.
func (s *Service) SetSettings(settings Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = settings
	// A corrected path deserves a fresh warning if it is wrong again.
	s.warned = map[string]bool{}
}

// Status describes the current setup.
func (s *Service) Status() Status {
	s.mu.Lock()
	settings := s.settings
	s.mu.Unlock()
	return s.deps.Resolver.Describe(settings)
}

// Play makes the event's sound, unless the user, Do Not Disturb or a rate
// limit says otherwise. It returns at once; the sound plays on its own.
func (s *Service) Play(event string) Outcome {
	e, ok := FindEvent(event)
	if !ok {
		return UnknownEvent
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if out, ok := s.gate(e); !ok {
		return out
	}
	s.warnMissing(e.ID)
	file, _, err := s.deps.Resolver.File(s.settings, e.ID)
	return s.start(e.ID, file, err, true)
}

// PlayInstead plays another sound, by theme name or absolute path, where the
// event's would play and under the same switches. When there is no such sound
// (a sandboxed app names a path only it can see) the event's own plays.
func (s *Service) PlayInstead(event, sound string) Outcome {
	e, ok := FindEvent(event)
	if !ok {
		return UnknownEvent
	}
	if out, done := s.playInstead(e, sound); done {
		return out
	}
	return s.Play(event)
}

func (s *Service) playInstead(e Event, sound string) (Outcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if out, ok := s.gate(e); !ok {
		return out, true
	}
	file, err := s.deps.Resolver.Named(s.settings, sound)
	if errors.Is(err, ErrNotFound) {
		return "", false
	}
	return s.start(sound, file, err, false), true
}

// Preview makes the event's sound for someone choosing settings: the master
// switch, the event's switch and Do Not Disturb do not apply, since the sound
// is what was asked for. The volume, a theme's .disabled marker and the rate
// limits do.
func (s *Service) Preview(event string) Outcome {
	e, ok := FindEvent(event)
	if !ok {
		return UnknownEvent
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	file, _, err := s.deps.Resolver.File(s.settings, e.ID)
	return s.start(e.ID, file, err, true)
}

// gate applies the switches and Do Not Disturb.
func (s *Service) gate(e Event) (Outcome, bool) {
	switch {
	case !s.settings.Config.Enabled:
		return Off, false
	case !s.settings.EventEnabled(e):
		return Disabled, false
	case !e.BreaksDND && s.deps.DND != nil && s.deps.DND():
		return Quiet, false
	}
	return "", true
}

// PlayNamed plays a sound that is not an event: an app rule's sound or its
// preview, by theme name or absolute path. Only the master switch and the
// player limit apply; the caller owns Do Not Disturb for it.
func (s *Service) PlayNamed(sound string) Outcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.settings.Config.Enabled {
		return Off
	}
	file, err := s.deps.Resolver.Named(s.settings, sound)
	return s.start(sound, file, err, false)
}

// start launches the player. limited applies the per-event gap.
func (s *Service) start(id, file string, err error, limited bool) Outcome {
	if err != nil {
		if errors.Is(err, ErrDisabled) {
			return Disabled
		}
		s.warnOnce("sound:"+id, fmt.Sprintf("kaikid: sound %q: %v", id, err))
		return NoFile
	}
	now := s.deps.Now()
	if limited && now.Sub(s.last[id]) < eventGap {
		return RateLimited
	}
	if s.active >= maxPlayers {
		return Busy
	}
	s.last[id] = now
	s.active++
	volume := s.settings.Config.Volume
	s.players.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), playTimeout)
		defer cancel()
		err := s.deps.Player.Play(ctx, file, volume)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.active--
		if err != nil {
			s.warnOnce("player", fmt.Sprintf("kaikid: sound: %v", err))
		}
	})
	return Played
}

// Wait returns when every sound that was started has ended.
func (s *Service) Wait() { s.players.Wait() }

func (s *Service) warnMissing(event string) {
	for _, path := range s.deps.Resolver.MissingOverrides(s.settings, event) {
		s.warnOnce("file:"+path, fmt.Sprintf("kaikid: sound %q: %s is missing; using the next source", event, path))
	}
}

// warnOnce logs a problem the first time: an event can fire many times a
// minute.
func (s *Service) warnOnce(key, line string) {
	if s.warned[key] {
		return
	}
	s.warned[key] = true
	_, _ = fmt.Fprintln(s.deps.Log, line)
}
