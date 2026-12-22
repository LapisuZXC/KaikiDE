package hypripc_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestClientFocusAndCloseWindow(t *testing.T) {
	t.Parallel()
	sock, cmds, mu := startFakeHypr(t, func(string) string { return "ok" })
	client := hypripc.NewClient(sock)
	ctx := context.Background()
	if err := client.FocusWindow(ctx, "0x55d0c1a2b3c0"); err != nil {
		t.Fatalf("FocusWindow: %v", err)
	}
	if err := client.CloseWindow(ctx, "0x55d0c1a2b3c0"); err != nil {
		t.Fatalf("CloseWindow: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{
		`/dispatch hl.dsp.focus({ window = "address:0x55d0c1a2b3c0" })`,
		`/dispatch hl.dsp.window.close({ window = "address:0x55d0c1a2b3c0" })`,
	}
	if len(*cmds) != len(want) {
		t.Fatalf("sent %q, want %q", *cmds, want)
	}
	for i := range want {
		if (*cmds)[i] != want[i] {
			t.Errorf("command[%d] = %q, want %q", i, (*cmds)[i], want[i])
		}
	}
}

// An address reaches Lua inside a string: only hex addresses get there.
func TestWindowAddressValidation(t *testing.T) {
	t.Parallel()
	c := hypripc.NewClient(filepath.Join(t.TempDir(), "unused.sock"))
	for _, addr := range []string{"", "0x", "55d0c1", "0xZZ", `0x1" }) hl.dsp.exit() --`, "0x1 2"} {
		if err := c.FocusWindow(context.Background(), addr); !errors.Is(err, hypripc.ErrCommandFailed) {
			t.Errorf("FocusWindow(%q) = %v, want ErrCommandFailed", addr, err)
		}
		if err := c.CloseWindow(context.Background(), addr); !errors.Is(err, hypripc.ErrCommandFailed) {
			t.Errorf("CloseWindow(%q) = %v, want ErrCommandFailed", addr, err)
		}
	}
}
