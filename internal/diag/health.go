package diag

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// HealthReport aggregates KaikiDE session health checks.
type HealthReport struct {
	// KaikiVersion is the build version of the kaiki binary (set by the caller),
	// so a bug report names the exact commit it was built from.
	KaikiVersion       string          `json:"kaiki_version"`
	HyprVersion        string          `json:"hypr_version"`
	HyprCompat         Compat          `json:"hypr_compat"`
	KaikiSocketPresent bool            `json:"kaiki_socket_present"`
	Daemons            map[string]bool `json:"daemons"`
	Wallpaper          string          `json:"wallpaper"`
	// WineProblem is set by the caller: what is wrong with ~/.wine, if anything.
	WineProblem string `json:"wine_problem,omitempty"`
}

type procEntry struct {
	pid     int
	comm    string
	cmdline string
}

type daemonCheck struct {
	name  string
	exact bool
}

func (s *Service) expectedDaemons() []daemonCheck {
	checks := []daemonCheck{
		{name: "waybar", exact: true},
		// The KaikiDE shell: panels, the OSD and, since 0.3, the notifications.
		{name: "qs -c kaiki", exact: false},
		{name: "awww-daemon", exact: true},
		{name: "kaikid", exact: true},
	}
	if !s.clipboardOff {
		checks = append(checks, daemonCheck{name: "cliphist store", exact: false})
	}
	return checks
}

// Health gathers Hyprland, /proc daemons, kaikid socket, and awww state.
func (s *Service) Health(ctx context.Context) (HealthReport, error) {
	rep := HealthReport{
		Daemons: make(map[string]bool),
	}

	if s.hypr != nil {
		if ver, err := s.hypr.Version(ctx); err == nil {
			rep.HyprVersion = ver.Tag
		}
	}
	rep.HyprCompat = HyprCompat(rep.HyprVersion)

	if s.runtimeDir != "" {
		_, err := os.Stat(filepath.Join(s.runtimeDir, "kaiki.sock"))
		rep.KaikiSocketPresent = err == nil
	}

	procs := scanProcProcesses(s.procDir)
	for _, d := range s.expectedDaemons() {
		rep.Daemons[d.name] = hasMatchingProc(procs, d.name, d.exact)
	}

	if s.runner != nil {
		rep.Wallpaper = s.queryWallpaper(ctx)
	}
	return rep, nil
}

func (s *Service) queryWallpaper(ctx context.Context) string {
	out, stderr, err := s.runner.Run(ctx, "awww", "query")
	if err != nil {
		if msg := strings.TrimSpace(stderr); msg != "" {
			return "unavailable: " + msg
		}
		return "unavailable"
	}
	return strings.TrimSpace(out)
}

func scanProcProcesses(procDir string) []procEntry {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil
	}
	root, err := os.OpenRoot(procDir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()

	var procs []procEntry
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		commBytes, _ := root.ReadFile(filepath.Join(e.Name(), "comm"))
		cmdBytes, _ := root.ReadFile(filepath.Join(e.Name(), "cmdline"))
		cmdline := strings.TrimSpace(strings.ReplaceAll(string(cmdBytes), "\x00", " "))
		procs = append(procs, procEntry{
			pid:     pid,
			comm:    strings.TrimSpace(string(commBytes)),
			cmdline: cmdline,
		})
	}
	return procs
}

func hasMatchingProc(procs []procEntry, pattern string, exact bool) bool {
	return len(matchingPIDs(procs, pattern, exact)) > 0
}

func matchingPIDs(procs []procEntry, pattern string, exact bool) []int {
	var pids []int
	for _, p := range procs {
		if exact {
			if p.comm == pattern {
				pids = append(pids, p.pid)
			}
			continue
		}
		if strings.Contains(p.cmdline, pattern) || strings.Contains(p.comm, pattern) {
			pids = append(pids, p.pid)
		}
	}
	return pids
}
