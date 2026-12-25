package calendar

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// State and phase constants for the Pomodoro state machine.
const (
	PomoStatusIdle    = "idle"
	PomoStatusRunning = "running"
	PomoStatusPaused  = "paused"

	PomoPhaseFocus = "focus"
	PomoPhaseBreak = "break"

	defaultFocusMin = 25
	defaultBreakMin = 5
	minPresetMin    = 1
	maxPresetMin    = 180
)

// PomodoroStatus returns the current Pomodoro state with remaining time and day rollover computed.
func (s *Service) PomodoroStatus() (PomodoroState, error) {
	s.pomoMu.Lock()
	defer s.pomoMu.Unlock()
	return s.pomodoroStatusLocked(s.deps.Now())
}

func (s *Service) pomodoroStatusLocked(now time.Time) (PomodoroState, error) {
	today := now.Format("2006-01-02")
	st := PomodoroState{
		Status:       PomoStatusIdle,
		Phase:        PomoPhaseFocus,
		FocusMin:     defaultFocusMin,
		BreakMin:     defaultBreakMin,
		RemainingSec: defaultFocusMin * 60,
		Day:          today,
	}

	if err := s.readPomodoroFile(&st); err != nil {
		return PomodoroState{}, err
	}
	if err := validatePomodoroEnums(st); err != nil {
		return PomodoroState{}, err
	}
	if st.FocusMin < minPresetMin || st.FocusMin > maxPresetMin {
		st.FocusMin = defaultFocusMin
	}
	if st.BreakMin < minPresetMin || st.BreakMin > maxPresetMin {
		st.BreakMin = defaultBreakMin
	}
	if st.Day != today {
		st.Day = today
		st.SessionsToday = 0
	}
	if st.Status == PomoStatusRunning {
		rem := int(st.EndUnix - now.Unix())
		st.RemainingSec = max(0, rem)
	}
	return st, nil
}

func validatePomodoroEnums(st PomodoroState) error {
	switch st.Status {
	case PomoStatusIdle, PomoStatusRunning, PomoStatusPaused:
	default:
		return fmt.Errorf("%w: invalid pomodoro status %q", ErrInvalidState, st.Status)
	}
	switch st.Phase {
	case PomoPhaseFocus, PomoPhaseBreak:
	default:
		return fmt.Errorf("%w: invalid pomodoro phase %q", ErrInvalidState, st.Phase)
	}
	return nil
}

// PomodoroToggle starts, pauses, or resumes the Pomodoro timer.
func (s *Service) PomodoroToggle() (PomodoroState, error) {
	s.pomoMu.Lock()
	defer s.pomoMu.Unlock()

	now := s.deps.Now()
	st, err := s.pomodoroStatusLocked(now)
	if err != nil {
		return PomodoroState{}, err
	}
	nowUnix := now.Unix()
	if st.Status == PomoStatusRunning {
		pausePomodoro(&st, nowUnix)
	} else {
		if st.RemainingSec <= 0 {
			st.RemainingSec = phaseDurationSec(st)
		}
		st.Status = PomoStatusRunning
		st.EndUnix = nowUnix + int64(st.RemainingSec)
	}
	if err := s.savePomodoroFile(st); err != nil {
		return PomodoroState{}, err
	}
	return st, nil
}

// PomodoroPause stops the clock of a running timer and leaves any other as it is.
func (s *Service) PomodoroPause() (PomodoroState, error) {
	s.pomoMu.Lock()
	defer s.pomoMu.Unlock()

	now := s.deps.Now()
	st, err := s.pomodoroStatusLocked(now)
	if err != nil || st.Status != PomoStatusRunning {
		return st, err
	}
	pausePomodoro(&st, now.Unix())
	if err := s.savePomodoroFile(st); err != nil {
		return PomodoroState{}, err
	}
	return st, nil
}

func pausePomodoro(st *PomodoroState, nowUnix int64) {
	st.RemainingSec = max(1, int(st.EndUnix-nowUnix))
	st.Status = PomoStatusPaused
	st.EndUnix = 0
}

// PomodoroReset resets the timer to idle at the start of a focus phase.
func (s *Service) PomodoroReset() (PomodoroState, error) {
	s.pomoMu.Lock()
	defer s.pomoMu.Unlock()

	st, err := s.pomodoroStatusLocked(s.deps.Now())
	if err != nil {
		return PomodoroState{}, err
	}
	st.Status = PomoStatusIdle
	st.Phase = PomoPhaseFocus
	st.RemainingSec = st.FocusMin * 60
	st.EndUnix = 0
	if err := s.savePomodoroFile(st); err != nil {
		return PomodoroState{}, err
	}
	return st, nil
}

// PomodoroSkip switches phase (focus <-> break) and sets the timer to idle.
func (s *Service) PomodoroSkip() (PomodoroState, error) {
	s.pomoMu.Lock()
	defer s.pomoMu.Unlock()

	st, err := s.pomodoroStatusLocked(s.deps.Now())
	if err != nil {
		return PomodoroState{}, err
	}
	if st.Phase == PomoPhaseFocus {
		st.Phase = PomoPhaseBreak
		st.RemainingSec = st.BreakMin * 60
	} else {
		st.Phase = PomoPhaseFocus
		st.RemainingSec = st.FocusMin * 60
	}
	st.Status = PomoStatusIdle
	st.EndUnix = 0
	if err := s.savePomodoroFile(st); err != nil {
		return PomodoroState{}, err
	}
	return st, nil
}

// PomodoroSetPreset configures focus/break durations (1..180 min) and resets the timer to idle.
func (s *Service) PomodoroSetPreset(focusMin, breakMin int) (PomodoroState, error) {
	return s.PomodoroPatchPreset(PresetPatch{FocusMin: &focusMin, BreakMin: &breakMin})
}

// PresetPatch changes the interval lengths; a nil length stays as it is.
type PresetPatch struct {
	FocusMin *int
	BreakMin *int
	// KeepTimer leaves an interval that is running or paused alone, so the
	// new lengths start with the next one. Without it the timer goes back to
	// idle at the start of a focus interval, as choosing a preset does.
	KeepTimer bool
}

func (p PresetPatch) check() error {
	if p.FocusMin == nil && p.BreakMin == nil {
		return fmt.Errorf("%w: neither focus nor break minutes given", ErrInvalidPreset)
	}
	for _, v := range []*int{p.FocusMin, p.BreakMin} {
		if v != nil && (*v < minPresetMin || *v > maxPresetMin) {
			return fmt.Errorf("%w: %d must be in %d..%d", ErrInvalidPreset, *v, minPresetMin, maxPresetMin)
		}
	}
	return nil
}

// PomodoroPatchPreset changes the focus and break durations (1..180 min).
func (s *Service) PomodoroPatchPreset(p PresetPatch) (PomodoroState, error) {
	if err := p.check(); err != nil {
		return PomodoroState{}, err
	}
	s.pomoMu.Lock()
	defer s.pomoMu.Unlock()

	st, err := s.pomodoroStatusLocked(s.deps.Now())
	if err != nil {
		return PomodoroState{}, err
	}
	if p.FocusMin != nil {
		st.FocusMin = *p.FocusMin
	}
	if p.BreakMin != nil {
		st.BreakMin = *p.BreakMin
	}
	switch {
	case !p.KeepTimer:
		st.Status = PomoStatusIdle
		st.Phase = PomoPhaseFocus
		st.RemainingSec = st.FocusMin * 60
		st.EndUnix = 0
	case st.Status == PomoStatusIdle:
		// An idle timer shows a whole interval, which just changed length.
		st.RemainingSec = phaseDurationSec(st)
	}
	if err := s.savePomodoroFile(st); err != nil {
		return PomodoroState{}, err
	}
	return st, nil
}

// PomodoroTick checks whether the active timer expired and transitions to the next phase if needed.
func (s *Service) PomodoroTick() (PomodoroState, *PomodoroTransition, error) {
	s.pomoMu.Lock()
	defer s.pomoMu.Unlock()

	now := s.deps.Now()
	st, err := s.pomodoroStatusLocked(now)
	if err != nil {
		return PomodoroState{}, nil, err
	}
	if st.Status != PomoStatusRunning || now.Unix() < st.EndUnix {
		return st, nil, nil
	}

	var tr PomodoroTransition
	if st.Phase == PomoPhaseFocus {
		st.SessionsToday++
		st.Phase = PomoPhaseBreak
		st.RemainingSec = st.BreakMin * 60
		tr = PomodoroTransition{
			FromPhase:     PomoPhaseFocus,
			ToPhase:       PomoPhaseBreak,
			SessionsToday: st.SessionsToday,
			Summary:       fmt.Sprintf("Pomodoro focus complete (#%d today)", st.SessionsToday),
			Body:          fmt.Sprintf("Break time — %d min", st.BreakMin),
		}
	} else {
		st.Phase = PomoPhaseFocus
		st.RemainingSec = st.FocusMin * 60
		tr = PomodoroTransition{
			FromPhase:     PomoPhaseBreak,
			ToPhase:       PomoPhaseFocus,
			SessionsToday: st.SessionsToday,
			Summary:       "Pomodoro break finished",
			Body:          fmt.Sprintf("Ready for next focus session (%d min)", st.FocusMin),
		}
	}
	st.Status = PomoStatusIdle
	st.EndUnix = 0
	if err := s.savePomodoroFile(st); err != nil {
		return PomodoroState{}, nil, err
	}
	return st, &tr, nil
}

// FormatPomodoroWaybar formats a Waybar JSON payload for the current Pomodoro state.
func FormatPomodoroWaybar(st PomodoroState) WaybarView {
	if st.Status == PomoStatusIdle {
		return WaybarView{
			Text:    "",
			Class:   PomoStatusIdle,
			Tooltip: fmt.Sprintf("Pomodoro idle (%d/%d min · %d today)", st.FocusMin, st.BreakMin, st.SessionsToday),
		}
	}
	rem := max(0, st.RemainingSec)
	mm, ss := rem/60, rem%60
	icon := "󱎫"
	if st.Phase == PomoPhaseBreak {
		icon = "󰅶"
	}
	total := phaseDurationSec(st)
	pct := 0
	if total > 0 {
		pct = min(100, max(0, ((total-rem)*100)/total))
	}
	cls := st.Phase
	tip := fmt.Sprintf("Pomodoro %s (%02d:%02d · %d today)", st.Phase, mm, ss, st.SessionsToday)
	if st.Status == PomoStatusPaused {
		cls = PomoStatusPaused
		tip = fmt.Sprintf("Pomodoro paused (%02d:%02d · %d today)", mm, ss, st.SessionsToday)
	}
	return WaybarView{
		Text:       fmt.Sprintf("%s %02d:%02d", icon, mm, ss),
		Alt:        st.Phase,
		Tooltip:    tip,
		Class:      cls,
		Percentage: pct,
	}
}

func phaseDurationSec(st PomodoroState) int {
	if st.Phase == PomoPhaseBreak {
		return st.BreakMin * 60
	}
	return st.FocusMin * 60
}

func (s *Service) readPomodoroFile(dst *PomodoroState) error {
	path := s.pomodoroStatePath()
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read pomodoro state: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return fmt.Errorf("%w: %s must contain a JSON object", ErrInvalidState, path)
	}
	if err := json.Unmarshal(trimmed, dst); err != nil {
		return fmt.Errorf("%w: parse %s: %w", ErrInvalidState, path, err)
	}
	return nil
}

func (s *Service) savePomodoroFile(st PomodoroState) error {
	path := s.pomodoroStatePath()
	if path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal pomodoro state: %w", err)
	}
	return s.write(path, append(raw, '\n'))
}
