package hypripc

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

const defaultTimeout = 3 * time.Second

// Sentinel errors for Hyprland IPC transport and protocol handling.
var (
	ErrUnavailable   = errors.New("hyprland ipc unavailable")
	ErrProtocol      = errors.New("hyprland ipc protocol error")
	ErrCommandFailed = errors.New("hyprland command failed")
)

// Option configures the Hyprland IPC Client.
type Option func(*Client)

// WithTimeout sets the upper timeout bound for a single Hyprland socket request.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// Client sends requests to Hyprland 0.57 .socket.sock.
type Client struct {
	socketPath string
	timeout    time.Duration
}

// SocketPath resolves the Hyprland socket path from session environment variables.
func SocketPath(runtimeDir, signature string) (string, error) {
	if runtimeDir == "" || signature == "" {
		return "", fmt.Errorf("%w: missing XDG_RUNTIME_DIR or HYPRLAND_INSTANCE_SIGNATURE", ErrUnavailable)
	}
	return filepath.Join(runtimeDir, "hypr", signature, ".socket.sock"), nil
}

// NewClient creates a Client targeting the given Unix socket path.
func NewClient(socketPath string, opts ...Option) *Client {
	c := &Client{
		socketPath: socketPath,
		timeout:    defaultTimeout,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Version queries Hyprland version metadata (`j/version`).
func (c *Client) Version(ctx context.Context) (VersionInfo, error) {
	var out VersionInfo
	if err := c.queryJSON(ctx, "j/version", &out); err != nil {
		return VersionInfo{}, err
	}
	return out, nil
}

// Monitors queries connected monitors (`j/monitors`).
func (c *Client) Monitors(ctx context.Context) ([]Monitor, error) {
	var out []Monitor
	if err := c.queryJSON(ctx, "j/monitors", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Clients queries open windows (`j/clients`).
func (c *Client) Clients(ctx context.Context) ([]ClientInfo, error) {
	var out []ClientInfo
	if err := c.queryJSON(ctx, "j/clients", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Layers queries wlr-layer-shell surfaces (`j/layers`) and returns a normalized sorted slice.
func (c *Client) Layers(ctx context.Context) ([]LayerSurface, error) {
	var raw map[string]struct {
		Levels map[string][]struct {
			Address   string `json:"address"`
			X         int    `json:"x"`
			Y         int    `json:"y"`
			W         int    `json:"w"`
			H         int    `json:"h"`
			Namespace string `json:"namespace"`
		} `json:"levels"`
	}
	if err := c.queryJSON(ctx, "j/layers", &raw); err != nil {
		return nil, err
	}

	surfaces := []LayerSurface{}
	for mon, info := range raw {
		for lvlKey, items := range info.Levels {
			lvlNum, _ := strconv.Atoi(lvlKey)
			lvlName := layerLevelName(lvlKey)
			for _, it := range items {
				surfaces = append(surfaces, LayerSurface{
					Monitor:   mon,
					Level:     lvlNum,
					LevelName: lvlName,
					Address:   it.Address,
					X:         it.X,
					Y:         it.Y,
					W:         it.W,
					H:         it.H,
					Namespace: it.Namespace,
				})
			}
		}
	}

	slices.SortFunc(surfaces, func(a, b LayerSurface) int {
		if n := cmp.Compare(a.Monitor, b.Monitor); n != 0 {
			return n
		}
		if n := cmp.Compare(a.Level, b.Level); n != 0 {
			return n
		}
		return cmp.Compare(a.Namespace, b.Namespace)
	})
	return surfaces, nil
}

// Binds queries active keybindings (`j/binds`).
func (c *Client) Binds(ctx context.Context) ([]Bind, error) {
	var out []Bind
	if err := c.queryJSON(ctx, "j/binds", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ActiveWorkspace queries the active workspace (`j/activeworkspace`).
func (c *Client) ActiveWorkspace(ctx context.Context) (Workspace, error) {
	var out Workspace
	if err := c.queryJSON(ctx, "j/activeworkspace", &out); err != nil {
		return Workspace{}, err
	}
	return out, nil
}

// ConfigErrors queries current Hyprland config errors (`/configerrors`).
func (c *Client) ConfigErrors(ctx context.Context) ([]string, error) {
	raw, err := c.send(ctx, "/configerrors")
	if err != nil {
		return nil, err
	}
	errs := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			errs = append(errs, trimmed)
		}
	}
	return errs, nil
}

// Reload reloads the Hyprland configuration (`/reload`).
func (c *Client) Reload(ctx context.Context) error {
	return c.expectOK(ctx, "/reload")
}

// FocusWorkspace switches focus to the given workspace via the Hyprland 0.57 Lua dispatcher.
func (c *Client) FocusWorkspace(ctx context.Context, id int) error {
	return c.expectOK(ctx, "/dispatch "+formatFocusWorkspaceLua(id))
}

// FocusWindow focuses a window by its address, switching to its workspace.
func (c *Client) FocusWindow(ctx context.Context, address string) error {
	if !windowAddress.MatchString(address) {
		return fmt.Errorf("%w: invalid window address %q", ErrCommandFailed, address)
	}
	return c.expectOK(ctx, "/dispatch hl.dsp.focus("+formatWindowSelectorLua(address)+")")
}

// CloseWindow asks a window to close, as its close button would.
func (c *Client) CloseWindow(ctx context.Context, address string) error {
	if !windowAddress.MatchString(address) {
		return fmt.Errorf("%w: invalid window address %q", ErrCommandFailed, address)
	}
	return c.expectOK(ctx, "/dispatch hl.dsp.window.close("+formatWindowSelectorLua(address)+")")
}

// Exec executes a shell command in Hyprland via the `hl.dsp.exec_cmd` Lua dispatcher.
func (c *Client) Exec(ctx context.Context, cmd string) error {
	return c.expectOK(ctx, "/dispatch "+formatExecCmdLua(cmd))
}

// ExecOn is Exec for a program whose window opens on workspace, a selector such
// as "3" or "name:web", without taking the focus there.
func (c *Client) ExecOn(ctx context.Context, cmd, workspace string) error {
	return c.expectOK(ctx, "/dispatch "+formatExecOnLua(cmd, workspace))
}

// Exit terminates the active Hyprland session via `hl.dsp.exit()`.
func (c *Client) Exit(ctx context.Context) error {
	return c.expectOK(ctx, "/dispatch hl.dsp.exit()")
}

// SetCursor applies a cursor theme and size in the live Hyprland session (`/setcursor`).
func (c *Client) SetCursor(ctx context.Context, theme string, size int) error {
	if strings.TrimSpace(theme) == "" || strings.ContainsAny(theme, " \t\r\n") || size <= 0 {
		return fmt.Errorf("%w: invalid cursor theme %q or size %d", ErrCommandFailed, theme, size)
	}
	return c.expectOK(ctx, fmt.Sprintf("/setcursor %s %d", theme, size))
}

// PluginList lists loaded Hyprland plugins (`j/plugin list`).
func (c *Client) PluginList(ctx context.Context) ([]PluginInfo, error) {
	var out []PluginInfo
	if err := c.queryJSON(ctx, "j/plugin list", &out); err != nil {
		return nil, err
	}
	if out == nil {
		return []PluginInfo{}, nil
	}
	return out, nil
}

// PluginLoad loads a Hyprland plugin by absolute path (`/plugin load <path>`).
func (c *Client) PluginLoad(ctx context.Context, path string) error {
	clean, err := validatePluginPath(path)
	if err != nil {
		return err
	}
	return c.expectOK(ctx, "/plugin load "+clean)
}

// PluginUnload unloads a Hyprland plugin by absolute path (`/plugin unload <path>`).
func (c *Client) PluginUnload(ctx context.Context, path string) error {
	clean, err := validatePluginPath(path)
	if err != nil {
		return err
	}
	return c.expectOK(ctx, "/plugin unload "+clean)
}

// Eval runs Lua in the live session (`/eval <lua>`). What it configures lasts until the next reload.
func (c *Client) Eval(ctx context.Context, lua string) error {
	return c.expectOK(ctx, "/eval "+lua)
}

func validatePluginPath(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n\x00") {
		return "", fmt.Errorf("%w: invalid plugin path %q", ErrCommandFailed, path)
	}
	return filepath.Clean(path), nil
}

func (c *Client) queryJSON(ctx context.Context, cmd string, dst any) error {
	raw, err := c.send(ctx, cmd)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%w: decode %s: %w", ErrProtocol, cmd, err)
	}
	return nil
}

func (c *Client) expectOK(ctx context.Context, cmd string) error {
	raw, err := c.send(ctx, cmd)
	if err != nil {
		return err
	}
	reply := strings.TrimSpace(string(raw))
	if reply != "ok" {
		return fmt.Errorf("%w: %s: %s", ErrCommandFailed, cmd, reply)
	}
	return nil
}

// dialRetry is how soon a full socket is tried again.
const dialRetry = 5 * time.Millisecond

// dial connects to Hyprland. It answers one client at a time and queues few: a
// full queue refuses the next one at once, which only means "in a moment".
func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	var dialer net.Dialer
	for {
		conn, err := dialer.DialContext(ctx, "unix", c.socketPath)
		if !errors.Is(err, syscall.EAGAIN) {
			return conn, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(dialRetry):
		}
	}
}

func (c *Client) send(ctx context.Context, cmd string) (_ []byte, err error) {
	ctx, op := trace.Start(ctx, "hyprland", verb(cmd))
	defer func() { op.End(err) }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.socketPath == "" {
		return nil, fmt.Errorf("%w: empty socket path", ErrUnavailable)
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	conn, err := c.dial(reqCtx)
	if err != nil {
		if reqCtx.Err() != nil {
			return nil, reqCtx.Err()
		}
		return nil, fmt.Errorf("%w: dial %s: %w", ErrUnavailable, c.socketPath, err)
	}
	defer func() { _ = conn.Close() }()

	return exchangeConn(reqCtx, conn, cmd)
}

func exchangeConn(ctx context.Context, conn net.Conn, cmd string) ([]byte, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopCancel()

	if _, err := io.WriteString(conn, cmd); err != nil {
		return nil, classifyIOErr(ctx, "write", cmd, err)
	}
	if uc, ok := conn.(*net.UnixConn); ok {
		// Close only the write half so the server immediately reads EOF and sends its reply.
		_ = uc.CloseWrite()
	}

	data, err := io.ReadAll(conn)
	if err != nil {
		return nil, classifyIOErr(ctx, "read", cmd, err)
	}
	return data, nil
}

func classifyIOErr(ctx context.Context, op, cmd string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %s %s: %w", ErrProtocol, op, cmd, err)
}

func layerLevelName(level string) string {
	switch level {
	case "0":
		return "BACKGROUND"
	case "1":
		return "BOTTOM"
	case "2":
		return "TOP"
	case "3":
		return "OVERLAY"
	default:
		return level
	}
}

// verb is the command without its arguments, which can hold paths and titles.
func verb(cmd string) string {
	_, name, _ := strings.Cut(cmd, "/")
	name, _, _ = strings.Cut(name, " ")
	return name
}
