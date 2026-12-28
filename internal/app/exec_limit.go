package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	// themeProgramLimit is ample for what a theme change starts: Qt programs
	// answer over D-Bus within its 25 s, the rest within a second or two.
	themeProgramLimit = 30 * time.Second
	// programOutputGrace is how long the output may stay open once the program
	// itself is gone.
	programOutputGrace = time.Second
)

// limitedRunner is execRunner for programs somebody waits for: kaikid changes
// one theme at a time, so a program that never ends would block every later
// theme, font and wallpaper change until kaikid restarts.
type limitedRunner struct {
	limit, grace time.Duration
}

func (r limitedRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	limited, cancel := context.WithTimeout(ctx, r.limit)
	defer cancel()
	out, errOut, err := runProgram(limited, r.grace, name, args...)
	switch {
	case errors.Is(err, exec.ErrWaitDelay):
		// The program ended well and left one behind that holds its output,
		// as `sh -c "daemon &"` does.
		err = nil
	case err != nil && ctx.Err() == nil && limited.Err() != nil:
		err = fmt.Errorf("%s did not finish in %s and was stopped: %w", filepath.Base(name), r.limit, limited.Err())
	}
	return out, errOut, err
}
