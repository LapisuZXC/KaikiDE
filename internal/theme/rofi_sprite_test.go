package theme_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func red() color.NRGBA { return color.NRGBA{R: 200, A: 255} }

type launcher struct {
	home string
	svc  *theme.Service
}

// newLauncher has a theme "mine" with the given logo file; "" writes none.
func newLauncher(t *testing.T, logo, fastfetch string) launcher {
	t.Helper()
	l := launcher{home: t.TempDir()}
	data := filepath.Join(l.home, ".local", "share", "kaiki")
	writeUnder(t, filepath.Join(l.home, ".config", "kaiki", "themes", "mine.json"),
		`{"id": "mine", "extends": "kage", "label": "Mine", "fastfetch": `+fastfetch+`}`)
	writeUnder(t, filepath.Join(data, "wallpapers", "mine", "a.png"), "a")
	writeUnder(t, filepath.Join(data, "wallpapers", "mine", "b.png"), "b")
	if logo != "" {
		writeUnder(t, filepath.Join(data, "logos", "mine.png"), logo)
	}
	if err := os.MkdirAll(filepath.Join(l.home, ".config", "rofi"), 0o750); err != nil {
		t.Fatal(err)
	}
	l.svc = theme.New(theme.Deps{
		HomeDir: l.home, DataDir: data,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	})
	l.apply(t)
	return l
}

func (l launcher) apply(t *testing.T) {
	t.Helper()
	if _, err := l.svc.Apply(context.Background(), "mine", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
}

func (l launcher) spriteFile() string {
	return filepath.Join(l.home, ".config", "rofi", "kaiki-sprite.png")
}

func (l launcher) banner(t *testing.T) string {
	t.Helper()
	for line := range strings.Lines(readFileStr(t, filepath.Join(l.home, ".config", "rofi", "theme.rasi"))) {
		if strings.Contains(line, "banner-image:") {
			return line
		}
	}
	t.Fatal("theme.rasi has no banner-image")
	return ""
}

func (l launcher) sprite(t *testing.T) (image.Image, image.Rectangle) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader([]byte(readFileStr(t, l.spriteFile()))))
	if err != nil {
		t.Fatal(err)
	}
	ink := image.Rectangle{Min: img.Bounds().Max}
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
				ink.Min = image.Pt(min(ink.Min.X, x), min(ink.Min.Y, y))
				ink.Max = image.Pt(max(ink.Max.X, x+1), max(ink.Max.Y, y+1))
			}
		}
	}
	return img, ink
}

// logoPNG is a red block of w×h with an empty margin around it.
func logoPNG(t *testing.T, w, h, margin int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w+2*margin, h+2*margin))
	for y := range h {
		for x := range w {
			img.SetNRGBA(margin+x, margin+y, red())
		}
	}
	return pngBytes(t, img)
}

// Whatever its size, the sprite is whole, centered and as large as its box, and
// the space below it is free for the buttons.
func TestTheLauncherShowsTheSprite(t *testing.T) {
	t.Parallel()
	for name, size := range map[string]image.Point{
		"pixel art": {16, 16}, "tall": {200, 500}, "wide": {500, 200}, "huge": {2400, 1800},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLauncher(t, logoPNG(t, size.X, size.Y, 7), `{"logo": "mine.png"}`)
			if got := l.banner(t); !strings.Contains(got, l.spriteFile()+`", width)`) {
				t.Fatalf("banner = %s, want the sprite", got)
			}
			img, ink := l.sprite(t)
			width := img.Bounds().Dx()
			if left, right := ink.Min.X, width-ink.Max.X; left-right > 1 || right-left > 1 {
				t.Errorf("gaps left %d and right %d, want it centered", left, right)
			}
			if share := max(ink.Dx(), ink.Dy()) * 100 / width; share < 82 || share > 85 {
				t.Errorf("the sprite takes %d%% of the width, want about 84%%", share)
			}
			if got, want := ink.Dx()*size.Y, ink.Dy()*size.X; got*100 < want*98 || got*100 > want*102 {
				t.Errorf("sprite is %v for a logo of %v, want the same proportions", ink.Size(), size)
			}
			if ink.Max.Y > width {
				t.Errorf("the sprite ends at %d of a panel %d wide, over the buttons", ink.Max.Y, width)
			}
			if width > 1300 {
				t.Errorf("canvas is %d wide, want a large logo scaled down", width)
			}
		})
	}
}

func TestTheLauncherSpriteFollowsTheTint(t *testing.T) {
	t.Parallel()
	l := newLauncher(t, logoPNG(t, 400, 400, 0), `{"logo": "mine.png", "tint": true}`)
	img, ink := l.sprite(t)
	if got := color.NRGBAModel.Convert(img.At(ink.Min.X+5, ink.Min.Y+5)); got == color.Color(red()) {
		t.Errorf("color = %v, want the accent and not the logo's own", got)
	}
}

func TestALauncherWithoutASpriteShowsTheWallpaper(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ logo, fastfetch string }{
		"no logo": {"", `{"logo": ""}`},
		"missing": {"", `{"logo": "mine.png"}`},
		"broken":  {"not a png", `{"logo": "mine.png"}`},
		"empty":   {pngBytes(t, image.NewNRGBA(image.Rect(0, 0, 8, 8))), `{"logo": "mine.png"}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := newLauncher(t, tc.logo, tc.fastfetch).banner(t); !strings.Contains(got, "a.png") {
				t.Errorf("banner = %s, want the wallpaper", got)
			}
		})
	}
}

func TestALogoTakenAwayTakesTheSpriteWithIt(t *testing.T) {
	t.Parallel()
	l := newLauncher(t, logoPNG(t, 400, 400, 0), `{"logo": "mine.png"}`)
	writeUnder(t, filepath.Join(l.home, ".config", "kaiki", "themes", "mine.json"),
		`{"id": "mine", "extends": "kage", "label": "Mine", "fastfetch": {"logo": ""}}`)
	l.apply(t)
	if _, err := os.Stat(l.spriteFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old sprite stayed: %v", err)
	}
}

func TestAWallpaperChangeLeavesTheSprite(t *testing.T) {
	t.Parallel()
	l := newLauncher(t, logoPNG(t, 400, 400, 0), `{"logo": "mine.png"}`)
	if _, err := l.svc.CycleWallpaper(context.Background(), "next", true); err != nil {
		t.Fatal(err)
	}
	if got := l.banner(t); !strings.Contains(got, l.spriteFile()) {
		t.Errorf("banner = %s, want the sprite still", got)
	}
}
