package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
)

const oldQt = "quickshell\trepair\tQuickshell was built against Qt 1, the system has Qt 2\trebuild it\n"

// startRepairDaemon runs kaikid with a stand-in for repair.sh: --list prints
// <dir>/broken, and a repair empties it unless <dir>/repair-fails exists.
// agent says whether a polkit agent runs.
func startRepairDaemon(t *testing.T, broken string, agent bool) (c *ipc.Client, sockPath, tmp, log string) {
	t.Helper()
	sockPath = setupTestDaemonSocket(t)
	tmp = filepath.Dir(filepath.Dir(sockPath))
	log = fakeSystemTools(t, tmp)
	pgrep := "#!/bin/sh\nexit 1\n"
	if agent {
		pgrep = "#!/bin/sh\necho 42\n"
	}
	script := "#!/bin/sh\nif [ \"$1\" = --list ]; then cat '" + tmp + "/broken'; exit; fi\n" +
		"echo \"repair.sh $*\" >> '" + log + "'\n[ -e '" + tmp + "/repair-fails' ] && exit 1\n: > '" + tmp + "/broken'\n"
	for path, content := range map[string]string{"bin/pgrep": pgrep, "repair.sh": script, "broken": broken} {
		if err := os.WriteFile(filepath.Join(tmp, path), []byte(content), 0o700); err != nil { //nolint:gosec // G306: the fakes must be executable.
			t.Fatal(err)
		}
	}
	t.Setenv("KAIKI_REPAIR_SCRIPT", filepath.Join(tmp, "repair.sh"))

	cancelD, doneD := startTestDaemon(t, sockPath)
	t.Cleanup(func() {
		cancelD()
		<-doneD
	})
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, sockPath, tmp, log
}

func systemReportOf(t *testing.T, c *ipc.Client, refresh bool) syshealth.Report {
	t.Helper()
	var rep syshealth.Report
	if err := c.Call(context.Background(), protocol.MethodNotifySystem, map[string]any{"refresh": refresh}, &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func waitForNotification(t *testing.T, sockPath, summary string) notify.Notification {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		history := notifyStateOf(t, sockPath).History
		for _, n := range history {
			if strings.Contains(n.Summary, summary) {
				return n
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no notification %q in %+v", summary, history)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// What an update broke before kaikid started is announced too, and the button
// of the notification repairs it.
func TestRepairButtonRepairsWhatAnUpdateBroke(t *testing.T) {
	c, sockPath, _, log := startRepairDaemon(t, oldQt, true)
	n := waitForNotification(t, sockPath, "An update broke")
	if !strings.Contains(n.Body, "built against Qt 1") || len(n.Actions) != 1 || n.Actions[0].Label != "Repair" {
		t.Fatalf("notification = %+v, want the fault and a Repair button", n)
	}
	if rep := systemReportOf(t, c, true); len(rep.Broken) != 1 || rep.Broken[0].Name != "quickshell" {
		t.Fatalf("report = %+v, want quickshell", rep)
	}
	if got := len(notifyStateOf(t, sockPath).History); got != 1 {
		t.Errorf("%d notifications after a second look, want the first alone", got)
	}

	if err := c.Call(context.Background(), protocol.MethodNotifyInvoke, map[string]any{"id": n.ID, "action": n.Actions[0].ID}, nil); err != nil {
		t.Fatal(err)
	}
	waitForNotification(t, sockPath, "KaikiDE is repaired")
	waitForLog(t, log, "repair.sh --yes quickshell")
	waitForLog(t, log, "systemd-run --user --unit=kaiki-repair --collect --wait")
	if rep := systemReportOf(t, c, false); len(rep.Broken) != 0 || rep.Repairing {
		t.Errorf("report after the repair = %+v, want nothing broken", rep)
	}

	err := c.Call(context.Background(), protocol.MethodNotifyRepair, nil, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("repair of a healthy desktop = %v, want invalid params", err)
	}
}

func TestFailedRepairCanBeTriedAgain(t *testing.T) {
	c, sockPath, tmp, _ := startRepairDaemon(t, oldQt, true)
	waitForNotification(t, sockPath, "An update broke")
	fails := filepath.Join(tmp, "repair-fails")
	if err := os.WriteFile(fails, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(context.Background(), protocol.MethodNotifyRepair, nil, nil); err != nil {
		t.Fatal(err)
	}
	n := waitForNotification(t, sockPath, "was not repaired")
	if len(n.Actions) != 1 || !strings.Contains(n.Body, "journalctl --user -u kaiki-repair") {
		t.Errorf("notification = %+v, want the log and a button", n)
	}
	if rep := systemReportOf(t, c, false); len(rep.Broken) != 1 || rep.Repairing {
		t.Errorf("report = %+v, want it broken and not repairing", rep)
	}
	if err := os.Remove(fails); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(context.Background(), protocol.MethodNotifyInvoke, map[string]any{"id": n.ID, "action": n.Actions[0].ID}, nil); err != nil {
		t.Fatal(err)
	}
	waitForNotification(t, sockPath, "KaikiDE is repaired")
}

func TestRepairWithoutAPasswordWindowOpensATerminal(t *testing.T) {
	c, sockPath, tmp, log := startRepairDaemon(t, oldQt, false)
	waitForNotification(t, sockPath, "An update broke")
	if err := c.Call(context.Background(), protocol.MethodNotifyRepair, nil, nil); err != nil {
		t.Fatal(err)
	}
	waitForLog(t, log, "kitty --class kaiki-terminal --hold env KAIKI_BIN=")
	waitForLog(t, log, filepath.Join(tmp, "repair.sh")+" quickshell")
}

func TestManualRepairHasNoButton(t *testing.T) {
	c, sockPath, _, _ := startRepairDaemon(t, "quickshell\tmanual\told Qt\tupdate the system: sudo pacman -Syu\n", true)
	n := waitForNotification(t, sockPath, "An update broke")
	if len(n.Actions) != 0 || !strings.Contains(n.Body, "pacman -Syu") {
		t.Errorf("notification = %+v, want what to do and no button", n)
	}
	if err := c.Call(context.Background(), protocol.MethodNotifyRepair, nil, nil); err == nil {
		t.Error("a repair only the user can do was started")
	}
}
