package lang

import (
	"context"
	"sync/atomic"
	"time"
)

const (
	// pollBlind is how often the sources are read while one of them cannot say
	// that it changed.
	pollBlind = 400 * time.Millisecond
	// pollSafe is how often they are read when both can: it only catches what no
	// event covers, such as fcitx5 starting.
	pollSafe = 10 * time.Second
	// settle is how long after an event they are read once more: an event can come
	// before what it announces can be read.
	settle = 300 * time.Millisecond
)

// Announcers tell Watch that a source changed. Each function calls changed for
// every change and returns when it cannot go on; a nil one announces nothing.
type Announcers struct {
	Layouts func(ctx context.Context, changed func()) error
	Methods func(ctx context.Context, changed func()) error
	// MethodsHeard reports whether fcitx5 has somewhere to announce a switch to.
	MethodsHeard func(ctx context.Context) bool
}

// Watch calls emit with the state now and after every change, until ctx ends
// (nil) or emit fails. It may repeat a state.
func (s *Service) Watch(ctx context.Context, from Announcers, emit func(State, error) error) error {
	wake := make(chan struct{}, 1)
	changed := func() { signal(wake) }
	layouts, methods := follow(ctx, from.Layouts, changed), follow(ctx, from.Methods, changed)
	timer := time.NewTimer(pollBlind)
	defer timer.Stop()
	announced := false
	for {
		st, err := s.State(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err := emit(st, err); err != nil {
			return err
		}
		if announced {
			timer.Reset(settle)
		} else {
			timer.Reset(from.rest(ctx, st, err == nil && layouts.Load(), methods.Load()))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-wake:
			announced = true
		case <-timer.C:
			announced = false
		}
	}
}

func signal(wake chan<- struct{}) {
	select {
	case wake <- struct{}{}:
	default: // a read is already due, and it will see this change too
	}
}

// rest is how long the sources may go unread when no event comes.
func (a Announcers) rest(ctx context.Context, st State, layouts, methods bool) time.Duration {
	heard := layouts
	if heard && st.Source == SourceFcitx {
		heard = methods && a.MethodsHeard != nil && a.MethodsHeard(ctx)
	}
	if heard {
		return pollSafe
	}
	return pollBlind
}

// follow runs an announcer; the result is true for as long as it runs.
func follow(ctx context.Context, announce func(context.Context, func()) error, changed func()) *atomic.Bool {
	var running atomic.Bool
	if announce == nil {
		return &running
	}
	running.Store(true)
	go func() {
		// Why it stopped does not matter: polling takes over either way.
		_ = announce(ctx, changed)
		running.Store(false)
		changed()
	}()
	return &running
}
