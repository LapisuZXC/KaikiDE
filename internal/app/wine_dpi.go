package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/wine"
)

const (
	wineDPIAttempts = 5
	wineDPIRetry    = 2 * time.Second
)

var errNoMonitor = errors.New("no monitor")

// matchWineDPI follows the focused monitor: Wine has one DPI for all of them.
func matchWineDPI(ctx context.Context, svc *wine.Service, hypr *hypripc.Client) (bool, error) {
	mons, err := hypr.Monitors(ctx)
	if err != nil {
		return false, err
	}
	if len(mons) == 0 {
		return false, errNoMonitor
	}
	scale := mons[0].Scale
	for _, m := range mons {
		if m.Focused {
			scale = m.Scale
		}
	}
	return svc.MatchDPI(ctx, scale)
}

// runWineDPI matches the DPI once per login. install.sh cannot: it often runs on
// a TTY, where no monitor has a scale yet. It is a loop's work because starting
// Wine takes seconds.
func (d *daemonRuntime) runWineDPI(ctx context.Context) {
	hypr, _, _ := connectHyprFromEnv()
	svc := buildWineService()
	if hypr == nil || svc.Status().State != wine.StateReady {
		return
	}
	var err error
	for range wineDPIAttempts {
		tryCtx, cancel := context.WithTimeout(ctx, wineTimeout)
		_, err = matchWineDPI(tryCtx, svc, hypr)
		cancel()
		if err == nil || ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wineDPIRetry):
		}
	}
	_, _ = fmt.Fprintf(d.stderr, "kaikid: the DPI of Windows programs is not matched to the monitor: %v\n", err)
}

// wineProblem is a line for the health report, or "". Not having Wine is no problem.
func wineProblem(st wine.Status) string {
	switch {
	case st.State == wine.StatePending:
		return "Wine is not set up to the end; run: kaiki wine setup"
	case st.State == wine.StateReady && !st.Installed:
		return "~/.wine is there, but packages it needs are not; see: kaiki wine status"
	}
	return ""
}
