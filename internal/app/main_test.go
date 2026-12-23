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
		// No sound themes and players that do nothing: a test kaikid must
		// never make a noise on the developer's machine. Tests that want a
		// sound install their own theme and a player that logs.
		// No kaikid here either: a command under test that calls the daemon
		// (a volume key asks it for a sound) must not reach the live one.
		"XDG_RUNTIME_DIR": filepath.Join(home, "run"),
		"XDG_DATA_DIRS":   filepath.Join(home, "no-share"),
		"PATH":            silentPlayers(home) + string(os.PathListSeparator) + os.Getenv("PATH"),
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

// silentPlayers returns a directory whose pw-play and paplay exit at once.
func silentPlayers(home string) string {
	dir := filepath.Join(home, "silent-bin")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, name := range []string{"pw-play", "paplay"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil { //nolint:gosec // G306: the stub must be executable.
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	return dir
}
