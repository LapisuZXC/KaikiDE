package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// journalWindow is how much of the journal around a notification `show`
// prints: enough for what led to it and what followed.
const journalWindow = 2 * time.Minute

const notifySystemUsage = "Usage: kaiki notify show [--pager] <id> | unit [--user] [--pager] <name> | pacnew [--pager] <file.pacnew>"

var (
	// errUsage means the arguments were wrong: the dispatcher prints the usage.
	errUsage        = errors.New("bad arguments")
	errNoKaikid     = errors.New("kaikid is not running")
	errNoSuchNotify = errors.New("no such notification (dismissed meanwhile?)")
)

// unitName is what systemd accepts as a unit name (-.mount included); the
// name reaches systemctl after "--" and journalctl as --unit=, so it can
// never become an option.
var unitName = regexp.MustCompile(`^[A-Za-z0-9:_.@\\-]+\.[a-z]+$`)

// runNotifySystemCmd runs show, unit and pacnew, which the hub opens in a
// terminal; ok is false for any other subcommand.
func runNotifySystemCmd(ctx context.Context, args []string, stdout, stderr io.Writer) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	run, ok := map[string]func(context.Context, string, bool, io.Writer) error{
		"show": notifyShow, "unit": notifyUnit, "pacnew": notifyPacnew,
	}[args[0]]
	if !ok {
		return 0, false
	}
	fs := flag.NewFlagSet("notify "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	pager := fs.Bool("pager", false, "page the output (for a terminal the hub opens)")
	user := false
	if args[0] == "unit" {
		fs.BoolVar(&user, "user", false, "a user unit")
	}
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, notifySystemUsage)
		return 2, true
	}
	var buf bytes.Buffer
	err := run(ctx, fs.Arg(0), user, &buf)
	switch {
	case errors.Is(err, errUsage):
		_, _ = fmt.Fprintln(stderr, notifySystemUsage)
		return 2, true
	case err != nil && !*pager:
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return 1, true
	case err != nil:
		// In the hub's terminal an error must stay readable, not close the window.
		page(ctx, []byte("kaiki notify: "+err.Error()+"\n"), true, stdout)
		return 1, true
	}
	page(ctx, buf.Bytes(), *pager, stdout)
	return 0, true
}

// page shows the text in less when asked and available; without less the
// window waits for Enter so it does not close at once. less needs the real
// terminal, hence os.Stdout and os.Stdin rather than the given writer.
func page(ctx context.Context, text []byte, pager bool, stdout io.Writer) {
	if !pager {
		_, _ = stdout.Write(text)
		return
	}
	if _, err := exec.LookPath("less"); err == nil {
		cmd := exec.CommandContext(ctx, "less")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(text), os.Stdout, os.Stderr
		if cmd.Run() == nil {
			return
		}
	}
	_, _ = stdout.Write(text)
	_, _ = fmt.Fprint(stdout, "\n[Enter to close] ")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

// printable drops control characters a sender may have put in its text, so
// it cannot drive the terminal (move the cursor, set the clipboard).
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 0x20 && r != 0x7f && (r < 0x80 || r > 0x9f)) {
			return r
		}
		return -1
	}, s)
}

func notifyShow(ctx context.Context, arg string, _ bool, out io.Writer) error {
	id, err := strconv.ParseUint(arg, 10, 32)
	if err != nil {
		return errUsage
	}
	var st notify.State
	if reached, err := tryDaemonCall(ctx, protocol.MethodNotifyState, nil, &st); !reached {
		return errNoKaikid
	} else if err != nil {
		return err
	}
	for _, n := range st.History {
		if uint64(n.ID) != id {
			continue
		}
		_, _ = fmt.Fprintf(out, "%s · %s · %s\n\n%s\n", printable(n.AppName), n.Time.Local().Format(time.DateTime), n.Urgency, printable(n.Summary))
		if n.Body != "" {
			_, _ = fmt.Fprintf(out, "\n%s\n", printable(n.Body))
		}
		since := n.Time.Add(-journalWindow).Local().Format(time.DateTime)
		until := n.Time.Add(journalWindow).Local().Format(time.DateTime)
		section(ctx, out, "Journal ±"+journalWindow.String(), "journalctl", "--since", since, "--until", until, "--no-pager", "-q")
		return nil
	}
	return fmt.Errorf("%w: %d", errNoSuchNotify, id)
}

func notifyUnit(ctx context.Context, name string, user bool, out io.Writer) error {
	if !unitName.MatchString(name) {
		return errUsage
	}
	scope := []string{}
	if user {
		scope = []string{"--user"}
	}
	section(ctx, out, "Status", "systemctl", append(scope, "status", "--no-pager", "--", name)...)
	section(ctx, out, "Journal (this boot)", "journalctl", append(scope, "--unit="+name, "-b", "-n", "300", "--no-pager", "-q")...)
	return nil
}

func notifyPacnew(ctx context.Context, path string, _ bool, out io.Writer) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !strings.HasSuffix(path, ".pacnew") {
		return errUsage
	}
	current := strings.TrimSuffix(path, ".pacnew")
	_, _ = fmt.Fprintf(out, "%s\n\nMerge it with `sudo pacdiff`, or by hand and remove the .pacnew file.\n", path)
	section(ctx, out, "Diff: in use → new", "diff", "-u", "--", current, path)
	return nil
}

// section prints a heading and a command's output, errors included: an empty
// journal or a file only root may read is information too.
func section(ctx context.Context, out io.Writer, title, name string, args ...string) {
	_, _ = fmt.Fprintf(out, "\n── %s ──\n", title)
	ctx, cancel := context.WithTimeout(ctx, systemCmdTimeout)
	defer cancel()
	var buf bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // fixed tools; arguments validated by the caller
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	// A config file or a journal line may hold control characters too.
	_, _ = io.WriteString(out, printable(buf.String()))
	// A non-zero exit (diff finding changes, a failed unit's status) is not
	// an error here.
	if exitErr := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exitErr) {
		_, _ = fmt.Fprintf(out, "(%s: %v)\n", name, err)
	}
}
