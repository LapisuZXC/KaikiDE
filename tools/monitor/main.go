// Command monitor turns the development monitoring of kaikid on and off, and
// measures kaikid (docs/monitoring.md). `make monitor` runs it from a checkout.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/tools/monitor/dashboard"
	"github.com/LapisuZXC/KaikiDE/tools/monitor/report"
	"github.com/LapisuZXC/KaikiDE/tools/monitor/stack"
)

const usage = `Usage: monitor [command]

  toggle   [--sandbox]  turn the monitoring on, or off when it is on (the default)
  up       [--sandbox]  turn it on: the desktop's kaikid, or one of its own with --sandbox
  down                  turn it off and bring the installed kaikid back
  status                say what runs
  measure  [--live] [--idle] [--seconds=40] [--json]
                        measure the monitored kaikid, or start one for the time
`

var (
	errUsage = errors.New("unknown command or option")
	errBusy  = errors.New("another run of this tool is at work")
)

func main() {
	// SIGHUP: a closed terminal must not leave the monitoring half on. The
	// signals stay caught to the end, so a second Ctrl-C cannot cut the way back.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	err := runMonitor(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "monitor: %v\n", err)
		os.Exit(1)
	}
}

type tool struct {
	*stack.Stack
	out io.Writer
}

type options struct {
	sandbox, live, idle, json bool
	seconds                   int
}

func parse(args []string) (string, options, error) {
	name := "toggle"
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	var opts options
	fs := flag.NewFlagSet("monitor", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	switch name {
	case "toggle", "up":
		fs.BoolVar(&opts.sandbox, "sandbox", false, "")
	case "measure":
		fs.BoolVar(&opts.live, "live", false, "")
		fs.BoolVar(&opts.idle, "idle", false, "")
		fs.BoolVar(&opts.json, "json", false, "")
		fs.IntVar(&opts.seconds, "seconds", 40, "")
	case "down", "status":
	default:
		return "", opts, errUsage
	}
	if fs.Parse(args) != nil || fs.NArg() > 0 || (name == "measure" && opts.seconds < 1) {
		return "", opts, errUsage
	}
	return name, opts, nil
}

func runMonitor(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	name, opts, err := parse(args)
	if err != nil {
		_, _ = io.WriteString(stderr, usage)
		return err
	}
	s, err := newStack(stderr)
	if err != nil {
		return err
	}
	t := &tool{Stack: s, out: stdout}
	if name == "status" {
		return t.status(ctx)
	}
	unlock, err := lock(filepath.Join(t.Cache, "lock"))
	if err != nil {
		return err
	}
	defer unlock()
	switch name {
	case "up":
		return t.up(ctx, opts)
	case "down":
		return t.down(ctx)
	case "measure":
		return t.measure(ctx, opts)
	default:
		return t.toggle(ctx, opts)
	}
}

func newStack(log io.Writer) (*stack.Stack, error) {
	repo, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	cache = filepath.Join(cache, "kaiki-monitor")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	s := stack.New(stack.Deps{
		Systemd: stack.UserSystemd{}, Repo: repo, Cache: cache, Log: log,
		Runtime:  cmp.Or(os.Getenv("XDG_RUNTIME_DIR"), fmt.Sprintf("/run/user/%d", os.Getuid())),
		LiveUnit: cmp.Or(os.Getenv("KAIKI_MONITOR_LIVE_UNIT"), "kaikid.service"),
		Build:    stack.BuildKaikid(repo, cache), CheckLive: stack.CheckNotOlder(repo),
		PortTaken: stack.PortTaken, FreeMemoryMB: stack.FreeMemoryMB,
		Poll: 200 * time.Millisecond, Patience: 60 * time.Second,
	})
	s.Answers = func(ctx context.Context) bool {
		_, err := report.Scrape(ctx, s.MetricsSocket())
		return err == nil
	}
	s.UsePrograms(os.Getenv)
	return s, nil
}

func lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: a file in the tool's own cache
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, errBusy
	}
	return func() { _ = f.Close() }, nil
}

func (t *tool) toggle(ctx context.Context, opts options) error {
	if t.Mode(ctx) != stack.Off || len(t.Running(ctx)) > 0 {
		return t.down(ctx)
	}
	return t.up(ctx, opts)
}

func (t *tool) up(ctx context.Context, opts options) error {
	mode := stack.Live
	if opts.sandbox {
		mode = stack.Sandbox
	}
	if err := t.Up(ctx, mode); err != nil {
		return err
	}
	grafana := t.Programs[slices.IndexFunc(t.Programs, func(p stack.Program) bool { return p.Name == "grafana" })].Address
	_, err := fmt.Fprintf(t.out, "monitoring is on (%s kaikid); run this again to turn it off\n  dashboard  http://%s/d/kaikid\n  traces     http://%s%s\n",
		mode, grafana, grafana, dashboard.TracesPath)
	return err
}

func (t *tool) down(ctx context.Context) error {
	if err := t.Down(ctx); err != nil {
		return err
	}
	_, err := fmt.Fprintln(t.out, "monitoring is off")
	return err
}

func (t *tool) status(ctx context.Context) error {
	_, err := fmt.Fprintf(t.out, "kaikid:   %s\nprograms: %s\n",
		cmp.Or(t.Mode(ctx), "not monitored"), cmp.Or(strings.Join(t.Running(ctx), ", "), "none"))
	if stopped := t.Stopped(ctx); err == nil && len(stopped) > 0 {
		_, err = fmt.Fprintf(t.out, "stopped by itself: %s (see journalctl --user -u kaiki-monitor-%s)\n", strings.Join(stopped, ", "), stopped[0])
	}
	return err
}

func (t *tool) measure(ctx context.Context, opts options) (err error) {
	mode := t.Mode(ctx)
	if mode == stack.Off {
		mode = stack.Sandbox
		if opts.live {
			mode = stack.Live
		}
		if err := t.StartKaikid(ctx, mode, ""); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, t.Down(ctx)) }()
	}
	before, err := report.Scrape(ctx, t.MetricsSocket())
	if err != nil {
		return err
	}
	start, name := time.Now(), mode
	if err := t.pass(ctx, mode, opts, &name); err != nil {
		return err
	}
	after, err := report.Scrape(ctx, t.MetricsSocket())
	if err != nil {
		return err
	}
	r := report.Between(before, after, time.Since(start), name)
	if !opts.json {
		return r.Write(t.out)
	}
	enc := json.NewEncoder(t.out)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// pass lets the measured time go by, with a test load only on a sandboxed
// kaikid: the live one shows what the desktop asks for.
func (t *tool) pass(ctx context.Context, mode string, opts options, name *string) error {
	d := time.Duration(opts.seconds) * time.Second
	if mode == stack.Sandbox && !opts.idle {
		*name += ", test load"
		return putLoad(ctx, t.SandboxSocket(), d)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
