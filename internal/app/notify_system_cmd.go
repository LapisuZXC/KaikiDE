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

// runNotifySystemCmd runs show, unit and pacnew, which the hub opens in a
// terminal; ok is false for any other subcommand.
func runNotifySystemCmd(ctx context.Context, args []string, stdout, stderr io.Writer) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	var run func(context.Context, *flag.FlagSet, io.Writer) int
	switch args[0] {
	case "show":
		run = notifyShow
	case "unit":
		run = notifyUnit
	case "pacnew":
		run = notifyPacnew
	default:
		return 0, false
	}
	fs := flag.NewFlagSet("notify "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	pager := fs.Bool("pager", false, "page the output with less (for a terminal the hub opens)")
	fs.Bool("user", false, "a user unit (unit only)")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, notifySystemUsage)
		return 2, true
	}
	var buf bytes.Buffer
	code := run(ctx, fs, &buf)
	if code == 2 {
		_, _ = fmt.Fprintln(stderr, notifySystemUsage)
		return code, true
	}
	if code != 0 {
		_, _ = stderr.Write(buf.Bytes())
	} else {
		page(ctx, buf.Bytes(), *pager, stdout)
	}
	return code, true
}

// page shows the text in less when asked and available; without less the
// window waits for Enter so it does not close at once.
func page(ctx context.Context, text []byte, pager bool, stdout io.Writer) {
	if !pager {
		_, _ = stdout.Write(text)
		return
	}
	if _, err := exec.LookPath("less"); err == nil {
		cmd := exec.CommandContext(ctx, "less", "-R")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(text), os.Stdout, os.Stderr
		if cmd.Run() == nil {
			return
		}
	}
	_, _ = stdout.Write(text)
	_, _ = fmt.Fprint(stdout, "\n[Enter to close] ")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

func notifyShow(ctx context.Context, fs *flag.FlagSet, out io.Writer) int {
	id, err := strconv.ParseUint(fs.Arg(0), 10, 32)
	if err != nil {
		return 2
	}
	var st notify.State
	if reached, err := tryDaemonCall(ctx, protocol.MethodNotifyState, nil, &st); !reached || err != nil {
		_, _ = fmt.Fprintln(out, "kaiki notify: kaikid is not running")
		return 1
	}
	for _, n := range st.History {
		if uint64(n.ID) != id {
			continue
		}
		_, _ = fmt.Fprintf(out, "%s · %s · %s\n\n%s\n", n.AppName, n.Time.Local().Format("2006-01-02 15:04:05"), n.Urgency, n.Summary)
		if n.Body != "" {
			_, _ = fmt.Fprintf(out, "\n%s\n", n.Body)
		}
		since := n.Time.Add(-journalWindow).Local().Format("2006-01-02 15:04:05")
		until := n.Time.Add(journalWindow).Local().Format("2006-01-02 15:04:05")
		section(ctx, out, "Journal ±2 min", "journalctl", "--since", since, "--until", until, "--no-pager", "-q")
		return 0
	}
	_, _ = fmt.Fprintf(out, "kaiki notify: no notification %d\n", id)
	return 1
}

func notifyUnit(ctx context.Context, fs *flag.FlagSet, out io.Writer) int {
	name := fs.Arg(0)
	if !unitName.MatchString(name) || strings.HasPrefix(name, "-") {
		return 2
	}
	scope := []string{}
	if fs.Lookup("user").Value.String() == "true" {
		scope = []string{"--user"}
	}
	section(ctx, out, "Status", "systemctl", append(scope, "status", "--no-pager", "--", name)...)
	section(ctx, out, "Journal (this boot)", "journalctl", append(scope, "-u", name, "-b", "-n", "300", "--no-pager", "-q")...)
	return 0
}

func notifyPacnew(ctx context.Context, fs *flag.FlagSet, out io.Writer) int {
	path := fs.Arg(0)
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !strings.HasSuffix(path, ".pacnew") {
		return 2
	}
	current := strings.TrimSuffix(path, ".pacnew")
	_, _ = fmt.Fprintf(out, "%s\n\nMerge it with `sudo pacdiff`, or by hand and remove the .pacnew file.\n", path)
	section(ctx, out, "Diff: in use → new", "diff", "-u", "--", current, path)
	return 0
}

// section prints a heading and a command's output, errors included: an empty
// journal or a file root may read only is information too.
func section(ctx context.Context, out io.Writer, title, name string, args ...string) {
	_, _ = fmt.Fprintf(out, "\n── %s ──\n", title)
	ctx, cancel := context.WithTimeout(ctx, systemCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // fixed tools; arguments validated by the caller
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		// A non-zero exit (diff finding changes, a failed unit's status)
		// is not an error here.
		if exitErr := (*exec.ExitError)(nil); !errors.As(err, &exitErr) {
			_, _ = fmt.Fprintf(out, "(%s: %v)\n", name, err)
		}
	}
}
