// Command kaikid runs the persistent 24/7 KaikiDE daemon (0% CGO).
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
	code := app.RunDaemon(ctx, os.Args[1:], os.Stdout, os.Stderr, app.HostHardware())
	stop()
	os.Exit(code)
}
