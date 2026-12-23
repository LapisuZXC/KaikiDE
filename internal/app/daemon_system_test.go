package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
)

// fakeSystemTools puts systemctl, journalctl, kitty and diff stand-ins on
// PATH: systemctl prints the contents of <dir>/failed-<scope>.json, the
// others log their arguments.
func fakeSystemTools(t *testing.T, tmp string) (log string) {
	t.Helper()
	bin := filepath.Join(tmp, "bin")
	log = filepath.Join(tmp, "tools.log")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	systemctl := "#!/bin/sh\necho \"systemctl $*\" >> '" + log + "'\n" +
		"case \"$*\" in *--failed*) ;; *) echo \"status of $*\"; exit 0;; esac\n" +
		"scope=system; [ \"$1\" = --user ] && scope=user\n" +
		"cat '" + tmp + "'/failed-$scope.json 2>/dev/null || echo '[]'\n"
	for name, script := range map[string]string{
		"systemctl":  systemctl,
		"journalctl": "#!/bin/sh\necho \"journalctl $*\" >> '" + log + "'\nprintf 'journal line\\033]52;c;evil\\007\\n'\n",
		"kitty":      "#!/bin/sh\necho \"kitty $*\" >> '" + log + "'\n",
		"diff":       "#!/bin/sh\necho \"diff $*\" >> '" + log + "'\necho '+new line'\nexit 1\n",
		// The real systemd-run would make a scope on the desktop's manager.
		"systemd-run": "#!/bin/sh\necho \"systemd-run $*\" >> '" + log + "'\nwhile [ \"${1#--}\" != \"$1\" ]; do shift; done\nexec \"$@\"\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable.
			t.Fatal(err)
		}
	}
	// The stand-ins come first; the scripts still need cat from /usr/bin.
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return log
}

func setFailed(t *testing.T, tmp, scope, json string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(tmp, "failed-"+scope+".json"), []byte(json), 0o600); err != nil {
		t.Fatal(err)
	}
}

func waitForLog(t *testing.T, log, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw, _ := os.ReadFile(filepath.Clean(log))
		if strings.Contains(string(raw), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("log = %q, want %q", raw, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The System tab lists failed units; a unit that fails while kaikid runs is
// also announced with a notification, and its journal opens in a terminal.
func TestDaemonReportsSystemProblems(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	log := fakeSystemTools(t, tmp)
	setFailed(t, tmp, "system", `[{"unit":"nfs.mount","description":"NFS share"}]`)

	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()

	var rep syshealth.Report
	if err := c.Call(context.Background(), protocol.MethodNotifySystem, map[string]any{"refresh": true}, &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Failed) != 1 || rep.Failed[0].Name != "nfs.mount" {
		t.Fatalf("report = %+v, want nfs.mount", rep)
	}
	if st := notifyStateOf(t, sockPath); len(st.History) != 0 {
		t.Errorf("a problem already there at start was announced: %+v", st.History)
	}

	setFailed(t, tmp, "user", `[{"unit":"waybar.service","description":"Waybar"}]`)
	rep = syshealth.Report{}
	if err := c.Call(context.Background(), protocol.MethodNotifySystem, map[string]any{"refresh": true}, &rep); err != nil {
		t.Fatal(err)
	}
	st := notifyStateOf(t, sockPath)
	if len(rep.Failed) != 2 || len(st.History) != 1 || !strings.Contains(st.History[0].Summary, "waybar.service") || st.History[0].App != "kaiki-system" {
		t.Fatalf("after a new failure: report %+v, history %+v", rep, st.History)
	}

	if err := c.Call(context.Background(), protocol.MethodNotifyTerminal, map[string]any{"unit": "waybar.service", "scope": "user"}, nil); err != nil {
		t.Fatal(err)
	}
	waitForLog(t, log, "notify unit --user --pager -- waybar.service")

	// Only what the report lists can be opened: the socket is no way to run
	// arbitrary commands.
	err = c.Call(context.Background(), protocol.MethodNotifyTerminal, map[string]any{"unit": "sshd.service", "scope": "system"}, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("terminal for an unlisted unit = %v, want invalid params", err)
	}
	if err := c.Call(context.Background(), protocol.MethodNotifyTerminal, map[string]any{"show": st.History[0].ID}, nil); err != nil {
		t.Fatal(err)
	}
	waitForLog(t, log, "notify show --pager -- "+strconv.FormatUint(uint64(st.History[0].ID), 10))
}

// `kaiki notify show` prints the notification and the journal around it.
func TestRunCLINotifyShowAndUnit(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	log := fakeSystemTools(t, tmp)
	setFailed(t, tmp, "system", `[]`)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	// The first look (in the background or this one) only records.
	if err := c.Call(context.Background(), protocol.MethodNotifySystem, map[string]any{"refresh": true}, nil); err != nil {
		t.Fatal(err)
	}
	setFailed(t, tmp, "system", `[{"unit":"cups.service","description":"CUPS"}]`)
	if err := c.Call(context.Background(), protocol.MethodNotifySystem, map[string]any{"refresh": true}, nil); err != nil {
		t.Fatal(err)
	}
	var st notify.State
	if err := c.Call(context.Background(), protocol.MethodNotifyState, nil, &st); err != nil || len(st.History) != 1 {
		t.Fatalf("state = %+v, %v", st, err)
	}

	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "notify", "show", strconv.FormatUint(uint64(st.History[0].ID), 10)); code != 0 {
		t.Fatalf("show: code=%d err=%q", code, stderr.String())
	}
	out := stdout.String()
	if strings.ContainsRune(out, 0x1b) || strings.ContainsRune(out, 0x07) {
		t.Errorf("show passed control characters to the terminal: %q", out)
	}
	if !strings.Contains(out, "cups.service") || !strings.Contains(out, "journal line") {
		t.Errorf("show output = %q, want the text and the journal", out)
	}
	waitForLog(t, log, "journalctl --since")

	if code := runCLI(t, &stdout, &stderr, "notify", "unit", "cups.service"); code != 0 || !strings.Contains(stdout.String(), "status of") {
		t.Errorf("unit: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	waitForLog(t, log, "journalctl --unit=cups.service")
	if code := runCLI(t, &stdout, &stderr, "notify", "show", "99999"); code != 1 {
		t.Errorf("show of a missing id: code=%d", code)
	}
	if code := runCLI(t, &stdout, &stderr, "notify", "unit", "bad name;rm"); code != 2 {
		t.Errorf("unit with a bad name: code=%d", code)
	}
}

func TestNotifyTerminalRefusesWhatIsNotListed(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	fakeSystemTools(t, tmp)
	setFailed(t, tmp, "system", `[{"unit":"nfs.mount","description":"NFS"}]`)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Call(context.Background(), protocol.MethodNotifySystem, map[string]any{"refresh": true}, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		params any
		code   int
	}{
		{map[string]any{"show": 4242}, protocol.CodeNotFound},
		{map[string]any{}, protocol.CodeInvalidParams},
		{map[string]any{"unit": "nfs.mount", "scope": "user"}, protocol.CodeInvalidParams},
		{map[string]any{"pacnew": "/etc/not-listed.pacnew"}, protocol.CodeInvalidParams},
	} {
		var rpcErr *protocol.RPCError
		if err := c.Call(context.Background(), protocol.MethodNotifyTerminal, tc.params, nil); !errors.As(err, &rpcErr) || rpcErr.Code != tc.code {
			t.Errorf("terminal %v = %v, want code %d", tc.params, err, tc.code)
		}
	}
}

func TestRunCLINotifyPacnewAndUnitArguments(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	log := fakeSystemTools(t, tmp)
	var stdout, stderr bytes.Buffer
	for _, bad := range []string{"etc/x.pacnew", "/etc/../etc/x.pacnew", "/etc/x.conf"} {
		if code := runCLI(t, &stdout, &stderr, "notify", "pacnew", bad); code != 2 {
			t.Errorf("pacnew %q: code=%d, want 2", bad, code)
		}
	}
	if code := runCLI(t, &stdout, &stderr, "notify", "pacnew", "/etc/x.conf.pacnew"); code != 0 || !strings.Contains(stdout.String(), "+new line") {
		t.Errorf("pacnew: code=%d out=%q", code, stdout.String())
	}
	waitForLog(t, log, "diff -u -- /etc/x.conf /etc/x.conf.pacnew")
	// -.mount is a real unit; "--" keeps it from being read as a flag.
	if code := runCLI(t, &stdout, &stderr, "notify", "unit", "--", "-.mount"); code != 0 {
		t.Errorf("unit -.mount: code=%d err=%q", code, stderr.String())
	}
	waitForLog(t, log, "systemctl status --no-pager -- -.mount")
}

// "kaikid is not running" is for a kaikid that is not running; one that
// answers with an error has its error shown.
func TestRunCLINotifyShowReportsWhatWentWrong(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "notify", "show", "1"); code == 0 || !strings.Contains(stderr.String(), "kaikid is not running") {
		t.Errorf("without kaikid: code=%d err=%q", code, stderr.String())
	}

	srv := ipc.NewServer(sockPath)
	srv.Handle(protocol.MethodNotifyState, func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
		return nil, &protocol.RPCError{Code: protocol.CodeInternalError, Message: "state is on fire"}
	})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ctx) }()
	defer func() {
		cancel()
		if err := <-served; err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	<-srv.Ready()
	stderr.Reset()
	if code := runCLI(t, &stdout, &stderr, "notify", "show", "1"); code == 0 || !strings.Contains(stderr.String(), "state is on fire") || strings.Contains(stderr.String(), "not running") {
		t.Errorf("with a failing kaikid: code=%d err=%q", code, stderr.String())
	}
}
