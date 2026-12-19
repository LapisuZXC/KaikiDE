// Package wcag implements sRGB hex parsing, WCAG 2.1 contrast calculation, and basic palette transforms (Mix, HLS).
package wcag

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ErrInvalidHex is returned for malformed hex color strings.
var ErrInvalidHex = errors.New("invalid hex color")

// RGB stores an 8-bit sRGB color.
type RGB struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
}

// Hex returns canonical lowercase #rrggbb.
func (c RGB) Hex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// HexNoHash returns lowercase rrggbb without leading #.
func (c RGB) HexNoHash() string {
	return fmt.Sprintf("%02x%02x%02x", c.R, c.G, c.B)
}

// ParseHex parses 3- or 6-digit hex colors (#rgb, rgb, #rrggbb, rrggbb).
func ParseHex(raw string) (RGB, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return RGB{}, fmt.Errorf("%w: %q", ErrInvalidHex, raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return RGB{}, fmt.Errorf("%w: %q", ErrInvalidHex, raw)
	}
	return RGB{
		R: uint8((v >> 16) & 0xff),
		G: uint8((v >> 8) & 0xff),
		B: uint8(v & 0xff),
	}, nil
}

// RelativeLuminance computes WCAG 2.1 relative sRGB luminance.
func RelativeLuminance(c RGB) float64 {
	return 0.2126*linearizeChannel(c.R) +
		0.7152*linearizeChannel(c.G) +
		0.0722*linearizeChannel(c.B)
}

// ContrastRatio computes the WCAG 2.1 contrast ratio between two colors.
func ContrastRatio(a, b RGB) float64 {
	la := RelativeLuminance(a)
	lb := RelativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// BestForeground picks dark or light based on higher WCAG contrast against bg.
func BestForeground(bg, dark, light RGB) RGB {
	if ContrastRatio(bg, dark) >= ContrastRatio(bg, light) {
		return dark
	}
	return light
}

// Mix linearly blends colors a and b by factor t in [0..1].
func Mix(a, b RGB, t float64) RGB {
	return RGB{
		R: clampByte(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: clampByte(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: clampByte(float64(a.B) + (float64(b.B)-float64(a.B))*t),
	}
}

// ShiftHLS shifts lightness and saturation in HLS space.
func ShiftHLS(c RGB, dl, ds float64) RGB {
	h, l, s := rgbToHLS(c)
	nl := clampFloat(l+dl, 0.05, 0.95)
	ns := clampFloat(s+ds, 0.0, 1.0)
	return hlsToRGB(h, nl, ns)
}

// DeriveAnalogous computes a secondary accent shifted ~41 degrees in HLS hue.
func DeriveAnalogous(c RGB, isLight bool) RGB {
	h, l, s := rgbToHLS(c)
	nh := math.Mod(h+0.115, 1.0)
	ns := clampFloat(s*0.92, 0.38, 0.85)
	nl := clampFloat(l, 0.58, 0.76)
	if isLight {
		nl = clampFloat(l, 0.30, 0.46)
	}
	return hlsToRGB(nh, nl, ns)
}

func linearizeChannel(v uint8) float64 {
	s := float64(v) / 255.0
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// RGBToHLS converts sRGB channels into normalized [0, 1] Hue, Lightness, and Saturation components.
func RGBToHLS(c RGB) (h, l, s float64) {
	return rgbToHLS(c)
}

func rgbToHLS(c RGB) (float64, float64, float64) {
	r := float64(c.R) / 255.0
	g := float64(c.G) / 255.0
	b := float64(c.B) / 255.0
	maxC := max(r, g, b)
	minC := min(r, g, b)
	l := (minC + maxC) / 2.0
	if minC == maxC {
		return 0, l, 0
	}
	d := maxC - minC
	var s float64
	if l <= 0.5 {
		s = d / (maxC + minC)
	} else {
		s = d / (2.0 - maxC - minC)
	}
	var h float64
	switch maxC {
	case r:
		h = (g - b) / d
	case g:
		h = 2.0 + (b-r)/d
	default:
		h = 4.0 + (r-g)/d
	}
	h = math.Mod(h/6.0+1.0, 1.0)
	return h, l, s
}

func hlsToRGB(h, l, s float64) RGB {
	if s == 0 {
		v := clampByte(l * 255.0)
		return RGB{R: v, G: v, B: v}
	}
	var m2 float64
	if l <= 0.5 {
		m2 = l * (1.0 + s)
	} else {
		m2 = l + s - l*s
	}
	m1 := 2.0*l - m2
	return RGB{
		R: clampByte(hueChannel(m1, m2, h+1.0/3.0) * 255.0),
		G: clampByte(hueChannel(m1, m2, h) * 255.0),
		B: clampByte(hueChannel(m1, m2, h-1.0/3.0) * 255.0),
	}
}

func hueChannel(m1, m2, hue float64) float64 {
	hue = math.Mod(hue+1.0, 1.0)
	switch {
	case hue < 1.0/6.0:
		return m1 + (m2-m1)*hue*6.0
	case hue < 0.5:
		return m2
	case hue < 2.0/3.0:
		return m1 + (m2-m1)*(2.0/3.0-hue)*6.0
	default:
		return m1
	}
}

func clampFloat(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}

func clampByte(v float64) uint8 {
	r := int(math.Round(v))
	if r < 0 {
		return 0
	}
	if r > 255 {
		return 255
	}
	return uint8(r)
}
