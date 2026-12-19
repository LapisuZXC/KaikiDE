package theme

import (
	"fmt"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

// DetectVariant determines whether a theme is dark or light from the explicit hint or bg0 luminance.
func DetectVariant(colors map[string]string, hint string) string {
	if hint == "dark" || hint == "light" {
		return hint
	}
	if raw, ok := colors["bg0"]; ok && raw != "" {
		if c, err := wcag.ParseHex(raw); err == nil && wcag.RelativeLuminance(c) > 0.42 {
			return "light"
		}
	}
	return "dark"
}

// DerivePalette normalizes provided colors and fills all missing palette keys while respecting WCAG contrast.
func DerivePalette(raw map[string]string, variantHint string) (Palette, string, error) {
	parsed, err := parseColorMap(raw)
	if err != nil {
		return Palette{}, "", err
	}
	variant := DetectVariant(raw, variantHint)
	isLight := variant == "light"

	a1 := defaultAccent1(parsed, isLight)
	bg0 := defaultBG0(parsed, a1, isLight)
	parsed["accent1"] = a1
	parsed["bg0"] = bg0

	fillSurfaceAndText(parsed, bg0, a1, isLight)
	fillSemanticAndAccent2(parsed, a1, isLight)

	return paletteFromMap(parsed), variant, nil
}

// DeriveANSI derives 16 terminal ANSI colors from the palette with WCAG AA foreground readability on bg0.
func DeriveANSI(p Palette, variant string) []string {
	isLight := variant == "light"
	cyanHex := "#66c7c7"
	if isLight {
		cyanHex = "#0d6e78"
	}
	rawChromatic := []string{p.Err, p.OK, p.Warn, p.Info, p.Purple, cyanHex}
	dl, ds := 0.10, 0.0
	if isLight {
		dl, ds = -0.07, 0.08
	}

	chromatic := make([]string, len(rawChromatic))
	brightChromatic := make([]string, len(rawChromatic))
	for i, hexStr := range rawChromatic {
		baseHex := ensureContrastOnBG(hexStr, p.BG0, isLight)
		chromatic[i] = baseHex
		c, _ := wcag.ParseHex(baseHex)
		brightChromatic[i] = ensureContrastOnBG(wcag.ShiftHLS(c, dl, ds).Hex(), p.BG0, isLight)
	}

	black := p.BG1
	if isLight {
		black = p.BG2
	}
	brightBlack := ensureContrastOnBG(p.Muted, p.BG0, isLight)
	fg1 := ensureContrastOnBG(p.FG1, p.BG0, isLight)
	fg0 := ensureContrastOnBG(p.FG0, p.BG0, isLight)

	out := make([]string, 0, 16)
	out = append(out, black)
	out = append(out, chromatic...)
	out = append(out, fg1, brightBlack)
	out = append(out, brightChromatic...)
	out = append(out, fg0)
	return out
}

func ensureContrastOnBG(fgHex, bgHex string, isLight bool) string {
	const minRatio = 4.5
	fg, err1 := wcag.ParseHex(fgHex)
	bg, err2 := wcag.ParseHex(bgHex)
	if err1 != nil || err2 != nil || wcag.ContrastRatio(fg, bg) >= minRatio {
		return fgHex
	}
	step := 0.04
	if isLight {
		step = -0.04
	}
	cur := fg
	for range 15 {
		cur = wcag.ShiftHLS(cur, step, 0)
		if wcag.ContrastRatio(cur, bg) >= minRatio {
			return cur.Hex()
		}
	}
	return cur.Hex()
}

// Validate checks metadata, 15 palette keys, 16 ANSI colors, and WCAG 2.1 contrast thresholds.
func Validate(t ResolvedTheme) ValidationResult {
	res := ValidationResult{
		ID:       t.ID,
		Errors:   []string{},
		Warnings: []string{},
	}
	if strings.TrimSpace(t.ID) == "" {
		res.Errors = append(res.Errors, "theme id is required")
	}
	if strings.TrimSpace(t.Label) == "" {
		res.Errors = append(res.Errors, "theme label is required")
	}
	if t.Variant != "dark" && t.Variant != "light" {
		res.Errors = append(res.Errors, fmt.Sprintf("variant must be dark or light, got %q", t.Variant))
	}
	validateANSI(&res, t.ANSI)
	parsed := validatePaletteHex(&res, t.Colors)
	if len(parsed) == 5 {
		checkWCAGPairs(&res, parsed["bg0"], parsed["fg0"], parsed["fg1"], parsed["accent1"], parsed["accent1_fg"])
	}
	res.Valid = len(res.Errors) == 0
	return res
}

func validateANSI(res *ValidationResult, ansi []string) {
	if len(ansi) != 16 {
		res.Errors = append(res.Errors, fmt.Sprintf("ansi palette must have 16 colors, got %d", len(ansi)))
	}
	for i, hexStr := range ansi {
		if _, err := wcag.ParseHex(hexStr); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("ansi[%d] invalid hex %q", i, hexStr))
		}
	}
}

func validatePaletteHex(res *ValidationResult, p Palette) map[string]wcag.RGB {
	fields := []struct {
		name string
		val  string
		wcag bool
	}{
		{"bg0", p.BG0, true}, {"bg1", p.BG1, false}, {"bg2", p.BG2, false}, {"border_in", p.BorderIn, false},
		{"fg0", p.FG0, true}, {"fg1", p.FG1, true}, {"muted", p.Muted, false},
		{"accent1", p.Accent1, true}, {"accent2", p.Accent2, false}, {"accent1_fg", p.Accent1FG, true},
		{"ok", p.OK, false}, {"warn", p.Warn, false}, {"err", p.Err, false}, {"info", p.Info, false}, {"purple", p.Purple, false},
	}
	wcagColors := make(map[string]wcag.RGB, 5)
	for _, f := range fields {
		c, err := wcag.ParseHex(f.val)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("palette.%s invalid hex %q", f.name, f.val))
			continue
		}
		if f.wcag {
			wcagColors[f.name] = c
		}
	}
	return wcagColors
}

func checkWCAGPairs(res *ValidationResult, bg0, fg0, fg1, a1, a1fg wcag.RGB) {
	if cr := wcag.ContrastRatio(fg0, bg0); cr < 4.5 {
		res.Errors = append(res.Errors, fmt.Sprintf("fg0/bg0 contrast %.2f:1 < 4.5:1 (AA)", cr))
	} else if cr < 7.0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("fg0/bg0 contrast %.2f:1 < 7.0:1 (AAA)", cr))
	}
	if cr := wcag.ContrastRatio(fg1, bg0); cr < 4.5 {
		res.Errors = append(res.Errors, fmt.Sprintf("fg1/bg0 contrast %.2f:1 < 4.5:1 (AA)", cr))
	}
	if cr := wcag.ContrastRatio(a1fg, a1); cr < 4.5 {
		res.Errors = append(res.Errors, fmt.Sprintf("accent1_fg/accent1 contrast %.2f:1 < 4.5:1 (AA)", cr))
	}
	if cr := wcag.ContrastRatio(a1, bg0); cr < 3.0 {
		res.Errors = append(res.Errors, fmt.Sprintf("accent1/bg0 contrast %.2f:1 < 3.0:1 (UI)", cr))
	}
}

func parseColorMap(raw map[string]string) (map[string]wcag.RGB, error) {
	out := make(map[string]wcag.RGB, len(raw))
	for k, v := range raw {
		if strings.TrimSpace(v) == "" {
			continue
		}
		c, err := wcag.ParseHex(v)
		if err != nil {
			return nil, fmt.Errorf("%w: color %q=%q: %w", ErrInvalidTheme, k, v, err)
		}
		out[k] = c
	}
	return out, nil
}

func defaultAccent1(m map[string]wcag.RGB, isLight bool) wcag.RGB {
	if c, ok := m["accent1"]; ok {
		return c
	}
	if isLight {
		return wcag.RGB{R: 0x35, G: 0x63, B: 0xd8}
	}
	return wcag.RGB{R: 0x7a, G: 0xa2, B: 0xf7}
}

func defaultBG0(m map[string]wcag.RGB, a1 wcag.RGB, isLight bool) wcag.RGB {
	if c, ok := m["bg0"]; ok {
		return c
	}
	base := wcag.RGB{R: 0x11, G: 0x12, B: 0x18}
	if isLight {
		base = wcag.RGB{R: 0xf5, G: 0xf6, B: 0xfa}
	}
	return wcag.Mix(base, a1, 0.03)
}

func fillSurfaceAndText(m map[string]wcag.RGB, bg0, a1 wcag.RGB, isLight bool) {
	if isLight {
		setDefault(m, "bg1", wcag.Mix(bg0, wcag.RGB{R: 0, G: 0, B: 0}, 0.055))
		setDefault(m, "bg2", wcag.Mix(bg0, wcag.RGB{R: 0, G: 0, B: 0}, 0.115))
		setDefault(m, "fg0", wcag.Mix(wcag.RGB{R: 0x16, G: 0x18, B: 0x22}, a1, 0.06))
		setDefault(m, "fg1", wcag.Mix(m["fg0"], bg0, 0.28))
		setDefault(m, "muted", wcag.Mix(m["fg0"], bg0, 0.52))
		setDefault(m, "border_in", wcag.Mix(wcag.Mix(bg0, m["fg0"], 0.20), a1, 0.08))
		return
	}
	setDefault(m, "bg1", wcag.Mix(bg0, wcag.RGB{R: 255, G: 255, B: 255}, 0.055))
	setDefault(m, "bg2", wcag.Mix(bg0, wcag.RGB{R: 255, G: 255, B: 255}, 0.12))
	setDefault(m, "fg0", wcag.Mix(wcag.RGB{R: 0xf2, G: 0xf4, B: 0xf8}, a1, 0.04))
	setDefault(m, "fg1", wcag.Mix(m["fg0"], bg0, 0.27))
	setDefault(m, "muted", wcag.Mix(m["fg0"], bg0, 0.50))
	setDefault(m, "border_in", wcag.Mix(wcag.Mix(bg0, m["fg0"], 0.22), a1, 0.08))
}

func fillSemanticAndAccent2(m map[string]wcag.RGB, a1 wcag.RGB, isLight bool) {
	setDefault(m, "accent2", wcag.DeriveAnalogous(a1, isLight))
	setDefault(m, "accent1_fg", contrastingFG(a1, m, isLight))
	if isLight {
		setDefault(m, "ok", wcag.RGB{R: 0x18, G: 0x75, B: 0x44})
		setDefault(m, "warn", wcag.RGB{R: 0x9e, G: 0x5c, B: 0x00})
		setDefault(m, "err", wcag.RGB{R: 0xc4, G: 0x1e, B: 0x3a})
		setDefault(m, "info", wcag.RGB{R: 0x21, G: 0x59, B: 0xb5})
		setDefault(m, "purple", wcag.RGB{R: 0x6d, G: 0x28, B: 0xd9})
		return
	}
	setDefault(m, "ok", wcag.RGB{R: 0x6e, G: 0xc2, B: 0x8e})
	setDefault(m, "warn", wcag.RGB{R: 0xe5, G: 0xb5, B: 0x67})
	setDefault(m, "err", wcag.RGB{R: 0xff, G: 0x55, B: 0x70})
	setDefault(m, "info", wcag.RGB{R: 0x7a, G: 0xa2, B: 0xf7})
	setDefault(m, "purple", wcag.RGB{R: 0xc0, G: 0x8e, B: 0xe6})
}

func contrastingFG(bg wcag.RGB, m map[string]wcag.RGB, isLight bool) wcag.RGB {
	darkCand := m["bg0"]
	lightCand := m["fg0"]
	if isLight {
		darkCand = m["fg0"]
		lightCand = wcag.RGB{R: 255, G: 255, B: 255}
	}
	best := wcag.BestForeground(bg, darkCand, lightCand)
	if wcag.ContrastRatio(bg, best) < 4.5 {
		best = wcag.BestForeground(bg, wcag.RGB{R: 0x0d, G: 0x0f, B: 0x14}, wcag.RGB{R: 255, G: 255, B: 255})
	}
	return best
}

func setDefault(m map[string]wcag.RGB, key string, val wcag.RGB) {
	if _, ok := m[key]; !ok {
		m[key] = val
	}
}

func paletteFromMap(m map[string]wcag.RGB) Palette {
	return Palette{
		BG0:       m["bg0"].Hex(),
		BG1:       m["bg1"].Hex(),
		BG2:       m["bg2"].Hex(),
		BorderIn:  m["border_in"].Hex(),
		FG0:       m["fg0"].Hex(),
		FG1:       m["fg1"].Hex(),
		Muted:     m["muted"].Hex(),
		Accent1:   m["accent1"].Hex(),
		Accent2:   m["accent2"].Hex(),
		Accent1FG: m["accent1_fg"].Hex(),
		OK:        m["ok"].Hex(),
		Warn:      m["warn"].Hex(),
		Err:       m["err"].Hex(),
		Info:      m["info"].Hex(),
		Purple:    m["purple"].Hex(),
	}
}

func autoShort(id string) string {
	parts := splitThemeID(id)
	if len(parts) >= 2 {
		var b strings.Builder
		for i := 0; i < len(parts) && i < 4; i++ {
			r := []rune(parts[i])
			b.WriteRune(r[0])
		}
		return strings.ToUpper(b.String())
	}
	runes := []rune(id)
	if len(runes) > 3 {
		return strings.ToUpper(string(runes[:3]))
	}
	return strings.ToUpper(id)
}

func autoLabel(id string) string {
	parts := splitThemeID(id)
	if len(parts) == 0 {
		return id
	}
	for i, p := range parts {
		r := []rune(p)
		parts[i] = strings.ToUpper(string(r[:1])) + string(r[1:])
	}
	return strings.Join(parts, " ")
}

func splitThemeID(id string) []string {
	return strings.FieldsFunc(id, func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	})
}
