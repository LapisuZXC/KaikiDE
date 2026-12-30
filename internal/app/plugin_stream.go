package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/watch"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

const (
	streamFirstBackoff = time.Second
	streamMaxBackoff   = time.Minute
	// streamGap is the least time between two lines for the bar: a program
	// that prints without a pause must not keep Waybar busy.
	streamGap = 100 * time.Millisecond
	// streamMaxLine bounds what one line of a program takes in memory.
	streamMaxLine = 64 << 10
	// streamGrace is how long a program has to end after SIGTERM.
	streamGrace = 2 * time.Second
	// pluginSettingsEnv hands a plugin's program its settings: one JSON
	// object with every key of the manifest.
	pluginSettingsEnv = "KAIKI_PLUGIN_SETTINGS"
)

// pluginEnviron is the environment of a plugin's program. Settings that
// cannot be read are a warning: the program runs with its defaults.
func pluginEnviron(store plugin.Store, p plugin.Plugin, stderr io.Writer) []string {
	return append(os.Environ(), pluginSettingsVar(store, p, stderr))
}

func pluginSettingsVar(store plugin.Store, p plugin.Plugin, stderr io.Writer) string {
	values, err := store.Values(p)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki plugin: settings of %s: %v; using the defaults\n", p.Name, err)
	}
	raw, err := json.Marshal(values.All)
	if err != nil {
		raw = []byte("{}")
	}
	return pluginSettingsEnv + "=" + string(raw)
}

// runPluginStream is what Waybar runs for a live cell. It keeps the plugin's
// program running and passes on what that prints, one checked line at a time.
// It ends with the bar, or when the plugin is off or gone.
func runPluginStream(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki plugin stream <name> <button>")
		return 2
	}
	// The program is told to end when the thread that started it does, so
	// that one stays with this function.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Asked for, a write to a bar that is gone is an error. Otherwise it kills
	// this process at once, and what the program started outlives it.
	pipe := make(chan os.Signal, 1)
	signal.Notify(pipe, syscall.SIGPIPE)
	defer signal.Stop(pipe)

	k := &cellKeeper{store: pluginStore(), name: args[0], id: args[1], out: stdout, errOut: stderr, blank: true, backoff: streamFirstBackoff}
	for ctx.Err() == nil {
		if err := k.round(ctx); errors.Is(err, errBarGone) {
			return 0
		} else if err != nil {
			return pluginError(stderr, err)
		}
	}
	return 0
}

var errBarGone = errors.New("the bar no longer reads")

// cellKeeper keeps one live cell's program running.
type cellKeeper struct {
	store       plugin.Store
	name, id    string
	out, errOut io.Writer
	// blank says that what the cell shows is to be taken away at the next
	// start: what a program showed before it ended well stays.
	blank   bool
	backoff time.Duration
	// last is the cell as it was read last, and trouble why it cannot be now.
	last    *cellStream
	trouble string
}

// round runs the program once and waits as long as the next start is off. It
// fails when there is to be no next one.
func (k *cellKeeper) round(ctx context.Context) error {
	p, cell, err := k.liveCell()
	if err != nil {
		return k.unreadable(ctx, err)
	}
	s := &cellStream{plugin: p, button: cell, out: k.out, errOut: k.errOut}
	k.last, k.trouble = s, ""
	if k.blank {
		s.show(plugin.Cell{})
	}
	if s.outErr != nil {
		return errBarGone
	}
	changed, stopWatch := watchPlugin(ctx, k.store, p)
	defer stopWatch()
	started := time.Now()
	restart, err := s.run(ctx, pluginEnviron(k.store, p, k.errOut), changed)
	k.settle(restart, time.Since(started))
	k.blank = err != nil && !restart && ctx.Err() == nil
	if k.blank {
		_, _ = fmt.Fprintf(k.errOut, "kaiki plugin: %s: %v (starting it again in %s)\n", plugin.CommandLine(cell.Stream), err, k.backoff)
		s.showStopped()
	}
	if s.outErr != nil {
		return errBarGone
	}
	if !restart {
		k.wait(ctx, changed)
	}
	return nil
}

// unreadable waits for a manifest or a plugins.json that cannot be read now:
// an editor may be halfway through saving it, and nothing but a reload of the
// bar would start this command again. It fails for a plugin that is off or gone.
func (k *cellKeeper) unreadable(ctx context.Context, err error) error {
	if errors.Is(err, plugin.ErrDisabled) || errors.Is(err, plugin.ErrNotFound) {
		return err
	}
	if k.trouble != err.Error() {
		k.trouble = err.Error()
		_, _ = fmt.Fprintf(k.errOut, "kaiki plugin: %v (waiting for a change)\n", err)
		if k.last != nil {
			k.last.showStopped()
		}
	}
	if k.last != nil && k.last.outErr != nil {
		return errBarGone
	}
	k.blank = true
	dir := filepath.Join(k.store.Dir, k.name)
	changed, stopWatch := watchPlugin(ctx, k.store, plugin.Plugin{Name: k.name, Dir: dir, Manifest: filepath.Join(dir, plugin.ManifestName)})
	defer stopWatch()
	k.wait(ctx, changed)
	return nil
}

// settle starts the pauses over after a change, and after a run that lasted.
func (k *cellKeeper) settle(restart bool, ran time.Duration) {
	if restart || ran > streamMaxBackoff {
		k.backoff = streamFirstBackoff
	}
}

func (k *cellKeeper) liveCell() (plugin.Plugin, plugin.Button, error) {
	p, cell, err := k.store.Cell(k.name, k.id)
	if err == nil && cell.Stream == nil {
		err = fmt.Errorf("%w: plugin %s has no live cell %q", plugin.ErrNotFound, k.name, k.id)
	}
	return p, cell, err
}

func (k *cellKeeper) wait(ctx context.Context, changed <-chan struct{}) {
	select {
	case <-ctx.Done():
	case <-changed:
		k.backoff = streamFirstBackoff
	case <-time.After(k.backoff):
		k.backoff = min(2*k.backoff, streamMaxBackoff)
	}
}

// watchPlugin reports when the plugin's manifest or settings change. Without
// a watch the cell works and takes a change at the next start of the bar.
func watchPlugin(ctx context.Context, store plugin.Store, p plugin.Plugin) (<-chan struct{}, func()) {
	changed := make(chan struct{}, 1)
	dirs := []string{p.Dir}
	if len(p.Settings) > 0 && os.MkdirAll(store.ValuesDir, 0o700) == nil {
		dirs = append(dirs, store.ValuesDir)
	}
	w, err := watch.New(dirs, 200*time.Millisecond)
	if err != nil {
		return changed, func() {}
	}
	tell := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		err := w.Run(ctx, func(path string) {
			if path == p.Manifest || path == store.ValuesFile(p.Name) {
				tell()
			}
		})
		if errors.Is(err, watch.ErrDirGone) {
			tell()
		}
	}()
	return changed, cancel
}

// cellStream is one run of a live cell's program.
type cellStream struct {
	plugin plugin.Plugin
	button plugin.Button
	out    io.Writer
	errOut io.Writer
	// outErr says the bar no longer reads; stop then ends the program.
	outErr error
	stop   func()
}

// run starts the program and shows its lines until it ends, the bar is gone,
// or the plugin changed, which it reports as restart.
func (s *cellStream) run(ctx context.Context, env []string, changed <-chan struct{}) (restart bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.stop = cancel
	cmd := s.command(ctx, env)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	if err := cmd.Start(); err != nil {
		return false, err
	}
	lines := make(chan plugin.Cell)
	go s.read(ctx, pr, lines)
	ended := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		// What it left behind in its group goes too: a pipeline of a script.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = pw.Close()
		ended <- err
	}()

	restart = s.pass(lines, changed)
	return restart, <-ended
}

func (s *cellStream) command(ctx context.Context, env []string) *exec.Cmd {
	argv := s.button.Stream
	//nolint:gosec // G204: the argument list the user agreed to in the plan of kaiki pack apply, validated by plugin.Parse; no shell reads it.
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	inOwnGroup(cmd, s.errOut)
	cmd.Env = env
	return cmd
}

// inOwnGroup has all that cmd starts end with its context, and with this process.
func inOwnGroup(cmd *exec.Cmd, errOut io.Writer) {
	// A group of its own, so that all of it can be ended, and a signal from
	// the kernel should this process be killed first.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = streamGrace
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = filepath.Clean(home)
	}
	if f, ok := errOut.(*os.File); ok {
		cmd.Stderr = f
	}
}

var errLongLine = fmt.Errorf("longer than %d KiB", streamMaxLine>>10)

// read turns the program's lines into cells until the program and all that
// holds its output have ended. A line that is no cell is reported once per run
// and skipped.
func (s *cellStream) read(ctx context.Context, from *io.PipeReader, to chan<- plugin.Cell) {
	defer close(to)
	r := bufio.NewReaderSize(from, streamMaxLine)
	told := false
	for {
		line, err := readLine(r)
		if err != nil && !errors.Is(err, errLongLine) {
			return
		}
		var cell plugin.Cell
		if err == nil {
			cell, err = plugin.ParseCell(line)
		}
		if err != nil {
			if !told {
				_, _ = fmt.Fprintf(s.errOut, "kaiki plugin: %s printed a line that is not shown: %v\n", plugin.CommandLine(s.button.Stream), err)
			}
			told = true
			continue
		}
		select {
		case to <- cell:
		case <-ctx.Done():
			// The program's next write fails instead of waiting for a reader.
			_ = from.Close()
			return
		}
	}
}

// readLine returns the next line, also a last one without a line break. Of a
// line that does not fit the buffer nothing is kept, and errLongLine says so.
func readLine(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.ReadSlice('\n')
		}
		return nil, errLongLine
	}
	if err != nil && len(line) == 0 {
		return nil, err
	}
	return line, nil
}

// pass shows cells until there are no more, at most one per streamGap and
// always the last. It stops the program when the bar is gone or the plugin
// changed, and reports the latter.
func (s *cellStream) pass(lines <-chan plugin.Cell, changed <-chan struct{}) (restart bool) {
	var waiting *plugin.Cell
	gap := time.NewTimer(0)
	defer gap.Stop()
	open := false
	for {
		select {
		case cell, ok := <-lines:
			if !ok {
				if !restart {
					s.showWaiting(waiting)
				}
				return restart
			}
			waiting = &cell
		case <-gap.C:
			open = true
		case <-changed:
			restart = true
			s.stop()
		}
		if open && !restart && s.showWaiting(waiting) {
			waiting, open = nil, false
			gap.Reset(streamGap)
		}
	}
}

func (s *cellStream) showWaiting(cell *plugin.Cell) bool {
	if cell == nil {
		return false
	}
	s.show(*cell)
	return true
}

// show writes the cell as Waybar takes it: the icon in front of the text,
// and the button's tooltip where the program gave none.
func (s *cellStream) show(cell plugin.Cell) {
	if s.outErr != nil {
		return
	}
	text := s.button.Icon
	if cell.Text != "" {
		text += " " + cell.Text
	}
	tooltip := cell.Tooltip
	if tooltip == "" {
		tooltip = plugin.EscapeMarkup(s.button.Tooltip)
	}
	if tooltip == "" {
		tooltip = plugin.EscapeMarkup(s.plugin.Title)
	}
	s.outErr = writeWaybarLine(s.out, protocol.WaybarPayload{Text: text, Tooltip: tooltip, Class: cell.Class})
	if s.outErr != nil && s.stop != nil {
		s.stop()
	}
}

// showStopped takes the old text away: it may not be true any more.
func (s *cellStream) showStopped() {
	s.show(plugin.Cell{Class: "stopped", Tooltip: plugin.EscapeMarkup(s.plugin.Title) + ": its program stopped and is started again"})
}
