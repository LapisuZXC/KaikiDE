package theme

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// rofiSpriteFile has one fixed name, as fastfetchLogoFile does.
	rofiSpriteFile = "kaiki-sprite.png"
	// The launcher scales the picture to the width of its left panel and repeats
	// it downwards, so the canvas is higher than the panel, and what is below the
	// sprite stays clear for the mode buttons.
	spriteCanvasHeights = 2
	// Shares of the canvas's width, in percent: the sprite's box, and the gap
	// above it, which centers the box over the buttons at the usual panel size.
	spriteBoxShare = 84
	spriteTopShare = 10
	// A small sprite is scaled up by whole factors with hard edges, so that pixel
	// art does not blur when rofi scales the canvas.
	spriteMinSide = 384
	// A larger one is scaled down: logos may be 4096 pixels wide, and the canvas
	// is held in memory whole.
	spriteMaxSide = 1024
)

// rofiSprite writes the theme's sprite for the launcher and returns its path, or
// "" for a theme without one.
func rofiSprite(t ResolvedTheme, env targetEnv) (string, error) {
	path := filepath.Join(env.deps.ConfigDir, "rofi", rofiSpriteFile)
	if t.Fastfetch.Logo == "" {
		return "", removeIfThere(path)
	}
	raw, err := fastfetchLogoBytes(t, env.deps.DataDir)
	if err != nil {
		return "", err
	}
	canvas, err := spriteCanvas(raw)
	if err != nil {
		return "", fmt.Errorf("fastfetch logo %q: %w", t.Fastfetch.Logo, err)
	}
	return path, env.writeFile(path, canvas)
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// spriteCanvas centers the picture, without its empty margins, in a square box
// near the top of a transparent canvas.
func spriteCanvas(raw []byte) ([]byte, error) {
	src, err := decodeLogo(raw)
	if err != nil {
		return nil, err
	}
	pic := toRGBA(src)
	pic = pic.SubImage(inkBounds(pic)).(*image.RGBA)
	if pic.Rect.Empty() {
		return nil, fmt.Errorf("%w: the picture is empty", ErrInvalidTheme)
	}
	pic = fitSprite(pic)
	side := max(pic.Rect.Dx(), pic.Rect.Dy())
	width := side * 100 / spriteBoxShare
	out := image.NewRGBA(image.Rect(0, 0, width, width*spriteCanvasHeights))
	at := image.Pt((width-pic.Rect.Dx())/2, width*spriteTopShare/100+(side-pic.Rect.Dy())/2)
	draw.Draw(out, pic.Rect.Sub(pic.Rect.Min).Add(at), pic, pic.Rect.Min, draw.Src)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func toRGBA(src image.Image) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Rect, src, out.Rect.Min, draw.Src)
	return out
}

// inkBounds is the smallest rectangle that holds every visible pixel.
func inkBounds(img *image.RGBA) image.Rectangle {
	ink := image.Rectangle{Min: img.Rect.Max, Max: img.Rect.Min}
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if img.RGBAAt(x, y).A > 0 {
				ink.Min.X, ink.Max.X = min(ink.Min.X, x), max(ink.Max.X, x+1)
				ink.Min.Y, ink.Max.Y = min(ink.Min.Y, y), max(ink.Max.Y, y+1)
			}
		}
	}
	return ink
}

// fitSprite scales by whole factors only: up with hard edges, which keeps pixel
// art sharp, and down by averaging.
func fitSprite(pic *image.RGBA) *image.RGBA {
	side := max(pic.Rect.Dx(), pic.Rect.Dy())
	switch {
	case side < spriteMinSide:
		n := (spriteMinSide + side - 1) / side
		out := image.NewRGBA(image.Rect(0, 0, pic.Rect.Dx()*n, pic.Rect.Dy()*n))
		for y := range out.Rect.Dy() {
			for x := range out.Rect.Dx() {
				out.SetRGBA(x, y, pic.RGBAAt(pic.Rect.Min.X+x/n, pic.Rect.Min.Y+y/n))
			}
		}
		return out
	case side > spriteMaxSide:
		n := (side + spriteMaxSide - 1) / spriteMaxSide
		out := image.NewRGBA(image.Rect(0, 0, max(1, pic.Rect.Dx()/n), max(1, pic.Rect.Dy()/n)))
		for y := range out.Rect.Dy() {
			for x := range out.Rect.Dx() {
				out.SetRGBA(x, y, average(pic, pic.Rect.Min.Add(image.Pt(x*n, y*n)), n))
			}
		}
		return out
	}
	return pic
}

// average is the mean of the n×n pixels at p. RGBA is premultiplied, so clear
// pixels add no color to the edges.
func average(pic *image.RGBA, p image.Point, n int) color.RGBA {
	var r, g, b, a int
	for y := range n {
		for x := range n {
			// Outside the picture this is a clear pixel.
			c := pic.RGBAAt(p.X+x, p.Y+y)
			r, g, b, a = r+int(c.R), g+int(c.G), b+int(c.B), a+int(c.A)
		}
	}
	n *= n
	return color.RGBA{R: uint8(r / n), G: uint8(g / n), B: uint8(b / n), A: uint8(a / n)} //nolint:gosec // G115: a mean of bytes fits a byte
}
