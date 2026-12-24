package stack

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// PortTaken is whether something listens on address.
func PortTaken(ctx context.Context, address string) bool {
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// FreeMemoryMB is the memory programs can still get without swapping.
func FreeMemoryMB() int {
	raw, _ := os.ReadFile("/proc/meminfo")
	for line := range strings.Lines(string(raw)) {
		var kb int
		if n, _ := fmt.Sscanf(line, "MemAvailable: %d kB", &kb); n == 1 {
			return kb / 1024
		}
	}
	return 0
}
