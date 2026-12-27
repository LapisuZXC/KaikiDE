package theme_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type copyDesk struct {
	svc    *theme.Service
	hypr   *fakeHypr
	runner *fakeRunner
	cache  string
	big    string
	small  string
}

func newCopyDesk(t *testing.T, mons ...hypripc.Monitor) copyDesk {
	t.Helper()
	home := t.TempDir()
	data := filepath.Join(home, "data")
	d := copyDesk{
		hypr:   &fakeHypr{monitors: mons},
		runner: &fakeRunner{},
		cache:  filepath.Join(home, "cache"),
		big:    filepath.Join(data, "wallpapers", "yomi", "a-big.png"),
		small:  filepath.Join(data, "wallpapers", "yomi", "b-small.png"),
	}
	if err := os.MkdirAll(filepath.Dir(d.big), 0o750); err != nil {
		t.Fatal(err)
	}
	writePNG(t, d.big, image.NewNRGBA(image.Rect(0, 0, 650, 320)))
	writePNG(t, d.small, image.NewNRGBA(image.Rect(0, 0, 200, 110)))
	d.svc = newWithBaseThemes(t, theme.Deps{
		HomeDir: home, DataDir: data, CacheDir: d.cache,
		StateFile:      filepath.Join(home, "theme.json"),
		WaylandDisplay: "wayland-1",
		Hypr:           d.hypr,
		Runner:         d.runner,
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	if err := d.svc.SaveState(theme.State{Theme: "yomi"}); err != nil {
		t.Fatal(err)
	}
	return d
}

func (d copyDesk) prepare(t *testing.T, want int) {
	t.Helper()
	if n, err := d.svc.PrepareWallpapers(context.Background()); err != nil || n != want {
		t.Fatalf("PrepareWallpapers = (%d, %v), want %d", n, err, want)
	}
}

func (d copyDesk) copies(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(d.cache, "wallpapers", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// shown sets a wallpaper and returns the file awww was given.
func (d copyDesk) shown(t *testing.T, path string) string {
	t.Helper()
	res, err := d.svc.SetWallpaper(context.Background(), path, true)
	if err != nil || res.Path != path {
		t.Fatalf("SetWallpaper = (%+v, %v), want the wallpaper's own path", res, err)
	}
	if got := d.svc.LoadState().Wallpapers["yomi"]; got != path {
		t.Fatalf("saved wallpaper = %q, want %q", got, path)
	}
	d.runner.mu.Lock()
	defer d.runner.mu.Unlock()
	return d.runner.calls[len(d.runner.calls)-1][2]
}

func screen(w, h int) hypripc.Monitor { return hypripc.Monitor{Width: w, Height: h} }

func TestALargeWallpaperIsShownFromItsCopy(t *testing.T) {
	d := newCopyDesk(t, screen(192, 108))
	if got := d.shown(t, d.big); got != d.big {
		t.Fatalf("without a copy awww got %q", got)
	}
	d.prepare(t, 1)
	got := d.shown(t, d.big)
	if !strings.HasPrefix(got, filepath.Join(d.cache, "wallpapers", "192x108", "a-big.")) {
		t.Fatalf("awww got %q, want the copy", got)
	}
	raw, err := os.ReadFile(got) //nolint:gosec // a file of the test's own folder
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 219 || cfg.Height != 108 {
		t.Errorf("copy is %dx%d (%v), want 219x108: it covers the screen", cfg.Width, cfg.Height, err)
	}
	if got := d.shown(t, d.small); got != d.small {
		t.Errorf("a wallpaper of the screen's size was shown from %q", got)
	}
	d.prepare(t, 0)
}

func TestAThemeSwitchShowsTheCopy(t *testing.T) {
	d := newCopyDesk(t, screen(192, 108))
	d.shown(t, d.big)
	d.prepare(t, 1)
	if _, err := d.svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	d.runner.mu.Lock()
	defer d.runner.mu.Unlock()
	last := ""
	for _, c := range d.runner.calls {
		if c[0] == "awww" {
			last = c[2]
		}
	}
	if !strings.HasPrefix(last, d.cache) {
		t.Errorf("the switch gave awww %q, want the copy", last)
	}
}

func TestACopyCoversEveryScreenAndATurnedOne(t *testing.T) {
	turned := screen(192, 108)
	turned.Transform = 1
	d := newCopyDesk(t, screen(160, 90), turned)
	d.prepare(t, 1)
	if got := d.copies(t); len(got) != 1 || filepath.Base(filepath.Dir(got[0])) != "160x192" {
		t.Errorf("copies = %v, want one for 160x192", got)
	}
}

func TestAReplacedWallpaperGetsANewCopyAndADeletedOneLosesIt(t *testing.T) {
	d := newCopyDesk(t, screen(192, 108))
	d.prepare(t, 1)
	old := d.copies(t)[0]
	if err := os.Chtimes(d.big, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := d.shown(t, d.big); got != d.big {
		t.Errorf("a replaced wallpaper was shown from the old copy %q", got)
	}
	d.prepare(t, 1)
	if got := d.copies(t); len(got) != 1 || got[0] == old {
		t.Errorf("copies = %v, want only the new one", got)
	}
	d.shown(t, d.small)
	if err := os.Remove(d.big); err != nil {
		t.Fatal(err)
	}
	d.prepare(t, 0)
	if got := d.copies(t); len(got) != 0 {
		t.Errorf("copies of a deleted wallpaper are left: %v", got)
	}
}

func TestAnotherScreenKeepsTheCopiesOfTheFirst(t *testing.T) {
	d := newCopyDesk(t, screen(192, 108))
	d.prepare(t, 1)
	d.hypr.monitors = []hypripc.Monitor{screen(256, 144)}
	d.prepare(t, 1)
	if got := d.copies(t); len(got) != 2 {
		t.Errorf("copies = %v, want one for each screen", got)
	}
}

func TestADamagedWallpaperDoesNotStopTheOthers(t *testing.T) {
	d := newCopyDesk(t, screen(192, 108))
	bad := filepath.Join(filepath.Dir(d.big), "0-bad.png")
	raw := writePNG(t, bad, image.NewNRGBA(image.Rect(0, 0, 650, 320)))
	if err := os.Truncate(bad, int64(len(raw)/2)); err != nil {
		t.Fatal(err)
	}
	if n, err := d.svc.PrepareWallpapers(context.Background()); n != 1 || err == nil {
		t.Errorf("PrepareWallpapers = (%d, %v), want one copy and an error", n, err)
	}
}

func TestAThemeWithoutWallpapersNeedsNoCopies(t *testing.T) {
	d := newCopyDesk(t, screen(192, 108))
	for _, path := range []string{d.big, d.small} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	d.prepare(t, 0)
}
