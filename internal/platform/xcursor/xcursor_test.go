package xcursor_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/xcursor"
)

type frame struct {
	nominal uint32
	w, h    uint32
	// One ARGB value fills the frame, so a test can tell frames apart.
	argb uint32
}

func le(vals ...uint32) []byte {
	out := make([]byte, 0, 4*len(vals))
	for _, v := range vals {
		out = binary.LittleEndian.AppendUint32(out, v)
	}
	return out
}

// buildCursor writes a cursor file as libXcursor does: the header, the table
// of contents (a comment chunk first, as real themes have), then the chunks.
func buildCursor(frames ...frame) []byte {
	const commentType, imageType = 0xfffe0001, 0xfffd0002
	const commentLen = uint32(24)
	comment := append(le(20, commentType, 1, 1, 4), "test"...)
	ntoc := uint32(1)
	for range frames {
		ntoc++
	}
	pos := 16 + 12*ntoc
	toc := le(commentType, 1, pos)
	pos += commentLen
	body := comment
	for _, f := range frames {
		toc = append(toc, le(imageType, f.nominal, pos)...)
		body = append(body, le(36, imageType, f.nominal, 1, f.w, f.h, 0, 0, 50)...)
		for range f.w * f.h {
			body = append(body, le(f.argb)...)
		}
		pos += 36 + 4*f.w*f.h
	}
	file := append([]byte("Xcur"), le(16, 0x10000, ntoc)...)
	return append(append(file, toc...), body...)
}

func TestDecodePicksTheNearestSizeAndItsFirstFrame(t *testing.T) {
	t.Parallel()

	file := buildCursor(
		frame{nominal: 24, w: 24, h: 24, argb: 0xff0000ff},
		frame{nominal: 48, w: 50, h: 46, argb: 0xffff0000},
		frame{nominal: 48, w: 50, h: 46, argb: 0xff00ff00}, // the second frame of an animation
		frame{nominal: 96, w: 96, h: 96, argb: 0xffffffff},
	)
	for _, tc := range []struct {
		want       int
		w, h       int
		wantCorner color.RGBA
	}{
		{want: 48, w: 50, h: 46, wantCorner: color.RGBA{R: 0xff, A: 0xff}},
		{want: 30, w: 24, h: 24, wantCorner: color.RGBA{B: 0xff, A: 0xff}},
		// As near to 24 as to 48: the larger one scales down better.
		{want: 36, w: 50, h: 46, wantCorner: color.RGBA{R: 0xff, A: 0xff}},
		{want: 4000, w: 96, h: 96, wantCorner: color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}},
	} {
		img, err := xcursor.Decode(bytes.NewReader(file), tc.want)
		if err != nil {
			t.Fatalf("Decode(want %d): %v", tc.want, err)
		}
		if b := img.Bounds(); b.Dx() != tc.w || b.Dy() != tc.h {
			t.Errorf("Decode(want %d) size = %dx%d, want %dx%d", tc.want, b.Dx(), b.Dy(), tc.w, tc.h)
		}
		if got := img.RGBAAt(0, 0); got != tc.wantCorner {
			t.Errorf("Decode(want %d) pixel = %+v, want %+v", tc.want, got, tc.wantCorner)
		}
	}
}

// The pixels are premultiplied ARGB. A color above its alpha is not a valid
// premultiplied pixel and would overflow when a PNG encoder divides by alpha.
func TestDecodeKeepsPremultipliedPixelsValid(t *testing.T) {
	t.Parallel()

	img, err := xcursor.Decode(bytes.NewReader(buildCursor(frame{nominal: 32, w: 2, h: 1, argb: 0x80402010})), 32)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.RGBAAt(1, 0), (color.RGBA{R: 0x40, G: 0x20, B: 0x10, A: 0x80}); got != want {
		t.Errorf("pixel = %+v, want %+v", got, want)
	}

	img, err = xcursor.Decode(bytes.NewReader(buildCursor(frame{nominal: 32, w: 1, h: 1, argb: 0x10ff0820})), 32)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.RGBAAt(0, 0), (color.RGBA{R: 0x10, G: 0x08, B: 0x10, A: 0x10}); got != want {
		t.Errorf("clamped pixel = %+v, want %+v", got, want)
	}
}

func TestDecodeRefusesMalformedFiles(t *testing.T) {
	t.Parallel()

	valid := buildCursor(frame{nominal: 32, w: 4, h: 4, argb: 0xffffffff})
	patch := func(off int, v uint32) []byte {
		out := bytes.Clone(valid)
		binary.LittleEndian.PutUint32(out[off:], v)
		return out
	}
	// With one comment and one image the image's table entry is at 28 and
	// its chunk at 64, after the 24 bytes of the comment.
	const tocEntry, chunk = 28, 64
	for name, file := range map[string][]byte{
		"empty":                  {},
		"not a cursor":           []byte("\x89PNG\r\n\x1a\n and then some more bytes"),
		"magic only":             []byte("Xcur"),
		"no images":              buildCursor(),
		"header shorter than 16": patch(4, 8),
		"header size huge":       patch(4, 0xffffffff),
		"table count huge":       patch(12, 0xffffffff),
		"table count zero":       patch(12, 0),
		"chunk past the end":     patch(tocEntry+8, 0xfffffff0),
		"chunk inside header":    patch(tocEntry+8, 0),
		"chunk of another type":  patch(chunk+4, 0xfffe0001),
		"chunk header short":     patch(chunk, 8),
		"width zero":             patch(chunk+16, 0),
		"width huge":             patch(chunk+16, 0x7fffffff),
		"height huge":            patch(chunk+20, 0xffffffff),
		"pixels cut":             valid[:len(valid)-1],
	} {
		if img, err := xcursor.Decode(bytes.NewReader(file), 32); !errors.Is(err, xcursor.ErrFormat) || img != nil {
			t.Errorf("%s: Decode = (%v, %v), want ErrFormat", name, img, err)
		}
	}
}

// Every prefix of a valid file is a truncated download or a half-written
// theme: none may panic, and only the whole file decodes.
func TestDecodeSurvivesEveryTruncation(t *testing.T) {
	t.Parallel()

	valid := buildCursor(frame{nominal: 24, w: 3, h: 3, argb: 0xff112233}, frame{nominal: 32, w: 4, h: 4, argb: 0xff445566})
	for n := range len(valid) {
		if _, err := xcursor.Decode(bytes.NewReader(valid[:n]), 32); !errors.Is(err, xcursor.ErrFormat) {
			t.Fatalf("Decode of the first %d bytes = %v, want ErrFormat", n, err)
		}
	}
}

func FuzzDecode(f *testing.F) {
	valid := buildCursor(frame{nominal: 24, w: 3, h: 3, argb: 0xff112233}, frame{nominal: 48, w: 5, h: 4, argb: 0x80404040})
	f.Add(valid, 32)
	f.Add(valid[:40], 48)
	f.Add([]byte("Xcur\x10\x00\x00\x00\x00\x00\x01\x00\xff\xff\xff\xff"), 0)
	f.Add([]byte{}, -1)
	f.Fuzz(func(t *testing.T, data []byte, want int) {
		img, err := xcursor.Decode(bytes.NewReader(data), want)
		if err != nil {
			if img != nil || !errors.Is(err, xcursor.ErrFormat) {
				t.Fatalf("Decode = (%v, %v), want a nil image and ErrFormat", img, err)
			}
			return
		}
		// What decodes is bounded by the input: no allocation from a header's word alone.
		if b := img.Bounds(); b.Empty() || 4*b.Dx()*b.Dy() > len(data) {
			t.Fatalf("decoded %v from %d bytes", b, len(data))
		}
	})
}
