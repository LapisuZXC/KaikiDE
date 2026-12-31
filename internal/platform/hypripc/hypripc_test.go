package hypripc_test

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// startFakeHypr starts a test Unix socket mimicking Hyprland's .socket.sock.
func startFakeHypr(t *testing.T, handler func(cmd string) string) (string, *[]string, *sync.Mutex) {
	t.Helper()

	sockPath := filepath.Join(t.TempDir(), "hypr.sock")
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix socket: %v", err)
	}

	var mu sync.Mutex
	var gotCmds []string

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				raw, readErr := io.ReadAll(c)
				if readErr != nil {
					return
				}
				cmd := string(raw)
				mu.Lock()
				gotCmds = append(gotCmds, cmd)
				mu.Unlock()
				resp := handler(cmd)
				_, _ = io.WriteString(c, resp)
			}(conn)
		}
	}()

	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	return sockPath, &gotCmds, &mu
}

func TestSocketPath(t *testing.T) {
	t.Parallel()

	path, err := hypripc.SocketPath("/run/user/1000", "abc123")
	if err != nil {
		t.Fatalf("SocketPath valid args failed: %v", err)
	}
	want := "/run/user/1000/hypr/abc123/.socket.sock"
	if path != want {
		t.Errorf("SocketPath = %q, want %q", path, want)
	}

	for _, tc := range []struct {
		name string
		dir  string
		sig  string
	}{
		{name: "missing runtime dir", dir: "", sig: "abc"},
		{name: "missing signature", dir: "/run/user/1000", sig: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := hypripc.SocketPath(tc.dir, tc.sig)
			if !errors.Is(err, hypripc.ErrUnavailable) {
				t.Errorf("SocketPath(%q, %q) err = %v, want ErrUnavailable", tc.dir, tc.sig, err)
			}
		})
	}
}

func TestClientVersionAndWorkspace(t *testing.T) {
	t.Parallel()

	sock, _, _ := startFakeHypr(t, fakeHyprQueryHandler)
	client := hypripc.NewClient(sock)
	ctx := context.Background()

	ver, err := client.Version(ctx)
	if err != nil {
		t.Fatalf("Version failed: %v", err)
	}
	if ver.Tag != "v0.57.2" || ver.Commit != "deadbeef" || ver.ABIHash != "deadbeef_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6" {
		t.Errorf("Version = %+v, want tag v0.57.2 commit deadbeef with abiHash", ver)
	}

	ws, err := client.ActiveWorkspace(ctx)
	if err != nil {
		t.Fatalf("ActiveWorkspace failed: %v", err)
	}
	if ws.ID != 2 || ws.Name != "2" {
		t.Errorf("ActiveWorkspace = %+v, want id=2", ws)
	}
}

func TestClientMonitorsAndClients(t *testing.T) {
	t.Parallel()

	sock, _, _ := startFakeHypr(t, fakeHyprQueryHandler)
	client := hypripc.NewClient(sock)
	ctx := context.Background()

	mons, err := client.Monitors(ctx)
	if err != nil {
		t.Fatalf("Monitors failed: %v", err)
	}
	if len(mons) != 1 || mons[0].Name != "eDP-1" || mons[0].LogicalWidth() != 1280 || mons[0].LogicalHeight() != 720 {
		t.Errorf("Monitors = %+v, want eDP-1 logical 1280x720", mons)
	}

	clients, err := client.Clients(ctx)
	if err != nil {
		t.Fatalf("Clients failed: %v", err)
	}
	if len(clients) != 1 || clients[0].Class != "kitty" || clients[0].PID != 4242 {
		t.Errorf("Clients = %+v, want single kitty client", clients)
	}
}

func TestClientLayers(t *testing.T) {
	t.Parallel()

	sock, _, _ := startFakeHypr(t, fakeHyprQueryHandler)
	client := hypripc.NewClient(sock)

	layers, err := client.Layers(context.Background())
	if err != nil {
		t.Fatalf("Layers failed: %v", err)
	}
	if len(layers) != 2 || layers[0].LevelName != "BOTTOM" || layers[1].LevelName != "TOP" {
		t.Errorf("Layers = %+v, want BOTTOM then TOP", layers)
	}
}

func TestClientBindsAndConfigErrors(t *testing.T) {
	t.Parallel()

	sock, _, _ := startFakeHypr(t, fakeHyprQueryHandler)
	client := hypripc.NewClient(sock)
	ctx := context.Background()

	binds, err := client.Binds(ctx)
	if err != nil {
		t.Fatalf("Binds failed: %v", err)
	}
	if len(binds) != 2 || binds[0].Key != "T" || binds[0].Modmask != 64 {
		t.Errorf("Binds = %+v, want SUPER+T and one more", binds)
	}
	if b := binds[1]; b.Submap != "resize" || !b.Release || !b.LongPress || !b.CatchAll || b.Keycode != 24 {
		t.Errorf("Binds[1] = %+v, want its submap, flags and keycode", b)
	}

	cfgErrs, err := client.ConfigErrors(ctx)
	if err != nil || len(cfgErrs) != 0 {
		t.Errorf("ConfigErrors = (%v, %v), want empty nil err", cfgErrs, err)
	}
}

func fakeHyprQueryHandler(cmd string) string {
	switch cmd {
	case "j/version":
		return `{"branch":"main","commit":"deadbeef","tag":"v0.57.2","abiHash":"deadbeef_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6","flags":[]}`
	case "j/monitors":
		return `[{"id":0,"name":"eDP-1","width":1920,"height":1080,"refreshRate":60.0,"scale":1.5,"focused":true,"activeWorkspace":{"id":2,"name":"2"}}]`
	case "j/clients":
		return `[{"address":"0x1","at":[12,50],"size":[800,600],"workspace":{"id":2,"name":"2"},"floating":true,"pid":4242,"class":"kitty","title":"kaiki"}]`
	case "j/layers":
		return `{"eDP-1":{"levels":{"2":[{"address":"0x2","x":0,"y":0,"w":1280,"h":36,"namespace":"waybar"}],"1":[{"address":"0x3","x":10,"y":10,"w":300,"h":120,"namespace":"desktop-clock"}]}}}`
	case "j/binds":
		return `[{"modmask":64,"key":"T","dispatcher":"exec","arg":"kitty"},
			{"release":true,"longPress":true,"modmask":0,"submap":"resize","submap_universal":"false","key":"","keycode":24,"catch_all":true,"dispatcher":"exec","arg":""}]`
	case "j/activeworkspace":
		return `{"id":2,"name":"2"}`
	case "/configerrors":
		return "\n"
	default:
		return "unknown command"
	}
}

func TestClientDispatchAndReload(t *testing.T) {
	t.Parallel()

	sock, cmds, mu := startFakeHypr(t, func(cmd string) string {
		switch {
		case cmd == "/reload":
			return "ok"
		case strings.HasPrefix(cmd, "/dispatch "), strings.HasPrefix(cmd, "/setcursor "):
			return "ok"
		default:
			return "err: unexpected"
		}
	})

	client := hypripc.NewClient(sock)
	ctx := context.Background()

	if err := client.Reload(ctx); err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	if err := client.FocusWorkspace(ctx, 7); err != nil {
		t.Fatalf("FocusWorkspace failed: %v", err)
	}
	if err := client.Exec(ctx, "echo \"hi\\there\"\n\t\x001"); err != nil {
		t.Fatalf("Exec failed: %v", err)
	}
	if err := client.ExecOn(ctx, "app", "name:a\"b"); err != nil {
		t.Fatalf("ExecOn failed: %v", err)
	}
	if err := client.SetCursor(ctx, "example-cursor", 32); err != nil {
		t.Fatalf("SetCursor failed: %v", err)
	}

	mu.Lock()
	got := append([]string(nil), (*cmds)...)
	mu.Unlock()

	want := []string{
		"/reload",
		"/dispatch hl.dsp.focus({ workspace = 7 })",
		`/dispatch hl.dsp.exec_cmd("echo \"hi\\there\"\n\t\0001")`,
		`/dispatch hl.dsp.exec_cmd("app", { workspace = "name:a\"b silent" })`,
		"/setcursor example-cursor 32",
	}
	if len(got) != len(want) {
		t.Fatalf("sent commands = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("command[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestClientExit(t *testing.T) {
	t.Parallel()

	sock, cmds, mu := startFakeHypr(t, func(cmd string) string {
		if cmd == "/dispatch hl.dsp.exit()" {
			return "ok"
		}
		return "unexpected: " + cmd
	})
	client := hypripc.NewClient(sock)
	if err := client.Exit(context.Background()); err != nil {
		t.Fatalf("Exit failed: %v", err)
	}
	mu.Lock()
	got := append([]string(nil), (*cmds)...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "/dispatch hl.dsp.exit()" {
		t.Errorf("Exit commands = %q, want [/dispatch hl.dsp.exit()]", got)
	}
}

func TestClientErrors(t *testing.T) {
	t.Parallel()

	t.Run("missing socket returns ErrUnavailable", func(t *testing.T) {
		t.Parallel()
		c := hypripc.NewClient(filepath.Join(t.TempDir(), "missing.sock"))
		_, err := c.Monitors(context.Background())
		if !errors.Is(err, hypripc.ErrUnavailable) {
			t.Errorf("err = %v, want ErrUnavailable", err)
		}
	})

	t.Run("invalid JSON returns ErrProtocol", func(t *testing.T) {
		t.Parallel()
		sock, _, _ := startFakeHypr(t, func(string) string { return "{not-json" })
		c := hypripc.NewClient(sock)
		_, err := c.Version(context.Background())
		if !errors.Is(err, hypripc.ErrProtocol) {
			t.Errorf("err = %v, want ErrProtocol", err)
		}
	})

	t.Run("non-ok reload returns ErrCommandFailed", func(t *testing.T) {
		t.Parallel()
		sock, _, _ := startFakeHypr(t, func(string) string { return "syntax error in hyprland.lua" })
		c := hypripc.NewClient(sock)
		err := c.Reload(context.Background())
		if !errors.Is(err, hypripc.ErrCommandFailed) {
			t.Errorf("err = %v, want ErrCommandFailed", err)
		}
	})

	t.Run("config errors are split cleanly", func(t *testing.T) {
		t.Parallel()
		sock, _, _ := startFakeHypr(t, func(string) string { return "line 1 error\n\nline 2 error\n" })
		c := hypripc.NewClient(sock)
		errs, err := c.ConfigErrors(context.Background())
		if err != nil {
			t.Fatalf("ConfigErrors failed: %v", err)
		}
		if len(errs) != 2 || errs[0] != "line 1 error" || errs[1] != "line 2 error" {
			t.Errorf("ConfigErrors = %q, want 2 lines", errs)
		}
	})

	t.Run("canceled context fails promptly", func(t *testing.T) {
		t.Parallel()
		sock, _, _ := startFakeHypr(t, func(string) string { return "ok" })
		c := hypripc.NewClient(sock, hypripc.WithTimeout(2*time.Second))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := c.Reload(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})
}

func TestClientMidFlightCancelUnblocksRead(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})
	t.Cleanup(func() { close(unblock) })
	started := make(chan struct{}, 1)
	sock, _, _ := startFakeHypr(t, func(string) string {
		select {
		case started <- struct{}{}:
		default:
		}
		<-unblock
		return "ok"
	})

	c := hypripc.NewClient(sock, hypripc.WithTimeout(5*time.Second))
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()
	if err := c.Reload(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestSetCursorRejectsInvalidArgs(t *testing.T) {
	t.Parallel()
	c := hypripc.NewClient(filepath.Join(t.TempDir(), "unused.sock"))
	for _, tc := range []struct {
		theme string
		size  int
	}{
		{"", 24},
		{"   ", 24},
		{"cursor with space", 24},
		{"cursor\ninjected", 24},
		{"Bibata-Modern-Classic", 0},
		{"Bibata-Modern-Classic", -1},
	} {
		if err := c.SetCursor(context.Background(), tc.theme, tc.size); !errors.Is(err, hypripc.ErrCommandFailed) {
			t.Errorf("SetCursor(%q, %d) = %v, want ErrCommandFailed", tc.theme, tc.size, err)
		}
	}
}

func TestClientPlugins(t *testing.T) {
	t.Parallel()

	sock, commands, mu := startFakeHypr(t, func(cmd string) string {
		if cmd == "j/plugin list" {
			return `[{"name":"hyprimate","author":"JustinBacher","handle":"0x1234","version":"0.1","description":"WASM physics"}]`
		}
		return "ok"
	})
	c := hypripc.NewClient(sock)

	plugins, err := c.PluginList(context.Background())
	if err != nil {
		t.Fatalf("PluginList failed: %v", err)
	}
	if len(plugins) != 1 || plugins[0].Name != "hyprimate" {
		t.Fatalf("PluginList = %+v, want 1 hyprimate plugin", plugins)
	}
	if err := c.PluginLoad(context.Background(), "/home/user/.local/share/kaiki/hyprimate/hyprimate.so"); err != nil {
		t.Fatalf("PluginLoad failed: %v", err)
	}
	if err := c.PluginUnload(context.Background(), "/home/user/.local/share/kaiki/hyprimate/hyprimate.so"); err != nil {
		t.Fatalf("PluginUnload failed: %v", err)
	}
	if err := c.Eval(context.Background(), "hl.config({})"); err != nil {
		t.Fatalf("Eval failed: %v", err)
	}

	mu.Lock()
	got := append([]string(nil), (*commands)...)
	mu.Unlock()
	want := []string{
		"j/plugin list",
		"/plugin load /home/user/.local/share/kaiki/hyprimate/hyprimate.so",
		"/plugin unload /home/user/.local/share/kaiki/hyprimate/hyprimate.so",
		"/eval hl.config({})",
	}
	if len(got) != len(want) {
		t.Fatalf("commands = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("command[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestPluginPathValidation(t *testing.T) {
	t.Parallel()

	c := hypripc.NewClient(filepath.Join(t.TempDir(), "unused.sock"))
	for _, bad := range []string{"", "relative/hyprimate.so", "/tmp/bad\nline.so", "/tmp/bad\x00.so"} {
		if err := c.PluginLoad(context.Background(), bad); !errors.Is(err, hypripc.ErrCommandFailed) {
			t.Errorf("PluginLoad(%q) = %v, want ErrCommandFailed", bad, err)
		}
		if err := c.PluginUnload(context.Background(), bad); !errors.Is(err, hypripc.ErrCommandFailed) {
			t.Errorf("PluginUnload(%q) = %v, want ErrCommandFailed", bad, err)
		}
	}
}

func TestPluginListNullAndCommandError(t *testing.T) {
	t.Parallel()

	sock, _, _ := startFakeHypr(t, func(cmd string) string {
		if cmd == "j/plugin list" {
			return "null"
		}
		return "permission denied"
	})
	c := hypripc.NewClient(sock)

	plugins, err := c.PluginList(context.Background())
	if err != nil {
		t.Fatalf("PluginList(null): %v", err)
	}
	if plugins == nil || len(plugins) != 0 {
		t.Errorf("PluginList(null) = %#v, want non-nil empty slice", plugins)
	}
	if err := c.PluginLoad(context.Background(), "/tmp/hyprimate.so"); !errors.Is(err, hypripc.ErrCommandFailed) {
		t.Errorf("PluginLoad error = %v, want ErrCommandFailed", err)
	}
	if err := c.PluginUnload(context.Background(), "/tmp/hyprimate.so"); !errors.Is(err, hypripc.ErrCommandFailed) {
		t.Errorf("PluginUnload error = %v, want ErrCommandFailed", err)
	}
}

// A burst of clients fills the queue of Hyprland's socket, and the kernel then
// refuses the next one at once.
func TestAFullSocketIsTriedAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(syscall.Bind(fd, &syscall.SockaddrUnix{Name: path}), syscall.Listen(fd, 0)); err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer func() { _ = f.Close() }()
	ln, err := net.FileListener(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	const clients = 24
	var wg sync.WaitGroup
	errs := make([]error, clients)
	for i := range clients {
		wg.Go(func() {
			errs[i] = hypripc.NewClient(path).Reload(context.Background())
		})
	}
	time.Sleep(50 * time.Millisecond) // all are waiting: two at most fit the queue
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 64)
			_, _ = c.Read(buf)
			_, _ = c.Write([]byte("ok"))
			_ = c.Close()
		}
	}()
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Errorf("clients were refused: %v", err)
	}
}
