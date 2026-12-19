// Command kaiki is the unified CLI and TUI client for KaikiDE (0% CGO).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := app.RunCLI(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
