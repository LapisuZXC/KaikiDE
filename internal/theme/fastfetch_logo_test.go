package theme_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type fastfetchLogo struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Width  int    `json:"width"`
}

type logoEnv struct {
	home, cfgDir, dataDir, userThemes string
	svc                               *theme.Service
}

// newLogoEnv gives a service where only fastfetch is installed, so Apply runs the
// shell target and nothing else needs faking.
func newLogoEnv(t *testing.T) logoEnv {
	t.Helper()
	home := t.TempDir()
	e := logoEnv{
		home:       home,
		cfgDir:     filepath.Join(home, ".config"),
		dataDir:    filepath.Join(home, ".local", "share", "kaiki"),
		userThemes: filepath.Join(home, ".config", "kaiki", "themes"),
	}
	for _, d := range []string{e.userThemes, filepath.Join(e.dataDir, "logos"), filepath.Join(e.cfgDir, "fastfetch")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	e.svc = newWithBaseThemes(t, theme.Deps{
		HomeDir:       home,
		ConfigDir:     e.cfgDir,
		DataDir:       e.dataDir,
		SystemDataDir: filepath.Join(home, "no-system-data"),
		StateFile:     filepath.Join(home, ".cache", "kaiki", "state.json"),
		UserThemesDir: e.userThemes,
		LookPath: func(bin string) (string, error) {
			if bin == "fastfetch" {
				return "/usr/bin/fastfetch", nil
			}
			return "", os.ErrNotExist
		},
	})
	return e
}

func (e logoEnv) apply(t *testing.T, id string) fastfetchLogo {
	t.Helper()
	rep, err := e.svc.Apply(context.Background(), id, theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply(%s): %v", id, err)
	}
	if rep.Failed != 0 {
		t.Fatalf("Apply(%s) had failures: %+v", id, rep.Results)
	}
	var cfg struct {
		Logo fastfetchLogo `json:"logo"`
	}
	raw := readFileStr(t, filepath.Join(e.cfgDir, "fastfetch", "config.jsonc"))
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("fastfetch config is not JSON: %v\n%s", err, raw)
	}
	return cfg.Logo
}

func (e logoEnv) logoPath() string {
	return filepath.Join(e.cfgDir, "fastfetch", "kaiki-logo.png")
}

func writePNG(t *testing.T, path string, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// twoPixel is one opaque red pixel and one transparent pixel: enough to see both a
// recolor and that transparency survives it.
func twoPixel() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 0})
	return img
}

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // test-owned temp path
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

// assertTinted checks that every visible pixel carries the accent color and that at
// least one pixel is visible.
func assertTinted(t *testing.T, img image.Image, r, g, b uint8) {
	t.Helper()
	visible := 0
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			px, ok := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if !ok || px.A == 0 {
				continue
			}
			visible++
			if px.R != r || px.G != g || px.B != b {
				t.Fatalf("pixel (%d,%d) = %v, want rgb(%d,%d,%d)", x, y, px, r, g, b)
			}
		}
	}
	if visible == 0 {
		t.Fatal("tinted logo has no visible pixels")
	}
}

func TestFastfetchBuiltinLogoIsTintedToAccent(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)

	for _, tc := range []struct {
		id      string
		r, g, b uint8
	}{
		{"kage", 0xdc, 0xdc, 0xde},
		{"yomi", 0xc4, 0xb5, 0xdc},
		{"shiro", 0x2b, 0x30, 0x3a},
	} {
		logo := e.apply(t, tc.id)
		if logo.Type != "kitty-direct" || logo.Source != e.logoPath() || logo.Width != 22 {
			t.Fatalf("%s: logo = %+v, want kitty-direct %s width 22", tc.id, logo, e.logoPath())
		}
		assertTinted(t, decodePNG(t, e.logoPath()), tc.r, tc.g, tc.b)
	}
}

func TestFastfetchUserLogoShadowsBuiltin(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	writePNG(t, filepath.Join(e.dataDir, "logos", "yomi.png"), twoPixel())

	e.apply(t, "yomi")
	img := decodePNG(t, e.logoPath())
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 1 {
		t.Fatalf("logo size = %v, want the user's 2x1 file", img.Bounds())
	}
	assertTinted(t, img, 0xc4, 0xb5, 0xdc)
	if px := color.NRGBAModel.Convert(img.At(1, 0)).(color.NRGBA); px.A != 0 {
		t.Errorf("transparent pixel became %v", px)
	}
}

// A child theme's fastfetch block replaces the parent's whole, so a colored sticker
// in a theme that extends a built-in is not tinted by the inherited "tint": true.
func TestFastfetchChildBlockReplacesParentAndKeepsColors(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	want := writePNG(t, filepath.Join(e.dataDir, "logos", "sticker.png"), twoPixel())
	writeJSONFile(t, filepath.Join(e.userThemes, "sticker.json"),
		`{"extends": "yomi", "label": "Sticker", "fastfetch": {"logo": "sticker.png", "width": 30}}`)

	logo := e.apply(t, "sticker")
	if logo.Type != "kitty-direct" || logo.Width != 30 {
		t.Fatalf("logo = %+v, want kitty-direct width 30", logo)
	}
	got, err := os.ReadFile(e.logoPath())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("untinted logo was not copied byte for byte")
	}
}

func TestFastfetchMissingLogoFallsBackAndValidateWarns(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	writeJSONFile(t, filepath.Join(e.userThemes, "lost.json"),
		`{"extends": "yomi", "label": "Lost", "fastfetch": {"logo": "nope.png"}}`)
	writeJSONFile(t, filepath.Join(e.userThemes, "plain.json"),
		`{"label": "Plain", "colors": {"bg0": "#0e0d12", "accent1": "#c4b5dc"}}`)

	for _, id := range []string{"lost", "plain"} {
		// A logo left by an earlier theme must not outlive the switch.
		writePNG(t, e.logoPath(), twoPixel())
		logo := e.apply(t, id)
		if logo.Type != "" || logo.Source != "" {
			t.Errorf("%s: logo = %+v, want the default logo", id, logo)
		}
		if _, err := os.Stat(e.logoPath()); !os.IsNotExist(err) {
			t.Errorf("%s: stale %s left behind (err=%v)", id, e.logoPath(), err)
		}
	}

	results, err := e.svc.ValidateAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		warned := strings.Contains(strings.Join(r.Warnings, "\n"), "nope.png")
		if r.ID == "lost" && (!r.Valid || !warned) {
			t.Errorf("lost: %+v, want valid with a nope.png warning", r)
		}
		if r.ID != "lost" && warned {
			t.Errorf("%s: unexpected logo warning %v", r.ID, r.Warnings)
		}
	}
}

func TestFastfetchLogoMustBePlainPNGName(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	for name, logo := range map[string]string{
		"escape": "../secret.png",
		"notpng": "logo.jpg",
		// Lowercase only: kaiki pack copies *.png, so Cat.PNG would load but not travel.
		"upper": "Cat.PNG",
	} {
		writeJSONFile(t, filepath.Join(e.userThemes, name+".json"),
			`{"label": "X", "fastfetch": {"logo": `+mustQuoteJSON(logo)+`}}`)
	}
	writeJSONFile(t, filepath.Join(e.userThemes, "wide.json"),
		`{"label": "X", "fastfetch": {"logo": "a.png", "width": 500}}`)

	results, err := e.svc.ValidateAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		switch r.ID {
		case "escape", "notpng", "upper", "wide":
			if r.Valid {
				t.Errorf("%s: valid, want a schema error", r.ID)
			}
		}
	}
}

// Exporting a built-in theme carries its logo, so the bundle still shows the icon on
// a machine whose kaiki has different built-in logos.
func TestFastfetchExportIncludesBuiltinLogo(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	rep, err := e.svc.Export(context.Background(), "yomi", filepath.Join(t.TempDir(), "yomi.tar.gz"), theme.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Logos != 1 {
		t.Errorf("Logos = %d, want the built-in yomi.png", rep.Logos)
	}
}

func pngBytes(t *testing.T, img image.Image) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// hugePNGHeader declares a 100000x100000 image in a few bytes: decoding it would
// allocate tens of gigabytes, so kaiki must refuse it from the header alone.
func hugePNGHeader() []byte {
	ihdr := []byte("IHDR")
	ihdr = binary.BigEndian.AppendUint32(ihdr, 100000)
	ihdr = binary.BigEndian.AppendUint32(ihdr, 100000)
	ihdr = append(ihdr, 8, 6, 0, 0, 0) // 8-bit RGBA
	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, 13)
	out = append(out, ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
}

func TestFastfetchOversizedLogoIsRefused(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	if err := os.WriteFile(filepath.Join(e.dataDir, "logos", "bomb.png"), hugePNGHeader(), 0o600); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(e.userThemes, "bomb.json"),
		`{"extends": "yomi", "label": "Bomb", "fastfetch": {"logo": "bomb.png", "tint": true}}`)

	if logo := e.apply(t, "bomb"); logo.Source != "" {
		t.Errorf("logo = %+v, want the default logo", logo)
	}
	results, err := e.svc.ValidateAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.ID == "bomb" && !strings.Contains(strings.Join(r.Warnings, "\n"), "too large") {
			t.Errorf("bomb warnings = %v, want a size warning", r.Warnings)
		}
	}
}

// A bundle exported from a built-in theme carries the built-in logo. Installing it
// would shadow the built-in art for every theme with that name and outlive the
// imported theme, so import keeps the built-in one.
func TestFastfetchImportSkipsBuiltinLogoNames(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	arc := writeSyntheticTarGz(t, []tarEntrySpec{
		{name: "theme.json", body: `{"id":"kage-copy","extends":"kage","label":"Kage Copy"}`},
		{name: "logos/kage.png", body: pngBytes(t, twoPixel())},
	})
	if _, err := e.svc.Import(context.Background(), arc, theme.ImportOptions{}); err != nil {
		t.Fatalf("Import: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.dataDir, "logos", "kage.png")); !os.IsNotExist(err) {
		t.Errorf("built-in logo name was installed into the user logos dir (err=%v)", err)
	}
}

func TestFastfetchImportRejectsNonPNGLogo(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	arc := writeSyntheticTarGz(t, []tarEntrySpec{
		{name: "theme.json", body: `{"id":"fake","label":"Fake","colors":{"bg0":"#0e0d12","accent1":"#c4b5dc"}}`},
		{name: "logos/fake.png", body: "not a png"},
	})
	if _, err := e.svc.Import(context.Background(), arc, theme.ImportOptions{}); err == nil {
		t.Error("Import accepted a logos/ file that is not a PNG")
	}
}

// Logo names are trimmed when a theme loads, so a sibling's " shared.png" still
// protects shared.png when the theme that installed it is deleted.
func TestFastfetchDeleteKeepsLogoOfSiblingWithSpacedName(t *testing.T) {
	t.Parallel()
	e := newLogoEnv(t)
	arc := writeSyntheticTarGz(t, []tarEntrySpec{
		{name: "theme.json", body: `{"id":"owner","label":"Owner","fastfetch":{"logo":"shared.png"},"colors":{"bg0":"#0e0d12","accent1":"#c4b5dc"}}`},
		{name: "logos/shared.png", body: pngBytes(t, twoPixel())},
	})
	if _, err := e.svc.Import(context.Background(), arc, theme.ImportOptions{}); err != nil {
		t.Fatalf("Import: %v", err)
	}
	writeJSONFile(t, filepath.Join(e.userThemes, "sibling.json"),
		`{"extends": "yomi", "label": "Sibling", "fastfetch": {"logo": " shared.png"}}`)
	if _, err := e.svc.Delete("owner", theme.DeleteOptions{NoBackup: true}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.dataDir, "logos", "shared.png")); err != nil {
		t.Errorf("sibling's logo was deleted: %v", err)
	}
}
