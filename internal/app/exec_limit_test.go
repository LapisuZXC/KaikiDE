package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func TestLimitedRunner(t *testing.T) {
	t.Parallel()
	const long = 30 * time.Second
	for name, c := range map[string]struct {
		limit   time.Duration
		script  string
		out     string
		stopped bool
	}{
		"a program that ends":              {long, "echo done", "done\n", false},
		"a program that hangs":             {100 * time.Millisecond, "echo first; exec sleep 5", "first\n", true},
		"a hanging child keeps the output": {100 * time.Millisecond, "echo first; sleep 5; echo last", "first\n", true},
		"a child left in the background":   {long, "sleep 5 & echo done", "done\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start := time.Now()
			out, _, err := app.RunLimited(context.Background(), c.limit, 100*time.Millisecond, "sh", "-c", c.script)
			if took := time.Since(start); took > 4*time.Second {
				t.Errorf("took %s", took)
			}
			if out != c.out {
				t.Errorf("output %q, want %q", out, c.out)
			}
			if c.stopped != errors.Is(err, context.DeadlineExceeded) || !c.stopped && err != nil {
				t.Errorf("err = %v, want stopped = %v", err, c.stopped)
			}
			if c.stopped && !strings.Contains(err.Error(), "sh did not finish in 100ms") {
				t.Errorf("err = %v does not say what was stopped", err)
			}
		})
	}
}

func TestLimitedRunnerReportsAFailedProgram(t *testing.T) {
	t.Parallel()
	_, errOut, err := app.RunLimited(context.Background(), 30*time.Second, time.Second, "sh", "-c", "echo no >&2; exit 3")
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errOut != "no\n" {
		t.Errorf("Run = (%q, %v), want the program's own failure", errOut, err)
	}
}
