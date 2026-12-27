package theme_test

import (
	"context"
	"image"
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
	other  string // of the theme kage
}

// newCopyDesk has a theme with a wallpaper of 650x320 and one of 200x110.
func newCopyDesk(t *testing.T, limit int64, mons ...hypripc.Monitor) copyDesk {
	t.Helper()
	home := t.TempDir()
	data := filepath.Join(home, "data")
	d := copyDesk{
		hypr:   &fakeHypr{monitors: mons},
		runner: &fakeRunner{},
		cache:  filepath.Join(home, "cache"),
		big:    filepath.Join(data, "wallpapers", "yomi", "a-big.png"),
		small:  filepath.Join(data, "wallpapers", "yomi", "b-small.png"),
		other:  filepath.Join(data, "wallpapers", "kage", "c-other.png"),
	}
	for path, size := range map[string]image.Point{d.big: {X: 650, Y: 320}, d.small: {X: 200, Y: 110}, d.other: {X: 400, Y: 200}} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		writePNG(t, path, image.NewNRGBA(image.Rectangle{Max: size}))
	}
	d.svc = newWithBaseThemes(t, theme.Deps{
		HomeDir: home, DataDir: data, CacheDir: d.cache,
		StateFile:          filepath.Join(home, "theme.json"),
		WaylandDisplay:     "wayland-1",
		Hypr:               d.hypr,
		Runner:             d.runner,
		LookPath:           func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		WallpaperCopiesMax: limit,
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

// noLimit is the default one, far above what these pictures take.
const noLimit = 0

func (d copyDesk) names(t *testing.T) string {
	t.Helper()
	var out []string
	for _, path := range d.copies(t) {
		name, _, _ := strings.Cut(filepath.Base(path), ".")
		out = append(out, filepath.Base(filepath.Dir(path))+"/"+name)
	}
	return strings.Join(out, " ")
}

func TestAWallpaperIsShownFromItsCopy(t *testing.T) {
	d := newCopyDesk(t, noLimit, screen(192, 108))
	if got := d.shown(t, d.big); got != d.big {
		t.Fatalf("without a copy awww got %q", got)
	}
	d.prepare(t, 2)
	// 220 x 108 covers the screen; the file is a header and the plain pixels.
	raw, err := os.ReadFile(d.shown(t, d.big))
	if err != nil {
		t.Fatal(err)
	}
	head, pixels, _ := strings.Cut(string(raw), "ENDHDR\n")
	if !strings.HasPrefix(head, "P7\nWIDTH 220\nHEIGHT 108\nDEPTH 4\n") || len(pixels) != 220*108*4 {
		t.Errorf("copy has the header %q and %d bytes of pixels", head, len(pixels))
	}
	if got := d.shown(t, d.small); !strings.HasPrefix(got, d.cache) {
		t.Errorf("a wallpaper close to the screen's size was shown from %q", got)
	}
	d.prepare(t, 0)
}

func TestASmallWallpaperIsNotEnlarged(t *testing.T) {
	d := newCopyDesk(t, noLimit, screen(1920, 1080))
	d.prepare(t, 2)
	raw, err := os.ReadFile(d.shown(t, d.small))
	if err != nil || !strings.HasPrefix(string(raw), "P7\nWIDTH 200\nHEIGHT 110\n") {
		t.Errorf("copy = %.30q (%v), want the wallpaper's own size", raw, err)
	}
}

func TestAThemeSwitchShowsTheCopy(t *testing.T) {
	d := newCopyDesk(t, noLimit, screen(192, 108))
	if err := d.svc.SaveState(theme.State{Theme: "yomi", Wallpapers: map[string]string{"kage": d.other}}); err != nil {
		t.Fatal(err)
	}
	d.prepare(t, 3)
	if _, err := d.svc.Apply(context.Background(), "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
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
	d := newCopyDesk(t, noLimit, screen(160, 90), turned)
	d.prepare(t, 2)
	if got := d.names(t); got != "160x192/a-big 160x192/b-small" {
		t.Errorf("copies = %s", got)
	}
}

func TestAReplacedWallpaperGetsANewCopyAndADeletedOneLosesIt(t *testing.T) {
	d := newCopyDesk(t, noLimit, screen(192, 108))
	d.prepare(t, 2)
	old := d.copies(t)[0]
	if err := os.Chtimes(d.big, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := d.shown(t, d.big); got != d.big {
		t.Errorf("a replaced wallpaper was shown from the old copy %q", got)
	}
	d.prepare(t, 1)
	if got := d.copies(t); len(got) != 2 || got[0] == old {
		t.Errorf("copies = %v, want the new one in place of the old", got)
	}
	d.shown(t, d.small)
	if err := os.Remove(d.big); err != nil {
		t.Fatal(err)
	}
	d.prepare(t, 0)
	if got := d.names(t); got != "192x108/b-small" {
		t.Errorf("copies = %s, want none of the deleted wallpaper", got)
	}
}

func TestAnotherScreenKeepsTheCopiesOfTheFirst(t *testing.T) {
	d := newCopyDesk(t, noLimit, screen(192, 108))
	d.prepare(t, 2)
	d.hypr.monitors = []hypripc.Monitor{screen(256, 144)}
	d.prepare(t, 2)
	if got := d.copies(t); len(got) != 4 {
		t.Errorf("copies = %v, want those of both screens", got)
	}
}

func TestTheCopiesStayWithinTheirLimit(t *testing.T) {
	// Room for one: a-big takes 220*108*4 bytes, b-small 197*108*4.
	d := newCopyDesk(t, 100_000, screen(192, 108))
	d.shown(t, d.small)
	d.prepare(t, 1)
	if got := d.names(t); got != "192x108/b-small" {
		t.Fatalf("copies = %s, want the wallpaper in use", got)
	}
	d.prepare(t, 0) // and it is not made and dropped again each time
	d.shown(t, d.big)
	d.prepare(t, 1)
	if got := d.names(t); got != "192x108/a-big" {
		t.Errorf("copies = %s, want the wallpaper in use", got)
	}
}

func TestADamagedWallpaperDoesNotStopTheOthers(t *testing.T) {
	d := newCopyDesk(t, noLimit, screen(192, 108))
	bad := filepath.Join(filepath.Dir(d.big), "0-bad.png")
	raw := writePNG(t, bad, image.NewNRGBA(image.Rect(0, 0, 650, 320)))
	if err := os.Truncate(bad, int64(len(raw)/2)); err != nil {
		t.Fatal(err)
	}
	if n, err := d.svc.PrepareWallpapers(context.Background()); n != 2 || err == nil {
		t.Errorf("PrepareWallpapers = (%d, %v), want two copies and an error", n, err)
	}
}

func TestAThemeWithoutWallpapersNeedsNoCopies(t *testing.T) {
	d := newCopyDesk(t, noLimit, screen(192, 108))
	for _, path := range []string{d.big, d.small} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	d.prepare(t, 0)
}
