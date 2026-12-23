// Package kittyipc implements a native Kitty Unix socket client (@kitty-cmd DCS frames) without spawning `kitty @`.
package kittyipc

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	dcsPrefix      = "\x1bP@kitty-cmd"
	dcsSuffix      = "\x1b\\"
	defaultTimeout = 3 * time.Second
)

// Sentinel errors for the Kitty IPC client.
var (
	ErrInvalidColor = errors.New("invalid kitty hex color")
	ErrUnavailable  = errors.New("kitty socket unavailable")
	ErrProtocol     = errors.New("kitty ipc protocol error")
	ErrRemoteFailed = errors.New("kitty remote command failed")
)

// SocketError pairs a socket path with the failure returned when applying colors.
type SocketError struct {
	Socket string
	Err    error
}

type kittyCommand struct {
	Cmd     string         `json:"cmd"`
	Version [3]int         `json:"version"`
	Payload map[string]any `json:"payload"`
}

type kittyResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// defaultPatterns are the sockets the starter kitty.conf opens, in the runtime
// directory only the user can enter. A kitty.conf from an older KaikiDE is the
// user's file and still names /tmp.
func defaultPatterns() []string {
	patterns := []string{"/tmp/kitty-kaiki*"}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		patterns = append(patterns, filepath.Join(dir, "kitty-kaiki*"))
	}
	return patterns
}

// DiscoverSockets finds and sorts deduplicated Kitty Unix sockets of the user
// uid matching glob patterns. Anyone can create a name in /tmp, so what belongs
// to another user is left out.
func DiscoverSockets(uid int, patterns ...string) []string {
	if len(patterns) == 0 {
		patterns = defaultPatterns()
	}
	seen := make(map[string]struct{})
	out := []string{}
	for _, pat := range patterns {
		matches, err := filepath.Glob(pat)
		if err != nil {
			continue
		}
		for _, m := range matches {
			if _, ok := seen[m]; ok || !isSocketOf(m, uid) {
				continue
			}
			seen[m] = struct{}{}
			out = append(out, m)
		}
	}
	slices.Sort(out)
	return out
}

// isSocketOf does not follow a symbolic link: its target may be anyone's.
func isSocketOf(path string, uid int) bool {
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Type() != os.ModeSocket {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int64(st.Uid) == int64(uid)
}

// SetColors sends `set-colors` (--all --configured) to a single Kitty Unix socket.
func SetColors(ctx context.Context, socketPath string, colors map[string]string) error {
	frame, err := prepareColorFrame(colors)
	if err != nil {
		return err
	}
	return sendFrame(ctx, socketPath, frame)
}

// BroadcastColors applies a palette in parallel across all discovered Kitty sockets.
func BroadcastColors(ctx context.Context, sockets []string, colors map[string]string) []SocketError {
	if len(sockets) == 0 {
		return nil
	}
	frame, err := prepareColorFrame(colors)
	if err != nil {
		return []SocketError{{Err: err}}
	}

	var (
		mu   sync.Mutex
		errs []SocketError
		wg   sync.WaitGroup
	)
	for _, sock := range sockets {
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			if sendErr := sendFrame(ctx, path, frame); sendErr != nil {
				mu.Lock()
				errs = append(errs, SocketError{Socket: path, Err: sendErr})
				mu.Unlock()
			}
		}(sock)
	}
	wg.Wait()
	slices.SortFunc(errs, func(a, b SocketError) int {
		return cmp.Compare(a.Socket, b.Socket)
	})
	return errs
}

func prepareColorFrame(colors map[string]string) ([]byte, error) {
	encoded, err := encodeColorMap(colors)
	if err != nil {
		return nil, err
	}
	return buildSetColorsFrame(encoded)
}

func encodeColorMap(colors map[string]string) (map[string]uint32, error) {
	out := make(map[string]uint32, len(colors))
	for name, hexStr := range colors {
		rgb, err := parseRGB24(hexStr)
		if err != nil {
			return nil, fmt.Errorf("%w: %s=%q: %w", ErrInvalidColor, name, hexStr, err)
		}
		out[name] = rgb
	}
	return out, nil
}

func parseRGB24(raw string) (uint32, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 0, ErrInvalidColor
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, ErrInvalidColor
	}
	return uint32(v), nil
}

func buildSetColorsFrame(colors map[string]uint32) ([]byte, error) {
	cmd := kittyCommand{
		Cmd:     "set-colors",
		Version: [3]int{0, 14, 2},
		Payload: map[string]any{
			"all":        true,
			"configured": true,
			"colors":     colors,
		},
	}
	body, err := json.Marshal(cmd)
	if err != nil {
		return nil, fmt.Errorf("%w: marshal command: %w", ErrProtocol, err)
	}
	var buf bytes.Buffer
	buf.Grow(len(dcsPrefix) + len(body) + len(dcsSuffix))
	buf.WriteString(dcsPrefix)
	buf.Write(body)
	buf.WriteString(dcsSuffix)
	return buf.Bytes(), nil
}

func sendFrame(ctx context.Context, socketPath string, frame []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	reqCtx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	var dialer net.Dialer
	conn, err := dialer.DialContext(reqCtx, "unix", socketPath)
	if err != nil {
		if reqCtx.Err() != nil {
			return reqCtx.Err()
		}
		return fmt.Errorf("%w: dial %s: %w", ErrUnavailable, socketPath, err)
	}
	defer func() { _ = conn.Close() }()

	raw, err := exchangeKittyConn(reqCtx, conn, frame)
	if err != nil {
		return err
	}
	return decodeKittyResponse(raw)
}

func exchangeKittyConn(ctx context.Context, conn net.Conn, frame []byte) ([]byte, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stop()

	if _, err := conn.Write(frame); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: write frame: %w", ErrProtocol, err)
	}
	if uc, ok := conn.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}

	raw, err := io.ReadAll(conn)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: read reply: %w", ErrProtocol, err)
	}
	return raw, nil
}

func decodeKittyResponse(raw []byte) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return fmt.Errorf("%w: empty reply", ErrProtocol)
	}
	body := bytes.TrimPrefix(trimmed, []byte(dcsPrefix))
	body = bytes.TrimSuffix(body, []byte(dcsSuffix))
	var resp kittyResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return fmt.Errorf("%w: decode reply: %w", ErrProtocol, err)
	}
	if !resp.OK {
		return fmt.Errorf("%w: %s", ErrRemoteFailed, resp.Error)
	}
	return nil
}
