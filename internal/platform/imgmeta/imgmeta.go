// Package imgmeta extracts dimensions and color models from PNG, JPEG, and WebP (VP8/VP8L/VP8X) without external dependencies.
package imgmeta

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // Register JPEG metadata decoder.
	_ "image/png"  // Register PNG metadata decoder.
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsupportedFormat is returned when an image file is corrupt or unsupported.
var ErrUnsupportedFormat = errors.New("unsupported or corrupt image")

// Info stores image geometry, aspect ratio, and normalized color mode.
type Info struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Ratio  float64 `json:"ratio"`
	Mode   string  `json:"mode"`
}

// IsSupportedExt checks whether an image file extension is supported.
func IsSupportedExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return true
	default:
		return false
	}
}

// InspectFile reads metadata from PNG, JPEG, or WebP at the given path.
func InspectFile(path string) (Info, error) {
	var (
		w, h int
		mode string
		err  error
	)
	if strings.EqualFold(filepath.Ext(path), ".webp") {
		w, h, mode, err = inspectWebPHeader(path)
	} else {
		w, h, mode, err = inspectStdImageConfig(path)
	}
	if err != nil {
		return Info{}, err
	}
	return Info{
		Width:  w,
		Height: h,
		Ratio:  float64(w) / float64(max(h, 1)),
		Mode:   mode,
	}, nil
}

// ValidateFlags verifies color mode (strictly RGB/RGBA) and minimum resolution.
func ValidateFlags(info Info, minW, minH int) []string {
	var flags []string
	if info.Mode != "RGB" && info.Mode != "RGBA" {
		flags = append(flags, "WARN_MODE:"+info.Mode)
	}
	if info.Width < minW || info.Height < minH {
		flags = append(flags, "LOW_RES")
	}
	return flags
}

func inspectStdImageConfig(path string) (int, int, string, error) {
	clean := filepath.Clean(path)
	f, err := os.Open(clean)
	if err != nil {
		return 0, 0, "", fmt.Errorf("open image %s: %w", clean, err)
	}
	defer func() { _ = f.Close() }()

	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, "", fmt.Errorf("%w: %s: %w", ErrUnsupportedFormat, clean, err)
	}
	return cfg.Width, cfg.Height, describeColorModel(cfg.ColorModel, format), nil
}

func describeColorModel(cm color.Model, format string) string {
	switch cm.(type) {
	case color.Palette:
		return "paletted"
	}
	switch cm {
	case color.GrayModel, color.Gray16Model:
		return "gray"
	case color.YCbCrModel, color.RGBAModel, color.RGBA64Model, color.NRGBAModel, color.NRGBA64Model:
		if format == "jpeg" || cm == color.YCbCrModel {
			return "RGB"
		}
		return "RGBA"
	default:
		return "unknown"
	}
}

// inspectWebPHeader reads width, height, and alpha presence from a RIFF/WEBP header (VP8, VP8L, VP8X).
func inspectWebPHeader(path string) (int, int, string, error) {
	clean := filepath.Clean(path)
	f, err := os.Open(clean)
	if err != nil {
		return 0, 0, "", fmt.Errorf("open webp %s: %w", clean, err)
	}
	defer func() { _ = f.Close() }()

	header := make([]byte, 30)
	n, err := io.ReadFull(f, header)
	if err != nil && n < 20 {
		return 0, 0, "", fmt.Errorf("%w: truncated webp header %s", ErrUnsupportedFormat, clean)
	}
	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WEBP" {
		return 0, 0, "", fmt.Errorf("%w: invalid webp signature %s", ErrUnsupportedFormat, clean)
	}

	chunk := string(header[12:16])
	switch chunk {
	case "VP8X":
		return parseWebPVP8X(header, n, clean)
	case "VP8 ":
		return parseWebPVP8(header, n, clean)
	case "VP8L":
		return parseWebPVP8L(header, n, clean)
	default:
		return 0, 0, "", fmt.Errorf("%w: unsupported webp chunk %q in %s", ErrUnsupportedFormat, chunk, clean)
	}
}

func parseWebPVP8X(header []byte, n int, path string) (int, int, string, error) {
	if n < 30 {
		return 0, 0, "", fmt.Errorf("%w: truncated VP8X header %s", ErrUnsupportedFormat, path)
	}
	w := (int(header[24]) | int(header[25])<<8 | int(header[26])<<16) + 1
	h := (int(header[27]) | int(header[28])<<8 | int(header[29])<<16) + 1
	mode := "RGB"
	if header[20]&0x10 != 0 {
		mode = "RGBA"
	}
	return w, h, mode, nil
}

func parseWebPVP8(header []byte, n int, path string) (int, int, string, error) {
	if n < 30 || header[20]&1 != 0 || header[23] != 0x9d || header[24] != 0x01 || header[25] != 0x2a {
		return 0, 0, "", fmt.Errorf("%w: invalid VP8 keyframe header %s", ErrUnsupportedFormat, path)
	}
	w := int(binary.LittleEndian.Uint16(header[26:28]) & 0x3fff)
	h := int(binary.LittleEndian.Uint16(header[28:30]) & 0x3fff)
	if w <= 0 || h <= 0 {
		return 0, 0, "", fmt.Errorf("%w: non-positive VP8 dimensions %s", ErrUnsupportedFormat, path)
	}
	return w, h, "RGB", nil
}

func parseWebPVP8L(header []byte, n int, path string) (int, int, string, error) {
	if n < 25 || header[20] != 0x2f {
		return 0, 0, "", fmt.Errorf("%w: invalid VP8L header %s", ErrUnsupportedFormat, path)
	}
	bits := binary.LittleEndian.Uint32(header[21:25])
	w := int(bits&0x3fff) + 1
	h := int((bits>>14)&0x3fff) + 1
	mode := "RGB"
	if (bits>>28)&1 == 1 {
		mode = "RGBA"
	}
	return w, h, mode, nil
}
