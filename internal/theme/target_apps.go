package theme

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

type obsidianTarget struct{}

func (obsidianTarget) Name() string { return "obsidian" }
func (obsidianTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && pathExists(filepath.Join(env.deps.ConfigDir, "obsidian", "obsidian.json"))
}

func (obsidianTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	cfgPath := filepath.Join(env.deps.ConfigDir, "obsidian", "obsidian.json")
	raw, err := os.ReadFile(filepath.Clean(cfgPath))
	if err != nil {
		return err
	}
	var cfg struct {
		Vaults map[string]struct {
			Path string `json:"path"`
		} `json:"vaults"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	css, err := renderTemplate(env, "obsidian.css.tmpl", newTemplateData(t, env))
	if err != nil {
		return err
	}
	mode := "obsidian"
	if t.Variant == "light" {
		mode = "moonstone"
	}
	for _, v := range cfg.Vaults {
		if v.Path == "" || !pathExists(filepath.Join(v.Path, ".obsidian")) {
			continue
		}
		if err := writeFileAtomic(filepath.Join(v.Path, ".obsidian", "snippets", "kaiki.css"), []byte(css)); err != nil {
			return err
		}
		if err := updateObsidianAppearance(filepath.Join(v.Path, ".obsidian", "appearance.json"), mode, t.Colors.Accent1); err != nil {
			return err
		}
	}
	return nil
}

func updateObsidianAppearance(path, mode, accent1 string) error {
	ap := make(map[string]any)
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read obsidian appearance: %w", err)
		}
	} else {
		if err := json.Unmarshal(raw, &ap); err != nil {
			return fmt.Errorf("parse obsidian appearance: %w", err)
		}
	}
	if ap == nil {
		ap = make(map[string]any)
	}
	ap["theme"] = mode
	ap["accentColor"] = accent1
	ap["enabledCssSnippets"] = mergeEnabledSnippets(ap["enabledCssSnippets"])
	out, err := json.MarshalIndent(ap, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(out, '\n'))
}

func mergeEnabledSnippets(raw any) []string {
	var snips []string
	if rawList, ok := raw.([]any); ok {
		for _, item := range rawList {
			if s, ok := item.(string); ok && s != "arch-rice" {
				snips = append(snips, s)
			}
		}
	}
	if !slices.Contains(snips, "kaiki") {
		snips = append(snips, "kaiki")
	}
	return snips
}

type chromiumTarget struct{}

func (chromiumTarget) Name() string { return "chromium" }
func (chromiumTarget) Available(env targetEnv) bool {
	return env.deps.CacheDir != "" && env.deps.ConfigDir != "" && pathExists(filepath.Join(env.deps.ConfigDir, "chromium"))
}

func (chromiumTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	c := t.Colors
	manifest := map[string]any{
		"manifest_version": 3,
		"version":          "1.0",
		"name":             "Kaiki " + t.Label,
		"theme": map[string]any{
			"colors": map[string][3]uint8{
				"frame":               rgbTriple(c.BG0),
				"toolbar":             rgbTriple(c.BG1),
				"tab_text":            rgbTriple(c.FG0),
				"tab_background_text": rgbTriple(c.FG1),
				"bookmark_text":       rgbTriple(c.FG0),
				"ntp_background":      rgbTriple(c.BG0),
				"ntp_text":            rgbTriple(c.FG0),
				"omnibox_background":  rgbTriple(c.BG2),
				"omnibox_text":        rgbTriple(c.FG0),
			},
		},
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(env.deps.CacheDir, "chromium-theme", "manifest.json"), append(raw, '\n'))
}

type telegramTarget struct{}

func (telegramTarget) Name() string { return "telegram" }
func (telegramTarget) Available(env targetEnv) bool {
	if env.deps.CacheDir == "" {
		return false
	}
	return env.hasBin("Telegram") || (env.deps.HomeDir != "" && pathExists(filepath.Join(env.deps.HomeDir, ".local", "share", "TelegramDesktop")))
}

func (telegramTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	zipBytes, err := buildTelegramThemeZIP(t, env)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(env.deps.CacheDir, "telegram", "kaiki.tdesktop-theme"), zipBytes)
}

func buildTelegramThemeZIP(t ResolvedTheme, env targetEnv) ([]byte, error) {
	// Telegram theme invariant: never emit CSS keyword "transparent" (use #00000000) and always define historyUnreadBarBg.
	colorsTxt, err := renderTemplate(env, "telegram-colors.tmpl", newTemplateData(t, env))
	if err != nil {
		return nil, err
	}

	tiled, err := encodeSolidPNG(t.Colors.BG0, 64)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := writeZipEntry(zw, "colors.tdesktop-theme", []byte(colorsTxt)); err != nil {
		return nil, err
	}
	if err := writeZipEntry(zw, "tiled.png", tiled); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeZipEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func encodeSolidPNG(hexStr string, size int) ([]byte, error) {
	rgb, _ := wcag.ParseHex(hexStr)
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	col := color.RGBA{R: rgb.R, G: rgb.G, B: rgb.B, A: 255}
	for y := range size {
		for x := range size {
			img.SetRGBA(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func rgbTriple(hexStr string) [3]uint8 {
	c, _ := wcag.ParseHex(hexStr)
	return [3]uint8{c.R, c.G, c.B}
}
