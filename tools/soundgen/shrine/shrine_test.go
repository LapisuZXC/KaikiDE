package shrine_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/tools/soundgen/shrine"
)

// committedTheme is the rendered theme in the repository.
const committedTheme = "../../../configs/sounds/kaiki-shrine"

func TestEverySoundFitsItsClass(t *testing.T) {
	// Length budgets in seconds (to -45 dBFS) and loudness targets in dBFS.
	budget := map[shrine.Class][2]float64{
		shrine.Frequent: {0.25, -30},
		shrine.Ordinary: {0.5, -25},
		shrine.Alert:    {0.9, -21},
		shrine.Rare:     {2.5, -25},
	}
	seen := map[string]bool{}
	sounds := shrine.Sounds()
	if len(sounds) != 20 {
		t.Errorf("%d sounds, want 20", len(sounds))
	}
	for _, s := range sounds {
		t.Run(s.Name, func(t *testing.T) {
			t.Parallel()
			out := s.Render()
			want := budget[s.Class]
			if d := out.Duration(1, -45); d > want[0] {
				t.Errorf("lasts %.3f s, over the class budget of %v s", d, want[0])
			}
			peak := 20 * math.Log10(out.Peak())
			loud := 20 * math.Log10(out.Loudness())
			if peak > -2.99 {
				t.Errorf("peak = %.2f dBFS, over the -3 dBFS ceiling", peak)
			}
			// At the target, unless the ceiling held a spiky sound below it.
			if math.Abs(loud-want[1]) > 0.05 && peak < -3.01 {
				t.Errorf("loudness = %.2f dBFS, want %v", loud, want[1])
			}
			if last := out.L[len(out.L)-1]; last != 0 {
				t.Errorf("ends at %v, want a fade to silence", last)
			}
		})
		if seen[s.Name] || seen[s.Key] {
			t.Errorf("%s (%s) is listed twice", s.Name, s.Key)
		}
		seen[s.Name], seen[s.Key] = true, true
	}
}

// The battery sounds were approved at the alert level with no boost, and
// the screenshot as an ordinary event.
func TestApprovedClasses(t *testing.T) {
	want := map[string]shrine.Class{
		"battery-caution":     shrine.Alert,
		"battery-low":         shrine.Alert,
		"dialog-warning":      shrine.Alert,
		"screen-capture":      shrine.Ordinary,
		"audio-volume-change": shrine.Frequent,
		"desktop-login":       shrine.Rare,
	}
	for _, s := range shrine.Sounds() {
		if c, ok := want[s.Name]; ok && s.Class != c {
			t.Errorf("%s has class %d, want %d", s.Name, s.Class, c)
		}
		delete(want, s.Name)
	}
	for name := range want {
		t.Errorf("no sound named %s", name)
	}
}

func TestWriteMakesAFreedesktopTheme(t *testing.T) {
	dir, total, err := shrine.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dir) != "kaiki-shrine" {
		t.Errorf("theme directory = %s, want .../kaiki-shrine", dir)
	}
	index, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "index.theme")))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"[Sound Theme]", "Inherits=freedesktop", "Directories=stereo", "[stereo]", "OutputProfile=stereo"} {
		if !strings.Contains(string(index), line+"\n") {
			t.Errorf("index.theme lacks %q", line)
		}
	}
	manifest, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "sources.sha256")))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(manifest)), "\n")
	if len(lines) != 21 {
		t.Fatalf("manifest lists %d files, want index.theme and 20 sounds", len(lines))
	}
	size := len(manifest)
	for _, line := range lines {
		sum, rel, ok := strings.Cut(line, "  ")
		if !ok {
			t.Fatalf("manifest line %q is not `<hash>  <path>`", line)
		}
		data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, rel))) //nolint:gosec // G703: a name from the manifest the test just wrote
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != sum {
			t.Errorf("%s: hash %s, manifest says %s", rel, got, sum)
		}
		size += len(data)
	}
	if total != size {
		t.Errorf("Write reported %d bytes, the files hold %d", total, size)
	}
}

// The committed files must be what the generator renders now: a change to
// the synthesis needs `make sounds`. Floating-point results can differ in
// the last bit between CPU architectures, so only the one CI runs on is
// held to the exact bytes.
func TestCommittedThemeIsCurrent(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("byte-exact renders are only pinned on amd64")
	}
	for _, f := range shrine.Files() {
		got, err := os.ReadFile(filepath.Join(committedTheme, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatalf("%v (run `make sounds`)", err)
		}
		if !bytes.Equal(got, f.Data) {
			t.Errorf("%s is stale: run `make sounds`", f.Path)
		}
	}
}
