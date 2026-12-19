package hypripc_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func fakeInputHandler(cmd string) string {
	switch cmd {
	case "j/devices":
		return `{"mice":[],"keyboards":[
			{"name":"power-button","layout":"us,ru","variant":"","active_layout_index":0,"active_keymap":"English (US)","main":false},
			{"name":"hl-virtual-keyboard-fcitx5","layout":"us,ru","variant":",phonetic","active_layout_index":1,"active_keymap":"Russian (phonetic)","main":true}
		]}`
	case "j/cursorpos":
		return `{"x":1180,"y":14}`
	case "/switchxkblayout all 1":
		return "ok"
	default:
		return "unknown request"
	}
}

func TestClientKeyboards(t *testing.T) {
	t.Parallel()

	sock, _, _ := startFakeHypr(t, fakeInputHandler)
	kbs, err := hypripc.NewClient(sock).Keyboards(context.Background())
	if err != nil {
		t.Fatalf("Keyboards: %v", err)
	}
	want := hypripc.Keyboard{
		Name: "hl-virtual-keyboard-fcitx5", Layout: "us,ru", Variant: ",phonetic",
		ActiveLayoutIndex: 1, ActiveKeymap: "Russian (phonetic)", Main: true,
	}
	if len(kbs) != 2 || kbs[1] != want {
		t.Errorf("Keyboards = %+v, want second %+v", kbs, want)
	}
}

func TestClientCursorPos(t *testing.T) {
	t.Parallel()

	sock, _, _ := startFakeHypr(t, fakeInputHandler)
	x, y, err := hypripc.NewClient(sock).CursorPos(context.Background())
	if err != nil || x != 1180 || y != 14 {
		t.Errorf("CursorPos = (%d, %d, %v), want (1180, 14)", x, y, err)
	}
}

func TestClientSwitchXKBLayout(t *testing.T) {
	t.Parallel()

	sock, cmds, mu := startFakeHypr(t, fakeInputHandler)
	client := hypripc.NewClient(sock)
	if err := client.SwitchXKBLayout(context.Background(), 1); err != nil {
		t.Fatalf("SwitchXKBLayout(1): %v", err)
	}
	if err := client.SwitchXKBLayout(context.Background(), 4); !errors.Is(err, hypripc.ErrCommandFailed) {
		t.Errorf("SwitchXKBLayout(4) err = %v, want ErrCommandFailed", err)
	}
	if err := client.SwitchXKBLayout(context.Background(), -1); !errors.Is(err, hypripc.ErrCommandFailed) {
		t.Errorf("SwitchXKBLayout(-1) err = %v, want ErrCommandFailed", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*cmds) != 2 || (*cmds)[0] != "/switchxkblayout all 1" {
		t.Errorf("commands = %q, want the switch then the failing one, no request for -1", *cmds)
	}
}
