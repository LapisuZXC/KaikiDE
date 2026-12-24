package ipc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	// MaxLineBytes bounds a single NDJSON line to guard against OOM DoS.
	MaxLineBytes = 1 << 20

	staleProbeTimeout = 200 * time.Millisecond
)

// Sentinel transport errors for kaiki.sock.
var (
	ErrAlreadyRunning = errors.New("kaikid socket already active")
	ErrLineTooLong    = errors.New("ndjson line exceeds max length")
	ErrProtocol       = errors.New("ipc protocol error")
	ErrInvalidSocket  = errors.New("invalid socket path")
)

// SocketPath resolves `$XDG_RUNTIME_DIR/kaiki.sock`.
func SocketPath(runtimeDir string) (string, error) {
	if runtimeDir == "" {
		return "", fmt.Errorf("%w: XDG_RUNTIME_DIR is empty", ErrInvalidSocket)
	}
	return filepath.Join(runtimeDir, "kaiki.sock"), nil
}

// Listen binds a Unix socket only its user can reach, in place of a stale one.
func Listen(ctx context.Context, sockPath string) (net.Listener, error) {
	if sockPath == "" {
		return nil, fmt.Errorf("%w: empty socket path", ErrInvalidSocket)
	}
	if err := checkAndCleanStaleSocket(ctx, sockPath); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		return nil, fmt.Errorf("mkdir socket dir: %w", err)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("listen unix %s: %w", sockPath, err)
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(sockPath)
		return nil, fmt.Errorf("chmod socket %s: %w", sockPath, err)
	}
	return ln, nil
}

func checkAndCleanStaleSocket(ctx context.Context, sockPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(sockPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat socket %s: %w", sockPath, err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%w: %s exists and is not a unix socket", ErrInvalidSocket, sockPath)
	}
	return probeAndRemoveStale(ctx, sockPath)
}

func probeAndRemoveStale(ctx context.Context, sockPath string) error {
	d := net.Dialer{Timeout: staleProbeTimeout}
	probe, dialErr := d.DialContext(ctx, "unix", sockPath)
	if dialErr == nil {
		_ = probe.Close()
		return fmt.Errorf("%w: %s", ErrAlreadyRunning, sockPath)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Unlink socket only on ECONNREFUSED (dead stale socket); preserve EACCES/timeout errors.
	if !errors.Is(dialErr, syscall.ECONNREFUSED) && !errors.Is(dialErr, os.ErrNotExist) {
		return fmt.Errorf("probe existing socket %s: %w", sockPath, dialErr)
	}
	if err := os.Remove(sockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale socket %s: %w", sockPath, err)
	}
	return nil
}

func readBoundedLine(r *bufio.Reader, maxBytes int) ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(line)+len(chunk) > maxBytes {
			return nil, ErrLineTooLong
		}
		line = append(line, chunk...)
		if err == nil {
			return line, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) && len(line) > 0 {
			return line, nil
		}
		return nil, err
	}
}
