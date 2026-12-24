package app_test

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// answerBinds stands in for Hyprland and answers every request with these binds.
func answerBinds(t *testing.T, runtimeDir, binds string) {
	t.Helper()
	dir := filepath.Join(runtimeDir, "hypr", "t")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", filepath.Join(dir, ".socket.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Read(make([]byte, 256))
			_, _ = io.WriteString(conn, binds)
			_ = conn.Close()
		}
	}()
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "t")
}

// The file a keybind names is one v1/config.open opens, a pack's file as well;
// an edit of the config shows in the next list.
func TestDaemonKeybindFileOpens(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	hypr := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "config", "hypr")
	writeListedFile(t, filepath.Join(hypr, "keybinds", "apps.lua"), "local k = ...\nhl.bind(k.mod .. \" + T\", f, { description = \"[Apps] Terminal\" })\n")
	packFile := filepath.Join(hypr, "user.d", "jp.lua")
	writeListedFile(t, packFile, "hl.bind(\"SUPER + J\", f, { description = \"[Japanese] OCR area\" })\n")
	answerBinds(t, filepath.Dir(sockPath), `[{"modmask":64,"key":"T","dispatcher":"HL.Dispatcher(exec_cmd)","arg":"1","description":"[Apps] Terminal"},
		{"modmask":64,"key":"J","dispatcher":"HL.Dispatcher(exec_cmd)","arg":"2","description":"[Japanese] OCR area"}]`)
	log := fakeLaunchers(t, "kitty", "xdg-open", "nvim")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	cancel, done := startTestDaemon(t, sockPath)
	defer func() { cancel(); <-done }()
	client := dialTestDaemon(t, sockPath)
	defer func() { _ = client.Close() }()
	ctx := context.Background()

	list := func() map[string]menu.KeybindEntry {
		var entries []menu.KeybindEntry
		if err := client.Call(ctx, protocol.MethodKeybindsList, nil, &entries); err != nil {
			t.Fatalf("keybinds.list: %v", err)
		}
		byAction := make(map[string]menu.KeybindEntry)
		for _, e := range entries {
			byAction[e.Action] = e
		}
		return byAction
	}
	if e := list()["Terminal"]; e.File != "hypr/keybinds/apps.lua" || e.Line != 2 {
		t.Errorf("Terminal is in %q:%d", e.File, e.Line)
	}
	writeListedFile(t, packFile, "-- moved down\n\nhl.bind(\"SUPER + J\", f, { description = \"[Japanese] OCR area\" })\n")
	ocr := list()["OCR area"]
	if ocr.File != "hypr/user.d/jp.lua" || ocr.Line != 3 {
		t.Errorf("OCR area is in %q:%d", ocr.File, ocr.Line)
	}

	if err := client.Call(ctx, protocol.MethodConfigOpen, map[string]any{"id": ocr.File, "line": ocr.Line}, nil); err != nil {
		t.Fatalf("config.open: %v", err)
	}
	want := "kitty --class kaiki-terminal nvim +3 " + packFile
	if got := strings.Join(waitForLaunch(t, log), " "); got != want {
		t.Errorf("launched %q, want %q", got, want)
	}
}
