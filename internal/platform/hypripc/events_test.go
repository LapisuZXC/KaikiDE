package hypripc_test

import (
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestWatchLayoutsReportsOnlyKeyboardChanges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "unix", filepath.Join(dir, ".socket2.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	calls := make(chan struct{}, 16)
	done := make(chan error, 1)
	go func() {
		client := hypripc.NewClient(filepath.Join(dir, ".socket.sock"))
		done <- client.WatchLayouts(t.Context(), func() { calls <- struct{}{} })
	}()
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	const events = "workspace>>2\nactivelayout>>at-keyboard,Russian\nactivewindow>>kitty,activelayout>>x\nconfigreloaded>>\n"
	if _, err := io.WriteString(conn, events); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if err := <-done; !errors.Is(err, hypripc.ErrUnavailable) {
		t.Errorf("WatchLayouts after Hyprland left = %v, want ErrUnavailable", err)
	}
	if got := len(calls); got != 3 { // one at the start, one per keyboard event
		t.Errorf("changed was called %d times, want 3", got)
	}
}

func TestWatchLayoutsWithoutHyprland(t *testing.T) {
	t.Parallel()
	client := hypripc.NewClient(filepath.Join(t.TempDir(), ".socket.sock"))
	if err := client.WatchLayouts(context.Background(), func() {}); !errors.Is(err, hypripc.ErrUnavailable) {
		t.Errorf("WatchLayouts = %v, want ErrUnavailable", err)
	}
}
