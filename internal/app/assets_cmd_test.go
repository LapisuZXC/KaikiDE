package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/assets"
)

func TestRunCLIAssetsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"assets", "help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Usage: kaiki assets") {
		t.Fatalf("assets help: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunCLIAssetsImportListAndErrors(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	srcDir := t.TempDir()
	goodPath := filepath.Join(srcDir, "wall.png")
	writeAppTestPNG(t, goodPath, image.NewRGBA(image.Rect(0, 0, 1920, 1080)))

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"assets", "--json", "import", "onibi", goodPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("assets import: code=%d stderr=%q", code, stderr.String())
	}
	var imported assets.WallpaperEntry
	if err := json.Unmarshal(stdout.Bytes(), &imported); err != nil {
		t.Fatalf("invalid import json: %v (%q)", err, stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"assets", "--json", "list", "onibi"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("assets list: code=%d stderr=%q", code, stderr.String())
	}
	var list []assets.WallpaperEntry
	if err := json.Unmarshal(stdout.Bytes(), &list); err != nil || len(list) != 1 || list[0].Path != imported.Path {
		t.Fatalf("unexpected list output: list=%+v err=%v", list, err)
	}

	grayPath := filepath.Join(srcDir, "gray.png")
	writeAppTestPNG(t, grayPath, image.NewGray(image.Rect(0, 0, 1920, 1080)))
	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"assets", "import", "onibi", grayPath}, &stdout, &stderr); code != 1 {
		t.Fatalf("gray import exit code = %d, want 1", code)
	}
}

func TestRunCLIAssetsRejectsBadArgs(t *testing.T) {
	cases := [][]string{
		{"assets", "unknown"},
		{"assets", "list"},
		{"assets", "import"},
		{"assets", "import", "--min-width=0", "onibi", "x.png"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("args=%v code=%d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

func writeAppTestPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if rg, ok := img.(*image.RGBA); ok {
		for y := range rg.Bounds().Dy() {
			for x := range rg.Bounds().Dx() {
				rg.SetRGBA(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}
}
