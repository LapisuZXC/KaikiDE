package imgmeta_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/imgmeta"
)

func TestInspectFilePNGAndValidateFlags(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "gray.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1920, 900))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}

	info, err := imgmeta.InspectFile(path)
	if err != nil {
		t.Fatalf("InspectFile failed: %v", err)
	}
	if info.Width != 1920 || info.Height != 900 || info.Mode != "gray" {
		t.Fatalf("info = %+v", info)
	}

	flags := imgmeta.ValidateFlags(info, 1920, 1080)
	want := []string{"WARN_MODE:gray", "LOW_RES"}
	if !slices.Equal(flags, want) {
		t.Errorf("flags = %v, want %v", flags, want)
	}
}

func TestInspectFileWebPVariantsAndErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	vp8l := make([]byte, 25)
	copy(vp8l[0:4], "RIFF")
	binary.LittleEndian.PutUint32(vp8l[4:8], 17)
	copy(vp8l[8:12], "WEBP")
	copy(vp8l[12:16], "VP8L")
	binary.LittleEndian.PutUint32(vp8l[16:20], 5)
	vp8l[20] = 0x2f
	bits := uint32(1919) | (uint32(1079) << 14) | (1 << 28)
	binary.LittleEndian.PutUint32(vp8l[21:25], bits)
	p := filepath.Join(dir, "lossless.webp")
	if err := os.WriteFile(p, vp8l, 0o600); err != nil {
		t.Fatalf("write webp: %v", err)
	}

	info, err := imgmeta.InspectFile(p)
	if err != nil {
		t.Fatalf("InspectFile webp failed: %v", err)
	}
	if info.Width != 1920 || info.Height != 1080 || info.Mode != "RGBA" {
		t.Errorf("webp info = %+v", info)
	}

	bad := filepath.Join(dir, "bad.webp")
	if err := os.WriteFile(bad, []byte("not-a-webp-at-all-0000000000"), 0o600); err != nil {
		t.Fatalf("write bad: %v", err)
	}
	if _, err := imgmeta.InspectFile(bad); !errors.Is(err, imgmeta.ErrUnsupportedFormat) {
		t.Errorf("bad webp err = %v, want ErrUnsupportedFormat", err)
	}
}

func TestInspectFilePalettedPNG(t *testing.T) {
	t.Parallel()

	palPath := filepath.Join(t.TempDir(), "pal.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewPaletted(image.Rect(0, 0, 10, 10), color.Palette{color.Black})); err != nil {
		t.Fatalf("encode paletted: %v", err)
	}
	if err := os.WriteFile(palPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write paletted: %v", err)
	}
	palInfo, err := imgmeta.InspectFile(palPath)
	if err != nil || palInfo.Mode != "paletted" {
		t.Errorf("paletted info = (%+v, %v)", palInfo, err)
	}
}

func TestInspectFileJPEG(t *testing.T) {
	t.Parallel()

	jpgPath := filepath.Join(t.TempDir(), "photo.jpg")
	var jbuf bytes.Buffer
	if err := jpeg.Encode(&jbuf, image.NewRGBA(image.Rect(0, 0, 1920, 1080)), nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	if err := os.WriteFile(jpgPath, jbuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write jpeg: %v", err)
	}
	jpgInfo, err := imgmeta.InspectFile(jpgPath)
	if err != nil || jpgInfo.Width != 1920 || jpgInfo.Height != 1080 || jpgInfo.Mode != "RGB" {
		t.Errorf("jpeg info = (%+v, %v)", jpgInfo, err)
	}
}

func TestInspectFileWebPVP8(t *testing.T) {
	t.Parallel()

	vp8 := make([]byte, 30)
	copy(vp8[0:4], "RIFF")
	binary.LittleEndian.PutUint32(vp8[4:8], 22)
	copy(vp8[8:12], "WEBP")
	copy(vp8[12:16], "VP8 ")
	vp8[23], vp8[24], vp8[25] = 0x9d, 0x01, 0x2a
	binary.LittleEndian.PutUint16(vp8[26:28], 1920)
	binary.LittleEndian.PutUint16(vp8[28:30], 1080)
	vp8Path := filepath.Join(t.TempDir(), "lossy.webp")
	if err := os.WriteFile(vp8Path, vp8, 0o600); err != nil {
		t.Fatalf("write vp8: %v", err)
	}
	if info, err := imgmeta.InspectFile(vp8Path); err != nil || info.Width != 1920 || info.Height != 1080 || info.Mode != "RGB" {
		t.Errorf("vp8 info = (%+v, %v)", info, err)
	}
}

func TestInspectFileWebPVP8X(t *testing.T) {
	t.Parallel()

	vp8x := make([]byte, 30)
	copy(vp8x[0:4], "RIFF")
	binary.LittleEndian.PutUint32(vp8x[4:8], 22)
	copy(vp8x[8:12], "WEBP")
	copy(vp8x[12:16], "VP8X")
	vp8x[20] = 0x10
	w, h := uint32(2559), uint32(1439)
	vp8x[24], vp8x[25], vp8x[26] = byte(w&0xff), byte((w>>8)&0xff), byte((w>>16)&0xff)
	vp8x[27], vp8x[28], vp8x[29] = byte(h&0xff), byte((h>>8)&0xff), byte((h>>16)&0xff)
	vp8xPath := filepath.Join(t.TempDir(), "ext.webp")
	if err := os.WriteFile(vp8xPath, vp8x, 0o600); err != nil {
		t.Fatalf("write vp8x: %v", err)
	}
	if info, err := imgmeta.InspectFile(vp8xPath); err != nil || info.Width != 2560 || info.Height != 1440 || info.Mode != "RGBA" {
		t.Errorf("vp8x info = (%+v, %v)", info, err)
	}
}
