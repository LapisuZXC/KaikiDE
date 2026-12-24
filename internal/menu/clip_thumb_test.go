package menu_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

const clipImageLine = "7\t[[ binary data 38 KiB png 640x320 ]]"

// halves paints the left half of a picture in one color and the right in another.
func halves(w, h int, left, right color.Color) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				img.Set(x, y, left)
			} else {
				img.Set(x, y, right)
			}
		}
	}
	return img
}

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func clipThumb(t *testing.T, decoded []byte) (string, error) {
	t.Helper()
	runner := &fakeRunner{
		bins: map[string]bool{"cliphist": true},
		handler: func(_ string, args []string, stdin []byte) ([]byte, []byte, error) {
			if len(args) != 1 || args[0] != "decode" || string(stdin) != clipImageLine {
				t.Errorf("cliphist %v < %q, want decode of the line", args, stdin)
			}
			return decoded, nil, nil
		},
	}
	return menu.NewService(menu.Deps{Runner: runner}).ClipThumb(context.Background(), clipImageLine)
}

func dataImage(t *testing.T, uri string) (image.Image, string) {
	t.Helper()
	head, body, ok := strings.Cut(uri, ";base64,")
	if !ok || !strings.HasPrefix(head, "data:image/") {
		t.Fatalf("not a data URI: %.40q", uri)
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		t.Fatal(err)
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if head != "data:image/"+format {
		t.Errorf("%s holds a %s", head, format)
	}
	return img, format
}

func TestClipThumbShrinksAPicture(t *testing.T) {
	t.Parallel()
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	uri, err := clipThumb(t, pngOf(t, halves(1280, 640, red, blue)))
	if err != nil {
		t.Fatal(err)
	}
	img, format := dataImage(t, uri)
	if got := img.Bounds().Size(); got != image.Pt(320, 160) || format != "jpeg" {
		t.Errorf("thumbnail = %v %s, want 320x160 jpeg", got, format)
	}
	if r, _, b, _ := img.At(20, 80).RGBA(); r < 0xe000 || b > 0x2000 {
		t.Errorf("left half r=%x b=%x, want red", r, b)
	}
	if r, _, b, _ := img.At(300, 80).RGBA(); b < 0xe000 || r > 0x2000 {
		t.Errorf("right half r=%x b=%x, want blue", r, b)
	}
}

func TestClipThumbKeepsTransparency(t *testing.T) {
	t.Parallel()
	uri, err := clipThumb(t, pngOf(t, halves(800, 400, color.Transparent, color.White)))
	if err != nil {
		t.Fatal(err)
	}
	img, format := dataImage(t, uri)
	if _, _, _, a := img.At(10, 10).RGBA(); a != 0 || format != "png" {
		t.Errorf("alpha = %x in a %s, want a transparent png", a, format)
	}
}

func TestClipThumbFitsOddShapes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ in, want image.Point }{
		"small stays":     {image.Pt(40, 30), image.Pt(40, 30)},
		"tall":            {image.Pt(100, 2000), image.Pt(9, 180)},
		"hairline width":  {image.Pt(1, 3000), image.Pt(1, 180)},
		"hairline height": {image.Pt(3000, 1), image.Pt(320, 1)},
	} {
		uri, err := clipThumb(t, pngOf(t, halves(tc.in.X, tc.in.Y, color.White, color.White)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if img, _ := dataImage(t, uri); img.Bounds().Size() != tc.want {
			t.Errorf("%s = %v, want %v", name, img.Bounds().Size(), tc.want)
		}
	}
}

func TestClipThumbReadsJPEG(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, halves(400, 200, color.White, color.Black), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := clipThumb(t, buf.Bytes()); err != nil {
		t.Error(err)
	}
}

func TestClipThumbRefusesWhatItCannotDraw(t *testing.T) {
	t.Parallel()
	// Only the header is read before the size is judged, so a small file that
	// claims a huge picture costs no memory.
	huge := pngOf(t, halves(8, 8, color.White, color.White))
	copy(huge[16:24], []byte{0, 1, 0, 0, 0, 1, 0, 0})
	for name, data := range map[string][]byte{"no picture": []byte("BM not decodable"), "empty": nil, "huge": huge} {
		if uri, err := clipThumb(t, data); !errors.Is(err, menu.ErrInvalidEntry) {
			t.Errorf("%s = %.20q, %v, want ErrInvalidEntry", name, uri, err)
		}
	}
	svc := menu.NewService(menu.Deps{Runner: &fakeRunner{bins: map[string]bool{"cliphist": true}}})
	for _, line := range []string{"8\tplain text", "garbage"} {
		if _, err := svc.ClipThumb(context.Background(), line); !errors.Is(err, menu.ErrInvalidEntry) {
			t.Errorf("%q = %v, want ErrInvalidEntry", line, err)
		}
	}
}
