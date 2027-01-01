package theme

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

type kittyColorEntry struct {
	Key   string
	Value string
}

type contrastFG struct {
	Accent2 string
	OK      string
	Warn    string
	Err     string
	Purple  string
}

type templateData struct {
	ID               string
	Short            string
	Label            string
	Variant          string
	IconGlyph        string
	WallpaperDir     string // no built-in template reads it; a user's may
	Wallpaper        string
	IconTheme        string
	Cursor           string
	CursorSize       int
	ShadowColor      string
	RofiBanner       string
	ObsidianSelector string
	GTKThemeName     string
	PreferDark       int
	ColorSchemePath  string
	QtActiveColors   string
	QtDisabledColors string
	Accent1H         int
	Accent1S         int
	Accent1L         int
	ANSI             []string
	Colors           Palette
	FGOn             contrastFG
	Clock            ClockConfig
	UI               ResolvedUI
	Fonts            ResolvedFonts
	FontApps         []fontAppRule
	ThemeIDs         []string
	KittyColors      []kittyColorEntry
}

func newTemplateData(t ResolvedTheme, env targetEnv) templateData {
	c := t.Colors
	shadow := "0xcc" + strings.TrimPrefix(c.BG0, "#")
	if t.Variant == "light" {
		shadow = "0x44" + strings.TrimPrefix(c.FG0, "#")
	}
	banner := fmt.Sprintf("linear-gradient(135deg, %s, %s, %s)", c.Accent1, c.BG2, c.BG1)
	if env.wallpaper != "" {
		banner = fmt.Sprintf(`url(%q, height)`, env.wallpaper)
	}
	obsSel := ".theme-dark"
	if t.Variant == "light" {
		obsSel = ".theme-light"
	}
	acRGB, _ := wcag.ParseHex(c.Accent1)
	h, l, s := wcag.RGBToHLS(acRGB)
	return templateData{
		ID:               t.ID,
		Short:            t.Short,
		Label:            t.Label,
		Variant:          t.Variant,
		IconGlyph:        t.IconGlyph,
		WallpaperDir:     "wallpapers/" + t.ID,
		Wallpaper:        env.wallpaper,
		IconTheme:        env.iconTheme,
		Cursor:           env.cursor,
		CursorSize:       t.CursorSize,
		ShadowColor:      shadow,
		RofiBanner:       banner,
		ObsidianSelector: obsSel,
		Accent1H:         int(math.Round(h * 360)),
		Accent1S:         int(math.Round(s * 100)),
		Accent1L:         int(math.Round(l * 100)),
		ANSI:             t.ANSI,
		Colors:           c,
		FGOn: contrastFG{
			Accent2: contrastingHex(c.Accent2, c.BG0, c.FG0),
			OK:      contrastingHex(c.OK, c.BG0, c.FG0),
			Warn:    contrastingHex(c.Warn, c.BG0, c.FG0),
			Err:     contrastingHex(c.Err, c.BG0, c.FG0),
			Purple:  contrastingHex(c.Purple, c.BG0, c.FG0),
		},
		Clock:    t.Clock,
		UI:       t.UI,
		Fonts:    t.Fonts,
		ThemeIDs: env.themeIDs,
	}
}

func contrastingHex(bgHex, darkHex, lightHex string) string {
	bg, err := wcag.ParseHex(bgHex)
	if err != nil {
		return darkHex
	}
	dark, errD := wcag.ParseHex(darkHex)
	light, errL := wcag.ParseHex(lightHex)
	if errD != nil || errL != nil {
		return darkHex
	}
	return wcag.BestForeground(bg, dark, light).Hex()
}

func mixHex(c1, c2 string, t float64) string {
	a, err1 := wcag.ParseHex(c1)
	b, err2 := wcag.ParseHex(c2)
	if err1 != nil || err2 != nil {
		return c1
	}
	return wcag.Mix(a, b, t).Hex()
}

func xmlEsc(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"stripHash": func(s string) string { return strings.TrimPrefix(s, "#") },
		"rgbCSV":    rgbCSV,
		"q":         quoteValue,
		"hyprlang":  hyprlangValue,
		"mixHex":    mixHex,
		"add":       func(a, b int) int { return a + b },
		"xmlEsc":    xmlEsc,
	}
}

// hyprlangValue writes a string as a hyprlang value. The language has no quotes:
// a line break would start a new setting, so it is refused, and "#" starts a
// comment unless it is doubled.
func hyprlangValue(s string) (string, error) {
	if hasControlChar(s) {
		return "", fmt.Errorf("%w: control character in %q", ErrInvalidTheme, s)
	}
	return strings.ReplaceAll(s, "#", "##"), nil
}

func loadTemplateSource(env targetEnv, name string) (string, error) {
	if env.deps.ConfigDir != "" {
		override := filepath.Join(env.deps.ConfigDir, "kaiki", "templates", name)
		raw, err := os.ReadFile(filepath.Clean(override))
		if err == nil {
			return string(raw), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("read user template %s: %w", name, err)
		}
	}
	raw, err := configs.Templates.ReadFile("templates/" + name)
	if err != nil {
		return "", fmt.Errorf("read embedded template %s: %w", name, err)
	}
	return string(raw), nil
}

func renderTemplate(env targetEnv, name string, data templateData) (string, error) {
	src, err := loadTemplateSource(env, name)
	if err != nil {
		return "", err
	}
	tpl, err := template.New(name).Option("missingkey=error").Funcs(templateFuncs()).Parse(src)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute template %s: %w", name, err)
	}
	return buf.String(), nil
}

func renderAndWrite(env targetEnv, tplName, outPath string, data templateData) error {
	rendered, err := renderTemplate(env, tplName, data)
	if err != nil {
		return err
	}
	return env.writeFile(outPath, []byte(rendered))
}

// quoteValue writes a double-quoted string that Lua, rasi, zathura and mpv all read.
// Go's %q is not used: it writes Nerd Font icons (Private Use Area) as \U000f0594,
// which Lua rejects, so a whole palette module failed to load. Everything but quotes,
// backslashes and control characters stays raw UTF-8.
func quoteValue(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// TemplateNames lists the built-in templates, sorted: the names a file in
// ~/.config/kaiki/templates/ can replace.
func TemplateNames() []string {
	entries, err := fs.ReadDir(configs.Templates, "templates")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

// BuiltinTemplate returns the source of a built-in template, the starting
// point for a user's own version of it.
func BuiltinTemplate(name string) ([]byte, error) {
	if !slices.Contains(TemplateNames(), name) {
		return nil, fmt.Errorf("%w: no built-in template %q", ErrNotFound, name)
	}
	return configs.Templates.ReadFile("templates/" + name)
}

// IsBuiltin reports whether a theme with this id ships in the binary; a
// user theme file of the same id replaces it.
func IsBuiltin(id string) bool { return isBuiltinTheme(id) }
