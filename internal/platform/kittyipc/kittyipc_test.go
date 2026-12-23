package kittyipc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/kittyipc"
)

const (
	dcsPrefix = "\x1bP@kitty-cmd"
	dcsSuffix = "\x1b\\"
)

func startFakeKitty(t *testing.T, handler func(req map[string]any) string) (string, *[]map[string]any, *sync.Mutex) {
	t.Helper()

	sockPath := filepath.Join(t.TempDir(), "kitty-kaiki-1")
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}

	var mu sync.Mutex
	var got []map[string]any
	done := make(chan struct{})

	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleFakeKittyConn(conn, handler, &got, &mu)
		}
	}()

	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return sockPath, &got, &mu
}

func handleFakeKittyConn(c net.Conn, handler func(map[string]any) string, got *[]map[string]any, mu *sync.Mutex) {
	defer func() { _ = c.Close() }()
	raw, err := io.ReadAll(c)
	if err != nil {
		return
	}
	body := bytes.TrimPrefix(raw, []byte(dcsPrefix))
	body = bytes.TrimSuffix(body, []byte(dcsSuffix))
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		_, _ = io.WriteString(c, dcsPrefix+`{"ok":false,"error":"bad json"}`+dcsSuffix)
		return
	}
	mu.Lock()
	*got = append(*got, req)
	mu.Unlock()
	_, _ = io.WriteString(c, dcsPrefix+handler(req)+dcsSuffix)
}

func TestSetColorsSendsRGB24Frame(t *testing.T) {
	t.Parallel()

	sock, reqs, mu := startFakeKitty(t, func(map[string]any) string { return `{"ok":true}` })
	err := kittyipc.SetColors(context.Background(), sock, map[string]string{
		"background": "#101114",
		"foreground": "#fff",
	})
	if err != nil {
		t.Fatalf("SetColors failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(*reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(*reqs))
	}
	req := (*reqs)[0]
	if req["cmd"] != "set-colors" {
		t.Errorf("cmd = %v, want set-colors", req["cmd"])
	}
	payload, _ := req["payload"].(map[string]any)
	colors, _ := payload["colors"].(map[string]any)
	if payload["all"] != true || payload["configured"] != true {
		t.Errorf("payload flags = %+v, want all=true configured=true", payload)
	}
	if colors["background"] != float64(0x101114) || colors["foreground"] != float64(0xffffff) {
		t.Errorf("colors = %+v, want background=0x101114 foreground=0xffffff", colors)
	}
}

func TestSetColorsErrorsAndBroadcast(t *testing.T) {
	t.Parallel()

	t.Run("invalid hex returns ErrInvalidColor", func(t *testing.T) {
		t.Parallel()
		err := kittyipc.SetColors(context.Background(), "/tmp/unused", map[string]string{"background": "not-hex"})
		if !errors.Is(err, kittyipc.ErrInvalidColor) {
			t.Errorf("err = %v, want ErrInvalidColor", err)
		}
	})

	t.Run("kitty error response returns ErrRemoteFailed", func(t *testing.T) {
		t.Parallel()
		sock, _, _ := startFakeKitty(t, func(map[string]any) string { return `{"ok":false,"error":"remote disabled"}` })
		err := kittyipc.SetColors(context.Background(), sock, map[string]string{"background": "#000000"})
		if !errors.Is(err, kittyipc.ErrRemoteFailed) {
			t.Errorf("err = %v, want ErrRemoteFailed", err)
		}
	})

	t.Run("broadcast reports failing socket only", func(t *testing.T) {
		t.Parallel()
		okSock, _, _ := startFakeKitty(t, func(map[string]any) string { return `{"ok":true}` })
		badSock := filepath.Join(t.TempDir(), "missing.sock")
		errs := kittyipc.BroadcastColors(context.Background(), []string{okSock, badSock}, map[string]string{"background": "#101114"})
		if len(errs) != 1 || errs[0].Socket != badSock {
			t.Errorf("BroadcastColors errs = %+v, want single error for %s", errs, badSock)
		}
	})

	t.Run("discover sockets returns sorted matches", func(t *testing.T) {
		t.Parallel()
		sock, _, _ := startFakeKitty(t, func(map[string]any) string { return `{"ok":true}` })
		found := kittyipc.DiscoverSockets(os.Getuid(), filepath.Join(filepath.Dir(sock), "kitty-kaiki*"))
		if len(found) != 1 || found[0] != sock {
			t.Errorf("DiscoverSockets = %v, want [%s]", found, sock)
		}
	})
}

func TestSetColorsEmptyReplyReturnsProtocolError(t *testing.T) {
	t.Parallel()

	sockPath := filepath.Join(t.TempDir(), "kitty-empty")
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, acceptErr := ln.Accept()
		if acceptErr == nil {
			_, _ = io.ReadAll(c)
			_ = c.Close()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	if err := kittyipc.SetColors(context.Background(), sockPath, map[string]string{"background": "#000000"}); !errors.Is(err, kittyipc.ErrProtocol) {
		t.Errorf("empty reply err = %v, want ErrProtocol", err)
	}
}

func TestSetColorsMidFlightCancel(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})
	t.Cleanup(func() { close(unblock) })
	started := make(chan struct{}, 1)
	sock, _, _ := startFakeKitty(t, func(map[string]any) string {
		select {
		case started <- struct{}{}:
		default:
		}
		<-unblock
		return `{"ok":true}`
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	go func() {
		<-started
		cancel()
	}()
	err := kittyipc.SetColors(ctx, sock, map[string]string{"background": "#101114"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// New installs keep the socket in the user's runtime directory; a kitty.conf
// from before that still names /tmp.
func TestDiscoverSocketsLooksInTheRuntimeDir(t *testing.T) {
	sock, _, _ := startFakeKitty(t, func(map[string]any) string { return `{"ok":true}` })
	t.Setenv("XDG_RUNTIME_DIR", filepath.Dir(sock))
	if found := kittyipc.DiscoverSockets(os.Getuid()); !slices.Contains(found, sock) {
		t.Errorf("DiscoverSockets = %v, want %s in it", found, sock)
	}
}

func TestDiscoverSocketsSkipsWhatIsNotTheUsersSocket(t *testing.T) {
	t.Parallel()
	sock, _, _ := startFakeKitty(t, func(map[string]any) string { return `{"ok":true}` })
	dir := filepath.Dir(sock)
	if err := os.WriteFile(filepath.Join(dir, "kitty-kaiki-file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sock, filepath.Join(dir, "kitty-kaiki-link")); err != nil {
		t.Fatal(err)
	}
	pattern := filepath.Join(dir, "kitty-kaiki*")
	if found := kittyipc.DiscoverSockets(os.Getuid(), pattern); !slices.Equal(found, []string{sock}) {
		t.Errorf("DiscoverSockets = %v, want only %s", found, sock)
	}
	if found := kittyipc.DiscoverSockets(os.Getuid()+1, pattern); len(found) != 0 {
		t.Errorf("sockets of another user = %v, want none", found)
	}
}
