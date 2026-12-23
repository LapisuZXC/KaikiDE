package uevent

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// kernelGroup is the multicast group the kernel sends its events to; group
// 2 carries udev's processed copies.
const kernelGroup = 1

// maxMessage is larger than any uevent: the kernel builds one in a 2 KiB
// buffer plus the header.
const maxMessage = 16 << 10

type socket struct {
	file *os.File
	buf  []byte
}

// Open binds the kernel's uevent socket. It needs no privilege: the kernel
// lets any user listen to this netlink family.
func Open() (Conn, error) {
	// Non-blocking, so the file joins Go's poller and Close wakes Receive.
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, unix.NETLINK_KOBJECT_UEVENT)
	if err != nil {
		return nil, fmt.Errorf("uevent: socket: %w", err)
	}
	if err := unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: kernelGroup}); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("uevent: bind: %w", err)
	}
	return &socket{file: os.NewFile(uintptr(fd), "uevent"), buf: make([]byte, maxMessage)}, nil
}

func (s *socket) Receive() ([]byte, bool, error) {
	raw, err := s.file.SyscallConn()
	if err != nil {
		return nil, false, err
	}
	var (
		n       int
		from    unix.Sockaddr
		recvErr error
	)
	err = raw.Read(func(fd uintptr) bool {
		for {
			n, from, recvErr = unix.Recvfrom(int(fd), s.buf, 0)
			// A signal is no reason to stop listening for good.
			if !errors.Is(recvErr, unix.EINTR) {
				return !errors.Is(recvErr, unix.EAGAIN)
			}
		}
	})
	if err != nil {
		return nil, false, err
	}
	if recvErr != nil {
		return nil, false, recvErr
	}
	// The kernel's port id is 0; a user process always has its own.
	sender, ok := from.(*unix.SockaddrNetlink)
	return s.buf[:n], ok && sender.Pid == 0, nil
}

func (s *socket) Close() error { return s.file.Close() }
