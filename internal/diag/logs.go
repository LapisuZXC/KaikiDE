package diag

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultLogLines = 40

// LogsResult holds the log source and trailing lines for the selected service.
type LogsResult struct {
	Service string   `json:"service"`
	Source  string   `json:"source"`
	Lines   []string `json:"lines"`
}

// Logs reads hyprland.log directly from disk or queries journalctl --user for allowed services.
func (s *Service) Logs(ctx context.Context, service string, lines int) (LogsResult, error) {
	if service == "" {
		service = "hypr"
	}
	switch service {
	case "hypr", "portal", "waybar", "swaync", "fcitx5", "kaikid":
	default:
		return LogsResult{}, fmt.Errorf("%w: unknown log service %q", ErrInvalidArgument, service)
	}
	if lines <= 0 {
		lines = defaultLogLines
	}

	if service == "hypr" {
		return s.hyprLogTail(lines)
	}
	return s.journalLogs(ctx, service, lines)
}

func (s *Service) hyprLogTail(lines int) (LogsResult, error) {
	if s.runtimeDir == "" {
		return LogsResult{}, fmt.Errorf("%w: runtime dir not configured", ErrUnavailable)
	}
	sig := s.hyprSignature
	if sig == "" {
		sig = "*"
	}
	pattern := filepath.Join(s.runtimeDir, "hypr", sig, "hyprland.log")
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		return LogsResult{}, fmt.Errorf("%w: no hyprland.log matching %s", ErrNotFound, pattern)
	}

	newest := newestFile(matches)
	raw, err := os.ReadFile(filepath.Clean(newest))
	if err != nil {
		return LogsResult{}, fmt.Errorf("read %s: %w", newest, err)
	}

	all := splitNonTrailingLines(string(raw))
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return LogsResult{
		Service: "hypr",
		Source:  newest,
		Lines:   all,
	}, nil
}

func (s *Service) journalLogs(ctx context.Context, service string, lines int) (LogsResult, error) {
	if s.runner == nil {
		return LogsResult{}, fmt.Errorf("%w: command runner not configured", ErrUnavailable)
	}
	count := strconv.Itoa(lines)
	args := []string{"--user", "-n", count, "--no-pager"}
	if service == "portal" {
		args = append(args, "-u", "xdg-desktop-portal*")
	} else {
		// A program started by Hyprland has no unit, one started by systemd may
		// log under another name, and systemd's own lines about a unit carry
		// neither: "+" takes any of them.
		args = append(args, "_COMM="+service, "+", "SYSLOG_IDENTIFIER="+service,
			"+", "_SYSTEMD_USER_UNIT="+service+".service", "+", "USER_UNIT="+service+".service")
	}

	out, stderr, err := s.runner.Run(ctx, "journalctl", args...)
	if err != nil {
		if ctx.Err() != nil {
			return LogsResult{}, ctx.Err()
		}
		if errors.Is(err, exec.ErrNotFound) {
			return LogsResult{}, fmt.Errorf("%w: journalctl: %w", ErrUnavailable, err)
		}
		return LogsResult{}, fmt.Errorf("%w: journalctl: %s (%w)", ErrCommandFailed, strings.TrimSpace(stderr), err)
	}
	return LogsResult{
		Service: service,
		Source:  "journalctl --user",
		Lines:   splitNonTrailingLines(out),
	}, nil
}

func newestFile(paths []string) string {
	best := paths[0]
	bestInfo, err := os.Stat(best)
	if err != nil {
		return best
	}
	for _, p := range paths[1:] {
		info, statErr := os.Stat(p)
		if statErr == nil && info.ModTime().After(bestInfo.ModTime()) {
			best = p
			bestInfo = info
		}
	}
	return best
}

func splitNonTrailingLines(raw string) []string {
	trimmed := strings.TrimRight(raw, "\n")
	if trimmed == "" {
		return []string{}
	}
	return strings.Split(trimmed, "\n")
}
