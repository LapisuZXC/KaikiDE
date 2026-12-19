package diag

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // Register JPEG decoder for pixel sampling.
	_ "image/png"  // Register PNG decoder for pixel sampling.
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

// Point specifies a non-negative pixel coordinate in an image.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// RGB aliases the shared color type from platform/wcag.
type RGB = wcag.RGB

// PixelSample describes one sampled pixel.
type PixelSample struct {
	Point Point  `json:"point"`
	RGB   RGB    `json:"rgb"`
	Hex   string `json:"hex"`
}

// SampleReport holds image metadata, pixel samples, and WCAG contrast when 2 points are given.
type SampleReport struct {
	Path          string        `json:"path"`
	Width         int           `json:"width"`
	Height        int           `json:"height"`
	Samples       []PixelSample `json:"samples"`
	HasContrast   bool          `json:"has_contrast"`
	ContrastRatio float64       `json:"contrast_ratio,omitempty"`
}

// ParsePoint parses an "x,y" coordinate string into non-negative integers.
func ParsePoint(raw string) (Point, error) {
	parts := strings.Split(raw, ",")
	if len(parts) != 2 {
		return Point{}, fmt.Errorf("%w: expected x,y coordinate, got %q", ErrInvalidArgument, raw)
	}
	x, errX := strconv.Atoi(strings.TrimSpace(parts[0]))
	y, errY := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errX != nil || errY != nil || x < 0 || y < 0 {
		return Point{}, fmt.Errorf("%w: invalid coordinate %q", ErrInvalidArgument, raw)
	}
	return Point{X: x, Y: y}, nil
}

// ContrastRatio computes the WCAG 2.1 contrast ratio between two colors.
func ContrastRatio(a, b RGB) float64 {
	return wcag.ContrastRatio(a, b)
}

// Sample loads PNG/JPEG pixels, extracts RGB at coordinates, and computes WCAG contrast for 2 points.
func (s *Service) Sample(path string, coords []Point) (SampleReport, error) {
	if len(coords) == 0 {
		return SampleReport{}, fmt.Errorf("%w: at least one coordinate is required", ErrInvalidArgument)
	}

	img, err := decodeImageFile(path)
	if err != nil {
		return SampleReport{}, err
	}

	bounds := img.Bounds()
	rep := SampleReport{
		Path:    path,
		Width:   bounds.Dx(),
		Height:  bounds.Dy(),
		Samples: make([]PixelSample, 0, len(coords)),
	}

	for _, pt := range coords {
		if pt.X < 0 || pt.Y < 0 || pt.X >= rep.Width || pt.Y >= rep.Height {
			return SampleReport{}, fmt.Errorf(
				"%w: point (%d,%d) outside image %dx%d",
				ErrInvalidArgument, pt.X, pt.Y, rep.Width, rep.Height,
			)
		}
		// Read straight-alpha NRGBA so translucent PNGs do not darken sampled colors.
		nrgba, _ := color.NRGBAModel.Convert(img.At(bounds.Min.X+pt.X, bounds.Min.Y+pt.Y)).(color.NRGBA)
		rgb := RGB{R: nrgba.R, G: nrgba.G, B: nrgba.B}
		rep.Samples = append(rep.Samples, PixelSample{
			Point: pt,
			RGB:   rgb,
			Hex:   rgb.Hex(),
		})
	}

	if len(rep.Samples) == 2 {
		rep.HasContrast = true
		rep.ContrastRatio = wcag.ContrastRatio(rep.Samples[0].RGB, rep.Samples[1].RGB)
	}
	return rep, nil
}

func decodeImageFile(path string) (image.Image, error) {
	clean := filepath.Clean(path)
	f, err := os.Open(clean)
	if err != nil {
		return nil, fmt.Errorf("open image %s: %w", clean, err)
	}
	defer func() { _ = f.Close() }()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrImageFormat, clean, err)
	}
	return img, nil
}
