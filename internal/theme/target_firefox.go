package theme

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

type firefoxTarget struct{}

func (firefoxTarget) Name() string { return "firefox" }
func (firefoxTarget) Available(env targetEnv) bool {
	return env.deps.HomeDir != "" && (env.hasBin("pywalfox") || pathExists(filepath.Join(env.deps.HomeDir, ".mozilla")))
}

func (firefoxTarget) Apply(ctx context.Context, t ResolvedTheme, env targetEnv) error {
	colors := buildPywalfoxColors(t)
	payload := map[string]any{
		"wallpaper": env.wallpaper,
		"special": map[string]string{
			"background": t.Colors.BG0,
			"foreground": t.Colors.FG0,
			"cursor":     t.Colors.Accent1,
		},
		"colors": colors,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	walPath := filepath.Join(env.deps.HomeDir, ".cache", "wal", "colors.json")
	if err := writeFileAtomic(walPath, append(raw, '\n')); err != nil {
		return err
	}
	if env.waylandLive && env.deps.Runner != nil && env.hasBin("pywalfox") {
		_, _, _ = env.deps.Runner.Run(ctx, "pywalfox", t.Variant)
		_, _, _ = env.deps.Runner.Run(ctx, "pywalfox", "update")
	}
	return nil
}

// buildPywalfoxColors maps KaikiDE colors into pywal's 16 slots while enforcing WCAG AA contrast
// under Pywalfox's hardcoded derivation formulas.
//
// Pywalfox ignores "special" and expands color0/color7 into synthetic slots:
//   - color16 = shade(color0, 1.25), color17 = #ffffff,
//   - color18 = shade(color0, 1.85), color19 = clamp(color7 * 1.1, 205..220).
//
// In light mode ("pywalfox light"), Pywalfox assumes upstream pywal's dark color0 and maps:
//   - toolbar/toolbar_field = #ffffff, frame = color19,
//   - toolbar_field_text / tab_background_text = color16 (color0 * 2.25),
//   - toolbar_field_text_focus / tab_text = color0,
//   - icons / toolbar_field_highlight = color3, icons_attention = color5,
//   - button_background_hover = color7.
//
// Copying terminal ANSI[0] (light bg2 on light themes) directly to color0 makes color16 pure white
// (#ffffff on #ffffff, 1:1 contrast). So light themes must place dark foreground ink in color0.
func buildPywalfoxColors(t ResolvedTheme) map[string]string {
	colors := make(map[string]string, 16)
	for i, hexStr := range t.ANSI {
		colors[fmt.Sprintf("color%d", i)] = hexStr
	}
	if t.Variant == "light" {
		surface := t.Colors.BG2
		colors["color7"] = surface
		frameBG := pywalfoxShade(surface, 0.1, 205, 220)
		colors["color0"] = ensurePywalfoxLightText(t.Colors.FG0, frameBG)
		colors["color3"] = ensureContrastOnBG(t.Colors.Accent1, "#ffffff", true)
		colors["color5"] = ensureContrastOnBG(t.Colors.Accent2, "#ffffff", true)
		return colors
	}
	colors["color0"] = ensurePywalfoxDarkBG(colors["color0"], colors["color15"])
	return colors
}

func ensurePywalfoxLightText(fgHex string, frameBG wcag.RGB) string {
	const (
		minAA  = 4.5
		minAAA = 7.0
	)
	white := wcag.RGB{R: 255, G: 255, B: 255}
	cur, err := wcag.ParseHex(fgHex)
	if err != nil {
		return "#141414"
	}
	for range 25 {
		c16 := pywalfoxShade(cur.Hex(), 1.25, 0, 255)
		if wcag.ContrastRatio(c16, white) >= minAA &&
			wcag.ContrastRatio(c16, frameBG) >= minAA &&
			wcag.ContrastRatio(cur, white) >= minAAA {
			return cur.Hex()
		}
		cur = wcag.ShiftHLS(cur, -0.03, 0)
	}
	return "#141414"
}

func ensurePywalfoxDarkBG(bgHex, fg15Hex string) string {
	const minAA = 4.5
	white := wcag.RGB{R: 255, G: 255, B: 255}
	fg15, err1 := wcag.ParseHex(fg15Hex)
	cur, err2 := wcag.ParseHex(bgHex)
	if err1 != nil || err2 != nil {
		return "#0e0e12"
	}
	for range 25 {
		c18 := pywalfoxShade(cur.Hex(), 1.85, 0, 255)
		if wcag.ContrastRatio(fg15, c18) >= minAA && wcag.ContrastRatio(white, c18) >= minAA {
			return cur.Hex()
		}
		cur = wcag.ShiftHLS(cur, -0.02, 0)
	}
	return "#0e0e12"
}

func pywalfoxShade(hexStr string, mod, minVal, maxVal float64) wcag.RGB {
	c, err := wcag.ParseHex(hexStr)
	if err != nil {
		return wcag.RGB{}
	}
	if c.R == 0 && c.G == 0 && c.B == 0 && mod > 0 {
		c = wcag.RGB{R: 0x0d, G: 0x0d, B: 0x0d}
	}
	scale := func(v uint8) uint8 {
		f := math.Round(float64(v) + float64(v)*mod)
		if f < minVal {
			f = minVal
		}
		if f > maxVal {
			f = maxVal
		}
		return uint8(f)
	}
	return wcag.RGB{R: scale(c.R), G: scale(c.G), B: scale(c.B)}
}
