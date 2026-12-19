package tui

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

func requireInteractiveTTY() error {
	if !isTerminalFD(os.Stdin.Fd()) || !isTerminalFD(os.Stdout.Fd()) {
		return fmt.Errorf("%w: interactive terminal (TTY) required", menu.ErrUnavailable)
	}
	return nil
}

func isTerminalFD(fd uintptr) bool {
	_, err := unix.IoctlGetTermios(int(fd), unix.TCGETS)
	return err == nil
}
