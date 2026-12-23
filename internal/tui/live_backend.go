package tui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const (
	rpcDialTimeout = 1500 * time.Millisecond
	rpcCallTimeout = 5 * time.Second
)

// LiveDeps configures the production TUI backend with kaiki.sock and local fallback services.
type LiveDeps struct {
	SocketPath string
	Menu       *menu.Service
	Theme      *theme.Service
	Calendar   *calendar.Service
}

// LiveBackend implements Backend over $XDG_RUNTIME_DIR/kaiki.sock with local fallback.
type LiveBackend struct {
	deps LiveDeps
}

// NewLiveBackend creates a production TUI Backend adapter.
func NewLiveBackend(deps LiveDeps) *LiveBackend {
	return &LiveBackend{deps: deps}
}

// CurrentTheme returns the resolved active theme (via kaiki.sock or locally).
func (b *LiveBackend) CurrentTheme(ctx context.Context) (theme.ResolvedTheme, error) {
	var resolved theme.ResolvedTheme
	if used, err := b.rpcCall(ctx, protocol.MethodThemeCurrent, nil, &resolved); used {
		return resolved, err
	}
	if b.deps.Theme == nil {
		return theme.ResolvedTheme{}, fmt.Errorf("%w: theme service unavailable", ErrNoBackend)
	}
	id, err := b.deps.Theme.CurrentID()
	if err != nil {
		return theme.ResolvedTheme{}, err
	}
	return b.deps.Theme.Load(id)
}

// ListThemes returns available themes (via kaiki.sock or locally).
func (b *LiveBackend) ListThemes(ctx context.Context) ([]theme.Summary, error) {
	var list []theme.Summary
	if used, err := b.rpcCall(ctx, protocol.MethodThemeList, nil, &list); used {
		return list, err
	}
	if b.deps.Theme == nil {
		return nil, fmt.Errorf("%w: theme service unavailable", ErrNoBackend)
	}
	return b.deps.Theme.List()
}

// SwitchTheme applies the selected theme (via kaiki.sock or locally).
func (b *LiveBackend) SwitchTheme(ctx context.Context, id string) error {
	params := struct {
		Target string `json:"target"`
	}{Target: id}
	if used, err := b.rpcCall(ctx, protocol.MethodThemeSwitch, params, nil); used {
		return err
	}
	if b.deps.Theme == nil {
		return fmt.Errorf("%w: theme service unavailable", ErrNoBackend)
	}
	_, err := b.deps.Theme.Apply(ctx, id, theme.ApplyOptions{})
	return err
}

// CalendarDay loads daily tasks and time blocks (via kaiki.sock or local calendar.Service).
func (b *LiveBackend) CalendarDay(ctx context.Context, day string) ([]calendar.DayItem, error) {
	var res struct {
		Day   string             `json:"day"`
		Items []calendar.DayItem `json:"items"`
	}
	params := struct {
		Day string `json:"day"`
	}{Day: day}
	if used, err := b.rpcCall(ctx, protocol.MethodCalendarDay, params, &res); used {
		return res.Items, err
	}
	if b.deps.Calendar == nil {
		return nil, fmt.Errorf("%w: calendar service unavailable", ErrNoBackend)
	}
	return b.deps.Calendar.LoadDayItems(day)
}

// CalendarAdd appends a task or time block to a daily note.
func (b *LiveBackend) CalendarAdd(ctx context.Context, day, title, timeRange string) (calendar.DayItem, error) {
	var item calendar.DayItem
	params := struct {
		Day   string `json:"day"`
		Title string `json:"title"`
		Time  string `json:"time,omitempty"`
	}{Day: day, Title: title, Time: timeRange}
	if used, err := b.rpcCall(ctx, protocol.MethodCalendarAdd, params, &item); used {
		return item, err
	}
	if b.deps.Calendar == nil {
		return calendar.DayItem{}, fmt.Errorf("%w: calendar service unavailable", ErrNoBackend)
	}
	return b.deps.Calendar.AddItem(day, title, timeRange)
}

type calendarLineParams struct {
	Day     string `json:"day"`
	LineIdx int    `json:"line_idx"`
	Line    string `json:"line,omitempty"`
}

func seenLineParams(day string, seen calendar.DayItem) calendarLineParams {
	return calendarLineParams{Day: day, LineIdx: seen.LineIdx, Line: seen.Line}
}

// CalendarToggle toggles completion of a task as it was shown; a note that
// holds something else on its line by now is left alone.
func (b *LiveBackend) CalendarToggle(ctx context.Context, day string, seen calendar.DayItem) (calendar.DayItem, error) {
	var item calendar.DayItem
	params := seenLineParams(day, seen)
	if used, err := b.rpcCall(ctx, protocol.MethodCalendarToggle, params, &item); used {
		return item, err
	}
	if b.deps.Calendar == nil {
		return calendar.DayItem{}, fmt.Errorf("%w: calendar service unavailable", ErrNoBackend)
	}
	return b.deps.Calendar.ToggleItem(day, seen.LineIdx, seen.Line)
}

// CalendarDelete deletes a task as it was shown, guarded as CalendarToggle is.
func (b *LiveBackend) CalendarDelete(ctx context.Context, day string, seen calendar.DayItem) error {
	params := seenLineParams(day, seen)
	if used, err := b.rpcCall(ctx, protocol.MethodCalendarDelete, params, nil); used {
		return err
	}
	if b.deps.Calendar == nil {
		return fmt.Errorf("%w: calendar service unavailable", ErrNoBackend)
	}
	return b.deps.Calendar.DeleteItem(day, seen.LineIdx, seen.Line)
}

// PomodoroStatus returns the current Pomodoro timer state.
func (b *LiveBackend) PomodoroStatus(ctx context.Context) (calendar.PomodoroState, error) {
	return b.pomoRPCOrLocal(ctx, protocol.MethodPomodoroStatus, nil, func(s *calendar.Service) (calendar.PomodoroState, error) {
		return s.PomodoroStatus()
	})
}

// PomodoroToggle starts or pauses the Pomodoro timer.
func (b *LiveBackend) PomodoroToggle(ctx context.Context) (calendar.PomodoroState, error) {
	return b.pomoRPCOrLocal(ctx, protocol.MethodPomodoroToggle, nil, func(s *calendar.Service) (calendar.PomodoroState, error) {
		return s.PomodoroToggle()
	})
}

// PomodoroReset resets the Pomodoro timer.
func (b *LiveBackend) PomodoroReset(ctx context.Context) (calendar.PomodoroState, error) {
	return b.pomoRPCOrLocal(ctx, protocol.MethodPomodoroReset, nil, func(s *calendar.Service) (calendar.PomodoroState, error) {
		return s.PomodoroReset()
	})
}

// PomodoroSkip skips the current Pomodoro phase.
func (b *LiveBackend) PomodoroSkip(ctx context.Context) (calendar.PomodoroState, error) {
	return b.pomoRPCOrLocal(ctx, protocol.MethodPomodoroSkip, nil, func(s *calendar.Service) (calendar.PomodoroState, error) {
		return s.PomodoroSkip()
	})
}

// PomodoroSetPreset sets focus and break durations.
func (b *LiveBackend) PomodoroSetPreset(ctx context.Context, focusMin, breakMin int) (calendar.PomodoroState, error) {
	params := struct {
		FocusMin int `json:"focus_min"`
		BreakMin int `json:"break_min"`
	}{FocusMin: focusMin, BreakMin: breakMin}
	return b.pomoRPCOrLocal(ctx, protocol.MethodPomodoroPreset, params, func(s *calendar.Service) (calendar.PomodoroState, error) {
		return s.PomodoroSetPreset(focusMin, breakMin)
	})
}

// Subscribe opens a live subscription to kaiki.sock events, returning nil without error if daemon is unavailable.
func (b *LiveBackend) Subscribe(ctx context.Context) (<-chan protocol.Event, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, func() {}, err
	}
	if b.deps.SocketPath == "" {
		return nil, func() {}, nil
	}
	dialCtx, cancelDial := context.WithTimeout(ctx, rpcDialTimeout)
	defer cancelDial()
	client, err := ipc.Dial(dialCtx, b.deps.SocketPath)
	if err != nil {
		if ctx.Err() != nil {
			return nil, func() {}, ctx.Err()
		}
		return nil, func() {}, nil
	}
	topics := []protocol.Topic{protocol.TopicTheme, protocol.TopicCalendar, protocol.TopicPomodoro}
	sub, err := client.Subscribe(dialCtx, topics)
	if err != nil {
		_ = client.Close()
		return nil, func() {}, nil
	}

	subCtx, cancelSub := context.WithCancel(ctx)
	ch := make(chan protocol.Event, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(ch)
		defer func() { _ = client.Close() }()
		for {
			ev, nextErr := sub.Next(subCtx)
			if nextErr != nil {
				return
			}
			select {
			case ch <- ev:
			case <-subCtx.Done():
				return
			}
		}
	}()

	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			cancelSub()
			_ = client.Close()
			<-done
		})
	}
	return ch, stop, nil
}

func (b *LiveBackend) pomoRPCOrLocal(ctx context.Context, method string, params any, localFn func(*calendar.Service) (calendar.PomodoroState, error)) (calendar.PomodoroState, error) {
	var st calendar.PomodoroState
	if used, err := b.rpcCall(ctx, method, params, &st); used {
		return st, err
	}
	if b.deps.Calendar == nil {
		return calendar.PomodoroState{}, fmt.Errorf("%w: calendar service unavailable", ErrNoBackend)
	}
	return localFn(b.deps.Calendar)
}

func (b *LiveBackend) rpcCall(ctx context.Context, method string, params, dst any) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if b.deps.SocketPath == "" {
		return false, nil
	}
	dialCtx, cancelDial := context.WithTimeout(ctx, rpcDialTimeout)
	client, err := ipc.Dial(dialCtx, b.deps.SocketPath)
	cancelDial()
	if err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		return false, nil
	}
	defer func() { _ = client.Close() }()

	callCtx, cancelCall := context.WithTimeout(ctx, rpcCallTimeout)
	defer cancelCall()
	return true, client.Call(callCtx, method, params, dst)
}
