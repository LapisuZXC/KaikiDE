package metrics_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/metrics"
)

func TestDesktopAddsUpOurProcessesOnly(t *testing.T) {
	t.Parallel()
	proc := t.TempDir()
	add := func(pid, comm, cmdline string) {
		t.Helper()
		// utime 150, stime 50, 7 threads, 2 pages resident.
		stat := pid + " (" + comm + ") S 1 1 1 0 -1 0 0 0 0 0 150 50 0 0 20 0 7 0 100 4096 2 0"
		for name, text := range map[string]string{
			"comm": comm + "\n", "cmdline": cmdline, "stat": stat, "io": "rchar: 9\nread_bytes: 10\nwrite_bytes: 20\n",
		} {
			if err := os.MkdirAll(filepath.Join(proc, pid), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(proc, pid, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("10", "kaikid", "kaikid\x00")
	add("11", "kaikid", "kaikid\x00") // another one, under test
	add("12", "qs", "/usr/bin/qs\x00-c\x00kaiki\x00")
	add("13", "qs", "/usr/bin/qs\x00-c\x00other\x00")
	add("14", "waybar", "waybar\x00")
	add("15", "waybar", "waybar\x00")
	add("16", "firefox", "firefox\x00")
	add("17", "kaiki", "kaiki\x00waybar\x00lang\x00")
	add("18", "kaiki", "kaiki\x00theme\x00list\x00")
	add("19", "fcitx5", "/usr/bin/fcitx5\x00")

	now := time.Unix(0, 0)
	d := metrics.NewDesktop(proc, 10, func() time.Time { return now })
	cpu := func() map[string]float64 {
		got := map[string]float64{}
		for _, s := range d.Samples() {
			if s.Name == "kaiki_process_cpu_seconds_total" {
				got[s.Is] = s.Value
			}
			if s.Name == "kaiki_process_written_bytes_total" && s.Is == "waybar" && s.Value != 40 {
				t.Errorf("waybar wrote %v, want 40", s.Value)
			}
		}
		return got
	}
	got := cpu()
	if len(got) != 5 || got["waybar-buttons"] != 2 || got["fcitx5"] != 2 || got["kaikid"] != 2 || got["shell"] != 2 || got["waybar"] != 4 {
		t.Errorf("CPU = %v, want kaikid, shell, waybar-buttons and fcitx5 2, waybar 4", got)
	}

	// A process that starts later is found at the next scan, not at once.
	add("17", "Hyprland", "Hyprland\x00")
	if got := cpu(); got["hyprland"] != 0 {
		t.Errorf("hyprland = %v before the next scan", got["hyprland"])
	}
	now = now.Add(time.Minute)
	if got := cpu(); got["hyprland"] != 2 {
		t.Errorf("hyprland = %v after the next scan, want 2", got["hyprland"])
	}
}
