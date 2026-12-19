package wcag_test

import (
	"errors"
	"math"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

func TestParseHexAndFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		raw  string
		want string
	}{
		{raw: "#101114", want: "#101114"},
		{raw: "4FF0E5", want: "#4ff0e5"},
		{raw: "#fff", want: "#ffffff"},
		{raw: "0aF", want: "#00aaff"},
	}
	for _, tc := range tests {
		c, err := wcag.ParseHex(tc.raw)
		if err != nil {
			t.Fatalf("ParseHex(%q) failed: %v", tc.raw, err)
		}
		if c.Hex() != tc.want {
			t.Errorf("ParseHex(%q).Hex() = %q, want %q", tc.raw, c.Hex(), tc.want)
		}
	}

	for _, bad := range []string{"", "#12", "#12345", "#zzzzzz", "not-a-color"} {
		if _, err := wcag.ParseHex(bad); !errors.Is(err, wcag.ErrInvalidHex) {
			t.Errorf("ParseHex(%q) err = %v, want ErrInvalidHex", bad, err)
		}
	}
}

func TestContrastRatioAndBestForeground(t *testing.T) {
	t.Parallel()

	black := wcag.RGB{R: 0, G: 0, B: 0}
	white := wcag.RGB{R: 255, G: 255, B: 255}
	if cr := wcag.ContrastRatio(black, white); math.Abs(cr-21.0) > 0.01 {
		t.Errorf("black vs white = %.4f, want 21.0", cr)
	}
	if cr := wcag.ContrastRatio(wcag.RGB{R: 8, G: 8, B: 8}, white); cr < 19.95 || cr > 20.15 {
		t.Errorf("#080808 vs white = %.4f, want ~20.04", cr)
	}

	cyan, _ := wcag.ParseHex("#4ff0e5")
	if fg := wcag.BestForeground(cyan, black, white); fg != black {
		t.Errorf("BestForeground on cyan = %s, want black", fg.Hex())
	}
	darkBG, _ := wcag.ParseHex("#101114")
	if fg := wcag.BestForeground(darkBG, black, white); fg != white {
		t.Errorf("BestForeground on dark bg = %s, want white", fg.Hex())
	}
}

func TestMixShiftHLSAndDeriveAnalogous(t *testing.T) {
	t.Parallel()

	mid := wcag.Mix(wcag.RGB{R: 0, G: 0, B: 0}, wcag.RGB{R: 100, G: 200, B: 50}, 0.5)
	if mid != (wcag.RGB{R: 50, G: 100, B: 25}) {
		t.Errorf("Mix 0.5 = %+v, want {50 100 25}", mid)
	}

	accent, _ := wcag.ParseHex("#f54c49")
	brighter := wcag.ShiftHLS(accent, 0.10, 0)
	if wcag.RelativeLuminance(brighter) <= wcag.RelativeLuminance(accent) {
		t.Errorf("ShiftHLS(+0.10) %s not brighter than %s", brighter.Hex(), accent.Hex())
	}

	analog := wcag.DeriveAnalogous(accent, false)
	if analog == accent {
		t.Errorf("DeriveAnalogous returned unchanged color %s", analog.Hex())
	}

	pureRed := wcag.RGB{R: 255, G: 0, B: 0}
	h, l, s := wcag.RGBToHLS(pureRed)
	if h != 0 || l < 0.49 || l > 0.51 || s < 0.99 {
		t.Errorf("RGBToHLS(#ff0000) = (%v, %v, %v), want (~0, ~0.5, ~1)", h, l, s)
	}
	hGrey, lGrey, sGrey := wcag.RGBToHLS(wcag.RGB{R: 128, G: 128, B: 128})
	if hGrey != 0 || sGrey != 0 || lGrey < 0.49 || lGrey > 0.51 {
		t.Errorf("RGBToHLS(grey) = (%v, %v, %v), want (0, ~0.5, 0)", hGrey, lGrey, sGrey)
	}
}
