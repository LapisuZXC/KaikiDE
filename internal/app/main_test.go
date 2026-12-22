package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain points every XDG directory at a throwaway home before any test runs.
// Commands migrate the on-disk layout on start, so a test that forgot to isolate
// its environment would otherwise copy files around the developer's real home.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "kaiki-app-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for k, v := range map[string]string{
		"HOME":            home,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_STATE_HOME":  filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
		"XDG_DATA_HOME":   filepath.Join(home, ".local", "share"),
		// A bus that is not there: a test kaikid must never take the desktop's
		// org.freedesktop.Notifications. Tests that want a bus start their own.
		"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + filepath.Join(home, "no-bus"),
	} {
		if err := os.Setenv(k, v); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
