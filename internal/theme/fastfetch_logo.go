package theme

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

const (
	// fastfetchLogoFile is where the logo for the active theme is written. One fixed
	// name, so a switch overwrites the previous theme's logo instead of piling them up.
	fastfetchLogoFile = "kaiki-logo.png"
	// defaultLogoWidth matches the prototype: about a third of an 80-column terminal.
	defaultLogoWidth = 22
	maxLogoWidth     = 120
	// maxLogoSide caps decoding: a PNG header can declare a huge image in a few bytes,
	// and logos come from imported bundles and packs. 4096 is 8x the built-in logos.
	maxLogoSide = 4096
)

// pngSignature is checked on imported logos so a non-PNG never reaches kitty-direct.
const pngSignature = "\x89PNG\r\n\x1a\n"

func resolveFastfetchConfig(id string, raw *FastfetchConfig) (FastfetchConfig, error) {
	out := FastfetchConfig{Width: defaultLogoWidth}
	if raw == nil {
		return out, nil
	}
	out.Logo = strings.TrimSpace(raw.Logo)
	out.Tint = raw.Tint
	if out.Logo != "" && (!isSafeFilename(out.Logo) || filepath.Ext(out.Logo) != ".png") {
		return FastfetchConfig{}, fmt.Errorf("%w: theme %q fastfetch logo %q must be a plain .png filename", ErrInvalidTheme, id, raw.Logo)
	}
	if raw.Width != 0 {
		if raw.Width < 1 || raw.Width > maxLogoWidth {
			return FastfetchConfig{}, fmt.Errorf("%w: theme %q fastfetch width %d out of range [1,%d]", ErrInvalidTheme, id, raw.Width, maxLogoWidth)
		}
		out.Width = raw.Width
	}
	return out, nil
}

// exportFastfetch drops an empty block so exported themes without a logo stay as
// small as before the field existed.
func exportFastfetch(f FastfetchConfig) *FastfetchConfig {
	if f.Logo == "" {
		return nil
	}
	out := f
	return &out
}

// readThemeLogo looks in the user's logos dir first, so a user can replace a built-in
// icon by dropping a file with the same name, then in the logos built into the binary.
func readThemeLogo(dataDir, name string) ([]byte, error) {
	if dataDir != "" {
		raw, err := os.ReadFile(filepath.Join(dataDir, "logos", name)) //nolint:gosec // name is checked by isSafeFilename at load
		if err == nil {
			return raw, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	raw, err := fs.ReadFile(configs.Logos, "logos/"+name)
	if err != nil {
		// A user's theme may name the logo of a theme that moved out.
		raw, err = fs.ReadFile(configs.Moved, movedLogos+name)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: fastfetch logo %q in %s or the built-in logos", ErrNotFound, name, filepath.Join(dataDir, "logos"))
	}
	return raw, nil
}

// fastfetchLogoBytes returns the PNG to show for the theme, tinted when asked.
func fastfetchLogoBytes(t ResolvedTheme, dataDir string) ([]byte, error) {
	raw, err := readThemeLogo(dataDir, t.Fastfetch.Logo)
	if err != nil {
		return nil, err
	}
	if !t.Fastfetch.Tint {
		return raw, nil
	}
	out, err := tintPNG(raw, t.Colors.Accent1)
	if err != nil {
		return nil, fmt.Errorf("fastfetch logo %q: %w", t.Fastfetch.Logo, err)
	}
	return out, nil
}

// decodeLogo refuses a picture that is too large before it takes the memory.
func decodeLogo(raw []byte) (image.Image, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}
	if cfg.Width > maxLogoSide || cfg.Height > maxLogoSide {
		return nil, fmt.Errorf("%w: %dx%d is too large (max %dx%d)", ErrInvalidTheme, cfg.Width, cfg.Height, maxLogoSide, maxLogoSide)
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}
	return src, nil
}

// tintPNG keeps only the image's alpha and paints it in one color. Built-in logos are
// line masks, so one file follows the palette, including edits to accent1 and themes
// that extend a built-in one.
func tintPNG(raw []byte, hex string) ([]byte, error) {
	src, err := decodeLogo(raw)
	if err != nil {
		return nil, err
	}
	c, err := wcag.ParseHex(hex)
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	dst := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := src.At(x, y).RGBA()
			dst.SetNRGBA(x, y, color.NRGBA{R: c.R, G: c.G, B: c.B, A: uint8(a >> 8)}) //nolint:gosec // a is 16-bit, >>8 fits a byte
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// writeFastfetchLogo writes the theme's logo next to the fastfetch config and returns
// its path. With no logo, or one that cannot be read, it removes the previous theme's
// file and returns "": the switch falls back to the default logo rather than failing,
// and `kaiki theme validate` reports why.
func writeFastfetchLogo(t ResolvedTheme, deps Deps) (string, error) {
	path := filepath.Join(deps.ConfigDir, "fastfetch", fastfetchLogoFile)
	if t.Fastfetch.Logo != "" {
		if raw, err := fastfetchLogoBytes(t, deps.DataDir); err == nil {
			if err := writeFileAtomic(path, raw); err != nil {
				return "", err
			}
			return path, nil
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return "", nil
}

func isBuiltinLogo(name string) bool {
	_, err := fs.Stat(configs.Logos, "logos/"+name)
	return err == nil
}

func validatePNGMagic(path string) error {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("open logo %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	hdr := make([]byte, len(pngSignature))
	if _, err := io.ReadFull(f, hdr); err != nil || string(hdr) != pngSignature {
		return fmt.Errorf("%w: logo %s is not a PNG", ErrInvalidBundle, filepath.Base(path))
	}
	return nil
}

func (s *Service) checkFastfetchLogo(t ResolvedTheme) error {
	if t.Fastfetch.Logo == "" {
		return nil
	}
	_, err := fastfetchLogoBytes(t, s.deps.DataDir)
	return err
}
