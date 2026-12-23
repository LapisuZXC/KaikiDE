package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// A file link in a notification opens through kaikid, which never hands a
// program to xdg-open.
func TestNotifyOpenOpensAFileAndNotAProgram(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	log := fakeSystemTools(t, t.TempDir())
	xdgOpen := "#!/bin/sh\necho \"xdg-open $*\" >> '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(log), "bin", "xdg-open"), []byte(xdgOpen), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable.
		t.Fatal(err)
	}
	files, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"shot.png", "evil.desktop"} {
		if err := os.WriteFile(filepath.Join(files, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	ctx := context.Background()
	client, err := ipc.Dial(ctx, sockPath)
	if err != nil {
		t.Fatalf("dial daemon: %v", err)
	}
	defer func() { _ = client.Close() }()

	for _, bad := range []string{"", "https://a.org/", "file://" + files + "/gone"} {
		assertRPCErrorCode(t, client.Call(ctx, protocol.MethodNotifyOpen, map[string]any{"link": bad}, nil), protocol.CodeInvalidParams)
	}
	for name, want := range map[string]string{"shot.png": files + "/shot.png", "evil.desktop": files} {
		var res struct {
			Path string `json:"path"`
		}
		if err := client.Call(ctx, protocol.MethodNotifyOpen, map[string]any{"link": "file://" + files + "/" + name}, &res); err != nil || res.Path != want {
			t.Errorf("open %s = (%q, %v), want %q", name, res.Path, err, want)
		}
		waitForLog(t, log, "\nxdg-open "+want+"\n")
	}
	if raw, _ := os.ReadFile(filepath.Clean(log)); strings.Contains(string(raw), "evil.desktop") {
		t.Errorf("the launcher reached a program:\n%s", raw)
	}
}
