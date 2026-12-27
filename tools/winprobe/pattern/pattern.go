// Package pattern draws the picture winprobe fills a screen with, and checks a
// screenshot of it. Each side has its own color and each corner is white, so a
// cropped, shifted, rounded or bordered fullscreen window shows in the pixels.
package pattern

import (
	"fmt"
	"image"
	"image/color"
)

const (
	band   = 12
	corner = 24
	grid   = 80
	sweep  = 6
	// tolerance absorbs the blending of a scaled picture, not a wrong color.
	tolerance = 48
)

// side is one edge of the picture: its name, its color, and the point at a
// given distance along it and depth into the picture.
type side struct {
	name  string
	color color.RGBA
	at    func(b image.Rectangle, along, depth int) image.Point
	size  func(b image.Rectangle) int
}

func sides() []side {
	return []side{
		{"top", color.RGBA{R: 230, G: 40, B: 40, A: 255}, func(b image.Rectangle, a, d int) image.Point { return image.Pt(b.Min.X+a, b.Min.Y+d) }, image.Rectangle.Dx},
		{"right", color.RGBA{R: 40, G: 200, B: 40, A: 255}, func(b image.Rectangle, a, d int) image.Point { return image.Pt(b.Max.X-1-d, b.Min.Y+a) }, image.Rectangle.Dy},
		{"bottom", color.RGBA{R: 40, G: 80, B: 230, A: 255}, func(b image.Rectangle, a, d int) image.Point { return image.Pt(b.Min.X+a, b.Max.Y-1-d) }, image.Rectangle.Dx},
		{"left", color.RGBA{R: 230, G: 200, B: 40, A: 255}, func(b image.Rectangle, a, d int) image.Point { return image.Pt(b.Min.X+d, b.Min.Y+a) }, image.Rectangle.Dy},
	}
}

// Draw paints one frame: the edges, a grid, a cross at pointer and a bar that
// moves with tick, on which tearing and stutter are visible.
func Draw(img *image.RGBA, pointer image.Point, tick int) {
	b := img.Bounds()
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.SetRGBA(x, y, inside(b, image.Pt(x, y), pointer, tick))
		}
	}
	for _, s := range sides() {
		for along := range s.size(b) {
			c := s.color
			depth := band
			if along < corner || along >= s.size(b)-corner {
				c, depth = white, corner
			}
			for d := range depth {
				p := s.at(b, along, d)
				img.SetRGBA(p.X, p.Y, c)
			}
		}
	}
}

// inside is the color of a point away from the edges.
func inside(b image.Rectangle, p, pointer image.Point, tick int) color.RGBA {
	x, y := p.X-b.Min.X, p.Y-b.Min.Y
	switch {
	case p.X == pointer.X || p.Y == pointer.Y:
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	case (x-tick*sweep%b.Dx()+b.Dx())%b.Dx() < grid/2:
		return color.RGBA{R: 110, G: 110, B: 130, A: 255}
	case x%grid == 0 || y%grid == 0:
		return color.RGBA{R: 64, G: 64, B: 80, A: 255}
	}
	return color.RGBA{R: 24, G: 24, B: 32, A: 255}
}

// Check reports what is wrong with a screenshot that should show only the
// picture, edge to edge. It accepts a picture scaled up to the screen.
func Check(img image.Image) []string {
	const samples = 16
	var problems []string
	b := img.Bounds()
	for _, s := range sides() {
		bad := 0
		for i := 1; i < samples; i++ {
			along := s.size(b) * i / samples
			for _, depth := range []int{0, band / 3} {
				if !near(at(img, s.at(b, along, depth)), s.color) {
					bad++
					break
				}
			}
		}
		if bad > 0 {
			problems = append(problems, fmt.Sprintf("%s edge: %d of %d points have another color", s.name, bad, samples-1))
		}
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for _, c := range []struct {
		name string
		p    image.Point
	}{
		{"top left", b.Min},
		{"top right", image.Pt(b.Max.X-1, b.Min.Y)},
		{"bottom left", image.Pt(b.Min.X, b.Max.Y-1)},
		{"bottom right", image.Pt(b.Max.X-1, b.Max.Y-1)},
	} {
		if !near(at(img, c.p), white) {
			problems = append(problems, c.name+" corner is not white: rounded, bordered or cropped")
		}
	}
	return problems
}

func at(img image.Image, p image.Point) color.RGBA {
	c, _ := color.RGBAModel.Convert(img.At(p.X, p.Y)).(color.RGBA)
	return c
}

func near(a, b color.RGBA) bool {
	diff := func(x, y uint8) int { return max(int(x), int(y)) - min(int(x), int(y)) }
	return diff(a.R, b.R) <= tolerance && diff(a.G, b.G) <= tolerance && diff(a.B, b.B) <= tolerance
}
