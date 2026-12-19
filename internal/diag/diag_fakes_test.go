package diag_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

type fakeHypr struct {
	version      hypripc.VersionInfo
	versionErr   error
	monitors     []hypripc.Monitor
	clients      []hypripc.ClientInfo
	layers       []hypripc.LayerSurface
	binds        []hypripc.Bind
	activeWS     hypripc.Workspace
	configErrors []string
	configErr    error
	reloadErr    error
	focusedWS    []int
	reloaded     int
}

func (f *fakeHypr) Version(context.Context) (hypripc.VersionInfo, error) {
	return f.version, f.versionErr
}

func (f *fakeHypr) Monitors(context.Context) ([]hypripc.Monitor, error) { return f.monitors, nil }
func (f *fakeHypr) Clients(context.Context) ([]hypripc.ClientInfo, error) {
	return f.clients, nil
}
func (f *fakeHypr) Layers(context.Context) ([]hypripc.LayerSurface, error) { return f.layers, nil }
func (f *fakeHypr) Binds(context.Context) ([]hypripc.Bind, error)          { return f.binds, nil }
func (f *fakeHypr) ActiveWorkspace(context.Context) (hypripc.Workspace, error) {
	return f.activeWS, nil
}
func (f *fakeHypr) ConfigErrors(context.Context) ([]string, error) {
	return f.configErrors, f.configErr
}
func (f *fakeHypr) Reload(context.Context) error {
	f.reloaded++
	return f.reloadErr
}
func (f *fakeHypr) FocusWorkspace(_ context.Context, id int) error {
	f.focusedWS = append(f.focusedWS, id)
	return nil
}

type recordedCall struct {
	name string
	args []string
}

type fakeRunner struct {
	calls []recordedCall
	fn    func(name string, args ...string) (string, string, error)
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	r.calls = append(r.calls, recordedCall{name: name, args: append([]string(nil), args...)})
	if r.fn != nil {
		return r.fn(name, args...)
	}
	return "", "", nil
}

type signalRecord struct {
	pid int
	sig syscall.Signal
}

type fakeSignaler struct {
	sent []signalRecord
	err  error
}

func (s *fakeSignaler) SignalPID(pid int, sig syscall.Signal) error {
	s.sent = append(s.sent, signalRecord{pid: pid, sig: sig})
	return s.err
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png %s: %v", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png %s: %v", path, err)
	}
}

func writeJPEG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode jpeg %s: %v", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write jpeg %s: %v", path, err)
	}
}

// writeWebPVP8X writes a minimal valid WebP VP8X header with the given dimensions and alpha flag.
func writeWebPVP8X(t *testing.T, path string, width, height uint32, hasAlpha bool) {
	t.Helper()
	buf := make([]byte, 30)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 22)
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8X")
	binary.LittleEndian.PutUint32(buf[16:20], 10)
	if hasAlpha {
		buf[20] = 0x10
	}
	w := width - 1
	h := height - 1
	buf[24] = byte(w & 0xff)
	buf[25] = byte((w >> 8) & 0xff)
	buf[26] = byte((w >> 16) & 0xff)
	buf[27] = byte(h & 0xff)
	buf[28] = byte((h >> 8) & 0xff)
	buf[29] = byte((h >> 16) & 0xff)
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatalf("write webp %s: %v", path, err)
	}
}

// writeWebPVP8 writes a minimal lossy WebP VP8 header (keyframe or non-keyframe).
func writeWebPVP8(t *testing.T, path string, width, height uint16, keyframe bool) {
	t.Helper()
	buf := make([]byte, 30)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 22)
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8 ")
	binary.LittleEndian.PutUint32(buf[16:20], 10)
	if !keyframe {
		buf[20] = 0x01
	}
	buf[23], buf[24], buf[25] = 0x9d, 0x01, 0x2a
	binary.LittleEndian.PutUint16(buf[26:28], width&0x3fff)
	binary.LittleEndian.PutUint16(buf[28:30], height&0x3fff)
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatalf("write vp8 %s: %v", path, err)
	}
}

// writeWebPVP8L writes a minimal lossless WebP VP8L header.
func writeWebPVP8L(t *testing.T, path string, width, height uint32, hasAlpha bool) {
	t.Helper()
	buf := make([]byte, 25)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 17)
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8L")
	binary.LittleEndian.PutUint32(buf[16:20], 5)
	buf[20] = 0x2f
	bits := ((width - 1) & 0x3fff) | (((height - 1) & 0x3fff) << 14)
	if hasAlpha {
		bits |= 1 << 28
	}
	binary.LittleEndian.PutUint32(buf[21:25], bits)
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatalf("write vp8l %s: %v", path, err)
	}
}

func makeFakeProcEntry(t *testing.T, procDir, pid, comm, cmdline string) {
	t.Helper()
	dir := filepath.Join(procDir, pid)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("mkdir proc %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0o600); err != nil {
		t.Fatalf("write comm: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmdline), 0o600); err != nil {
		t.Fatalf("write cmdline: %v", err)
	}
}

func makeSolidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}
