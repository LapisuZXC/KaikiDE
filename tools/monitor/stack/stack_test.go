package stack_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/tools/monitor/stack"
)

const (
	liveUnit  = "kaikid.service"
	installed = "/usr/bin/kaikid"
	dropInRel = "systemd/user/kaikid.service.d/zz-kaiki-monitor.conf"
)

var errFake = errors.New("fake failure")

// fakeSystemd runs the live unit with whatever its drop-in names.
type fakeSystemd struct {
	dropIn   string
	live     string
	units    []string
	calls    []string
	failStop string
}

func (f *fakeSystemd) Active(_ context.Context, unit string) bool {
	return unit == liveUnit && f.live != "" || slices.Contains(f.units, unit)
}

func (f *fakeSystemd) Start(ctx context.Context, s stack.Service) error {
	f.calls = append(f.calls, "start "+s.Name)
	f.units = append(f.units, s.Name)
	return ctx.Err()
}

func (f *fakeSystemd) Stop(ctx context.Context, unit string) error {
	f.calls = append(f.calls, "stop "+unit)
	if unit == f.failStop {
		return errFake
	}
	f.units = slices.DeleteFunc(f.units, func(u string) bool { return u == unit })
	return ctx.Err()
}

func (f *fakeSystemd) Restart(ctx context.Context, unit string) error {
	f.calls = append(f.calls, "restart "+unit)
	f.live = installed
	if raw, err := os.ReadFile(f.dropIn); err == nil {
		for line := range strings.Lines(string(raw)) {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), `ExecStart="`); ok {
				f.live = strings.TrimSuffix(v, `"`)
			}
		}
	}
	return ctx.Err()
}

func (f *fakeSystemd) Executable(context.Context, string) string { return f.live }

func newStack(t *testing.T) (*stack.Stack, *fakeSystemd) {
	t.Helper()
	runtime := t.TempDir()
	sys := &fakeSystemd{dropIn: filepath.Join(runtime, dropInRel), live: installed}
	yes := func(context.Context) bool { return true }
	program := func(name string) stack.Program {
		return stack.Program{Name: name, Address: name + ":1", Ready: yes, Prepare: func(context.Context) (stack.Service, error) {
			return stack.Service{Name: "kaiki-monitor-" + name}, nil
		}}
	}
	return stack.New(stack.Deps{
		Systemd: sys, Cache: t.TempDir(), Runtime: runtime, LiveUnit: liveUnit, Log: io.Discard,
		Programs:  []stack.Program{program("tempo"), program("grafana")},
		Build:     func(context.Context) error { return nil },
		CheckLive: func(context.Context, string) error { return nil },
		Answers:   yes, PortTaken: func(context.Context, string) bool { return false },
		FreeMemoryMB: func() int { return 8000 }, Poll: time.Millisecond, Patience: 20 * time.Millisecond,
	}), sys
}

func wantOff(t *testing.T, s *stack.Stack, sys *fakeSystemd) {
	t.Helper()
	if sys.live != installed || len(sys.units) > 0 || s.Mode(t.Context()) != stack.Off {
		t.Errorf("live kaikid %s, units %v, mode %q; want the installed one and nothing else", sys.live, sys.units, s.Mode(t.Context()))
	}
	if _, err := os.Stat(sys.dropIn); err == nil {
		t.Error("the drop-in is still there")
	}
}

func TestUpAndDownSwitchTheLiveKaikidLastAndFirst(t *testing.T) {
	t.Parallel()
	s, sys := newStack(t)
	if err := s.Up(t.Context(), stack.Live); err != nil {
		t.Fatal(err)
	}
	if s.Mode(t.Context()) != stack.Live || sys.live != filepath.Join(s.Cache, "kaikid") || len(s.Running(t.Context())) != 2 {
		t.Errorf("mode %q, live %s, running %v", s.Mode(t.Context()), sys.live, s.Running(t.Context()))
	}
	if err := s.Down(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantOff(t, s, sys)
	want := []string{
		"start kaiki-monitor-tempo", "start kaiki-monitor-grafana", "restart kaikid.service",
		"restart kaikid.service", "stop kaiki-monitor-grafana", "stop kaiki-monitor-tempo",
	}
	if !slices.Equal(sys.calls, want) {
		t.Errorf("calls = %q, want %q", sys.calls, want)
	}
}

func TestAFailedStartLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	never := func(context.Context) bool { return false }
	for name, tc := range map[string]struct {
		breakIt  func(*stack.Stack)
		restarts int // of the desktop's kaikid
	}{
		"a download fails": {func(s *stack.Stack) {
			s.Programs[1].Prepare = func(context.Context) (stack.Service, error) { return stack.Service{}, errFake }
		}, 0},
		"a program never answers":            {func(s *stack.Stack) { s.Programs[1].Ready = never }, 0},
		"the build fails":                    {func(s *stack.Stack) { s.Build = func(context.Context) error { return errFake } }, 0},
		"the checkout is older":              {func(s *stack.Stack) { s.CheckLive = func(context.Context, string) error { return errFake } }, 0},
		"the monitored kaikid never answers": {func(s *stack.Stack) { s.Answers = never }, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, sys := newStack(t)
			tc.breakIt(s)
			if err := s.Up(t.Context(), stack.Live); err == nil {
				t.Error("Up succeeded")
			}
			wantOff(t, s, sys)
			restarts := 0
			for _, c := range sys.calls {
				if strings.HasPrefix(c, "restart") {
					restarts++
				}
			}
			if restarts != tc.restarts {
				t.Errorf("kaikid restarted %d times, want %d", restarts, tc.restarts)
			}
		})
	}
}

func TestAnInterruptIsCleanedUp(t *testing.T) {
	t.Parallel()
	s, sys := newStack(t)
	ctx, interrupt := context.WithCancel(t.Context())
	s.Answers = func(context.Context) bool { interrupt(); return false }
	if err := s.Up(ctx, stack.Live); !errors.Is(err, context.Canceled) {
		t.Errorf("Up = %v, want canceled", err)
	}
	wantOff(t, s, sys)
}

func TestDownFinishesAHalfDoneSwitch(t *testing.T) {
	t.Parallel()
	s, sys := newStack(t)
	// The drop-in is gone already, but kaikid was not restarted since.
	sys.live = filepath.Join(s.Cache, "kaikid")
	if err := s.Down(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantOff(t, s, sys)
}

func TestDownGoesOnAfterAFailure(t *testing.T) {
	t.Parallel()
	s, sys := newStack(t)
	if err := s.Up(t.Context(), stack.Live); err != nil {
		t.Fatal(err)
	}
	sys.failStop = "kaiki-monitor-tempo"
	if err := s.Down(t.Context()); !errors.Is(err, errFake) {
		t.Errorf("Down = %v, want the failure", err)
	}
	if sys.live != installed || !slices.Equal(sys.units, []string{"kaiki-monitor-tempo"}) {
		t.Errorf("live %s, units %v; want all but Tempo stopped", sys.live, sys.units)
	}
}

func TestARefusalLeavesWhatRunsAlone(t *testing.T) {
	t.Parallel()
	s, sys := newStack(t)
	if err := s.Up(t.Context(), stack.Sandbox); err != nil {
		t.Fatal(err)
	}
	before := len(sys.calls)
	if err := s.Up(t.Context(), stack.Live); err == nil {
		t.Error("Up monitors a second kaikid")
	}
	if len(sys.calls) != before || s.Mode(t.Context()) != stack.Sandbox || sys.live != installed {
		t.Errorf("the refusal did %q, mode %q", sys.calls[before:], s.Mode(t.Context()))
	}
	older, untouched := newStack(t)
	older.CheckLive = func(context.Context, string) error { return errFake }
	if err := older.Up(t.Context(), stack.Live); !errors.Is(err, errFake) || len(untouched.calls) > 0 {
		t.Errorf("Up from an older checkout = %v, calls %q", err, untouched.calls)
	}
	taken, other := newStack(t)
	taken.PortTaken = func(context.Context, string) bool { return true }
	if err := taken.Up(t.Context(), stack.Live); err == nil || len(other.calls) > 0 {
		t.Errorf("Up on a taken port = %v, calls %q", err, other.calls)
	}
}

func TestTheDropInSurvivesOddPaths(t *testing.T) {
	t.Parallel()
	s, sys := newStack(t)
	s.Cache = filepath.Join(t.TempDir(), `a b%c"d`)
	_ = s.StartKaikid(t.Context(), stack.Live, "")
	raw, _ := os.ReadFile(sys.dropIn)
	if !strings.Contains(string(raw), `a b%%c\"d/kaikid"`) {
		t.Errorf("drop-in = %s", raw)
	}
}

func TestStoppedNamesWhatDiedBesideTheOthers(t *testing.T) {
	t.Parallel()
	s, sys := newStack(t)
	if got := s.Stopped(t.Context()); len(got) != 0 {
		t.Errorf("Stopped with everything off = %v, want nothing", got)
	}
	if err := s.Up(t.Context(), stack.Live); err != nil {
		t.Fatal(err)
	}
	if err := sys.Stop(t.Context(), "kaiki-monitor-tempo"); err != nil {
		t.Fatal(err)
	}
	if got := s.Stopped(t.Context()); !slices.Equal(got, []string{"tempo"}) {
		t.Errorf("Stopped = %v, want tempo", got)
	}
}
