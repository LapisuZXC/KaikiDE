package menu

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // decoders for what browsers and screenshot tools copy
	"image/jpeg"
	"image/png"
)

const (
	// The box of a thumbnail: twice the size the panel draws, for scaled screens.
	thumbMaxW, thumbMaxH = 320, 180
	// thumbMaxPixels bounds the memory one entry can cost kaikid; an 8K
	// screenshot is 33 million.
	thumbMaxPixels = 34_000_000
	thumbQuality   = 82
)

// ClipThumb returns a small copy of an image entry as a `data:` URI. Nothing is
// written to disk: the clipboard can hold private pictures, and a file would
// outlive a wiped history.
func (s *Service) ClipThumb(ctx context.Context, rawLine string) (string, error) {
	entry, ok := ParseClipLine(rawLine)
	if !ok || !entry.IsImage {
		return "", fmt.Errorf("%w: not an image entry", ErrInvalidEntry)
	}
	runner, err := s.requireTool("cliphist")
	if err != nil {
		return "", err
	}
	data, stderr, runErr := runner.Run(ctx, []byte(rawLine), "cliphist", "decode")
	if runErr != nil {
		return "", formatCommandErr("cliphist decode", stderr, runErr)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: read image: %w", ErrInvalidEntry, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > thumbMaxPixels/cfg.Height {
		return "", fmt.Errorf("%w: image of %dx%d is too large to preview", ErrInvalidEntry, cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: decode image: %w", ErrInvalidEntry, err)
	}
	return encodeThumb(shrink(img, thumbMaxW, thumbMaxH))
}

func encodeThumb(img *image.NRGBA) (string, error) {
	var buf bytes.Buffer
	format := "jpeg"
	var err error
	if img.Opaque() {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: thumbQuality})
	} else {
		format = "png"
		err = png.Encode(&buf, img)
	}
	if err != nil {
		return "", fmt.Errorf("encode thumbnail: %w", err)
	}
	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// shrink fits a picture into a box, never enlarging it. Each pixel is the mean
// of the area it stands for, which keeps the text of a screenshot from breaking
// into dots.
func shrink(src image.Image, maxW, maxH int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxW {
		w, h = maxW, max(1, h*maxW/w)
	}
	if h > maxH {
		w, h = max(1, b.Dx()*maxH/b.Dy()), maxH
	}
	// Every decoder here returns a type with RGBA64At, which unlike At does not
	// allocate for each of millions of pixels.
	at, ok := src.(image.RGBA64Image)
	if !ok {
		rgba := image.NewNRGBA64(b)
		draw.Draw(rgba, b, src, b.Min, draw.Src)
		at = rgba
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		for x := range w {
			x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+(x+1)*b.Dx()/w
			dst.Set(x, y, meanColor(at, image.Rect(x0, y0, x1, y1)))
		}
	}
	return dst
}

func meanColor(src image.RGBA64Image, area image.Rectangle) color.Color {
	var r, g, b, a, n uint64
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			p := src.RGBA64At(x, y)
			r, g, b, a = r+uint64(p.R), g+uint64(p.G), b+uint64(p.B), a+uint64(p.A)
			n++
		}
	}
	return color.RGBA64{R: channel(r / n), G: channel(g / n), B: channel(b / n), A: channel(a / n)}
}

// channel narrows the mean of 16-bit values, which cannot leave their range.
func channel(v uint64) uint16 { return uint16(min(v, 0xffff)) }
