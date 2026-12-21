package dbus_test

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	godbus "github.com/godbus/dbus/v5"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

func TestDecodeNotifyReadsHintsAndActions(t *testing.T) {
	t.Parallel()
	hints := map[string]godbus.Variant{
		"urgency":                      godbus.MakeVariant(byte(2)),
		"desktop-entry":                godbus.MakeVariant("org.telegram.desktop"),
		"image-path":                   godbus.MakeVariant("file:///tmp/pic.png"),
		"transient":                    godbus.MakeVariant(true),
		"resident":                     godbus.MakeVariant(true),
		"x-kde-reply-placeholder-text": godbus.MakeVariant("Reply to Yuki"),
	}
	actions := []string{"default", "Open", "inline-reply", "Reply", "mute", "Mute"}
	req := dbus.DecodeNotify("Telegram", 7, "telegram", "Yuki", "hi", actions, hints, 5000)

	if req.AppName != "Telegram" || req.ReplacesID != 7 || req.AppIcon != "telegram" || req.Summary != "Yuki" || req.Body != "hi" || req.ExpireMS != 5000 {
		t.Errorf("scalars = %+v", req)
	}
	if req.Urgency != 2 || req.DesktopEntry != "org.telegram.desktop" || !req.Transient || !req.Resident {
		t.Errorf("hints = %+v", req)
	}
	if req.ImagePath != "/tmp/pic.png" {
		t.Errorf("image path = %q, want the file URI turned into a path", req.ImagePath)
	}
	if !req.HasReply || req.ReplyPlaceholder != "Reply to Yuki" {
		t.Errorf("inline reply = %v %q", req.HasReply, req.ReplyPlaceholder)
	}
	want := []dbus.NotifyAction{{ID: "default", Label: "Open"}, {ID: "mute", Label: "Mute"}}
	if !slices.Equal(req.Actions, want) {
		t.Errorf("actions = %+v, want %+v (inline-reply is not a button)", req.Actions, want)
	}
}

func TestDecodeNotifyDefaults(t *testing.T) {
	t.Parallel()
	req := dbus.DecodeNotify("", 0, "", "s", "", []string{"lonely"}, nil, -1)
	if req.Urgency != 1 || len(req.Actions) != 0 || req.HasReply || req.ImagePath != "" {
		t.Errorf("defaults = %+v, want normal urgency, no actions (an odd list is cut), no reply, no image", req)
	}
	// The legacy hint names some senders still use.
	legacy := map[string]godbus.Variant{"image_path": godbus.MakeVariant("/tmp/old.png")}
	if got := dbus.DecodeNotify("a", 0, "", "s", "", nil, legacy, -1).ImagePath; got != "/tmp/old.png" {
		t.Errorf("legacy image_path = %q", got)
	}
}

// image-data is (iiibiiay): width, height, rowstride, has alpha, bits per
// sample, channels, pixels.
func imageData(w, h int32, alpha bool) godbus.Variant {
	channels := int32(3)
	if alpha {
		channels = 4
	}
	stride := w*channels + 2 // rows are padded on purpose
	pix := make([]byte, int(stride*h))
	for y := int32(0); y < h; y++ {
		for x := int32(0); x < w; x++ {
			o := y*stride + x*channels
			pix[o] = 255 // red
			if alpha {
				pix[o+3] = 255
			}
		}
	}
	return godbus.MakeVariant([]any{w, h, stride, alpha, int32(8), channels, pix})
}

func TestWriteImageDataWritesAPNGOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	hints := map[string]godbus.Variant{"image-data": imageData(3, 2, true)}
	path, err := dbus.WriteImageData(dir, hints)
	if err != nil {
		t.Fatalf("WriteImageData: %v", err)
	}
	if filepath.Dir(path) != dir || !strings.HasSuffix(path, ".png") {
		t.Errorf("path = %q, want a PNG in %s", path, dir)
	}
	f, err := os.Open(path) //nolint:gosec // G304: the path is the test's own temp file.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("not a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 3 || b.Dy() != 2 {
		t.Errorf("size = %v, want 3x2", b)
	}
	if r, g, _, a := img.At(2, 1).RGBA(); r>>8 != 255 || g != 0 || a>>8 != 255 {
		t.Errorf("pixel = %d %d a=%d, want opaque red despite the row padding", r>>8, g>>8, a>>8)
	}
	again, err := dbus.WriteImageData(dir, hints)
	if err != nil || again != path {
		t.Errorf("same pixels gave %q, %v; want the same file", again, err)
	}
}

func TestWriteImageDataAcceptsRGBAndLegacyNamesAndRejectsJunk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"image-data", "image_data", "icon_data"} {
		if p, err := dbus.WriteImageData(dir, map[string]godbus.Variant{name: imageData(2, 2, false)}); err != nil || p == "" {
			t.Errorf("%s: %q, %v", name, p, err)
		}
	}
	if p, err := dbus.WriteImageData(dir, nil); err != nil || p != "" {
		t.Errorf("no image hint = %q, %v; want nothing", p, err)
	}
	short := godbus.MakeVariant([]any{int32(4), int32(4), int32(16), true, int32(8), int32(4), []byte{1, 2, 3}})
	if _, err := dbus.WriteImageData(dir, map[string]godbus.Variant{"image-data": short}); err == nil {
		t.Error("pixels shorter than the size claims must be refused")
	}
	huge := godbus.MakeVariant([]any{int32(100000), int32(100000), int32(400000), true, int32(8), int32(4), []byte{}})
	if _, err := dbus.WriteImageData(dir, map[string]godbus.Variant{"image-data": huge}); err == nil {
		t.Error("an absurd size must be refused before allocating")
	}
}

func TestServerCapabilitiesAndInformation(t *testing.T) {
	t.Parallel()
	caps := dbus.NotifyCapabilities()
	for _, c := range []string{"body", "body-markup", "body-hyperlinks", "actions", "persistence", "inline-reply", "icon-static"} {
		if !slices.Contains(caps, c) {
			t.Errorf("capabilities %v lack %q", caps, c)
		}
	}
}
