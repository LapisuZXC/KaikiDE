package app

import (
	"context"
	"time"
)

// RunLimited runs a program as a theme change does, with limits a test can wait for.
func RunLimited(ctx context.Context, limit, grace time.Duration, name string, args ...string) (string, string, error) {
	return limitedRunner{limit: limit, grace: grace}.Run(ctx, name, args...)
}
