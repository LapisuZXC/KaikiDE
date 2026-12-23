package theme_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// xcursorFile is a cursor file with one image of the nominal size 32: the
// ARGB pixels given, row by row.
func xcursorFile(width, height uint32, argb ...uint32) []byte {
	const imageType = 0xfffd0002
	words := []uint32{0, 16, 0x10000, 1, imageType, 32, 28, 36, imageType, 32, 1, width, height, 0, 0, 0}
	out := make([]byte, 0, 4*(len(words)+len(argb)))
	for _, w := range append(words, argb...) {
		out = binary.LittleEndian.AppendUint32(out, w)
	}
	copy(out, "Xcur")
	return out
}

// putFile writes a file and the directories above it.
func putFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	writeRawFile(t, path, data)
}

func solidCursor(side uint32, argb uint32) []byte {
	pix := make([]uint32, side*side)
	for i := range pix {
		pix[i] = argb
	}
	return xcursorFile(side, side, pix...)
}

func previewOf(t *testing.T, list []theme.CursorPreview, name string) theme.CursorPreview {
	t.Helper()
	for _, c := range list {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no cursor theme %q in %+v", name, list)
	return theme.CursorPreview{}
}

func shapeNames(c theme.CursorPreview) string {
	names := make([]string, 0, len(c.Shapes))
	for _, s := range c.Shapes {
		names = append(names, s.Shape)
	}
	return strings.Join(names, ",")
}

func TestCursorPreviewsRenderTheShapesOfEveryInstalledTheme(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	home := filepath.Dir(env.cfgDir)
	user := filepath.Join(home, ".local", "share", "icons", "UserCursor", "cursors")
	bibata := filepath.Join(home, "sys-icons", "Bibata-Modern-Classic", "cursors")

	// A 4x4 canvas with an opaque 2x1 arrow in it: the preview is the arrow, not the canvas.
	const red, none = 0xffff0000, 0
	putFile(t, filepath.Join(user, "left_ptr"), xcursorFile(4, 4,
		none, none, none, none,
		none, red, red, none,
		none, none, none, none,
		none, none, none, none))
	putFile(t, filepath.Join(user, "hand2"), solidCursor(3, 0xff00ff00))
	if err := os.Symlink("hand2", filepath.Join(user, "pointer")); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(user, "xterm"), solidCursor(5, 0xff0000ff))
	putFile(t, filepath.Join(user, "wait"), []byte("Xcur and then nothing a cursor has"))
	// No left_ptr: the arrow is the theme's `default`.
	putFile(t, filepath.Join(bibata, "default"), solidCursor(6, 0xffffffff))

	list := env.svc.CursorPreviews()
	if len(list) != 2 || list[0].Name != "Bibata-Modern-Classic" || list[1].Name != "UserCursor" {
		t.Fatalf("themes = %+v, want the two installed ones in the order of the status", list)
	}
	got := previewOf(t, list, "UserCursor")
	if shapeNames(got) != "arrow,pointer,text" {
		t.Fatalf("UserCursor shapes = %q, want arrow, pointer and text (wait is not a cursor file)", shapeNames(got))
	}
	cacheDir := filepath.Join(home, ".cache", "kaiki", "cursor-previews", "UserCursor")
	if got.Preview != got.Shapes[0].Path || filepath.Dir(got.Preview) != cacheDir || !strings.HasPrefix(filepath.Base(got.Preview), "arrow-") || filepath.Ext(got.Preview) != ".png" {
		t.Errorf("preview = %q, want the arrow's PNG in %s", got.Preview, cacheDir)
	}
	arrow := decodePNG(t, got.Preview)
	if b := arrow.Bounds(); b.Dx() != 2 || b.Dy() != 1 {
		t.Errorf("arrow preview is %v, want the 2x1 opaque part", b)
	}
	if r, g, b, a := arrow.At(arrow.Bounds().Min.X, arrow.Bounds().Min.Y).RGBA(); r != 0xffff || g != 0 || b != 0 || a != 0xffff {
		t.Errorf("arrow pixel = %x %x %x %x, want opaque red", r, g, b, a)
	}
	if b := decodePNG(t, got.Shapes[1].Path).Bounds(); b.Dx() != 3 {
		t.Errorf("pointer preview is %v, want the 3x3 image the symlink leads to", b)
	}

	bib := previewOf(t, list, "Bibata-Modern-Classic")
	if shapeNames(bib) != "arrow" || decodePNG(t, bib.Preview).Bounds().Dx() != 6 {
		t.Errorf("Bibata = %+v, want its `default` as the arrow", bib)
	}
}

// A theme that ships nothing readable is still a row of the picker.
func TestCursorPreviewsListAThemeWithoutReadableCursors(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)

	list := env.svc.CursorPreviews()
	got := previewOf(t, list, "UserCursor")
	if got.Preview != "" || got.Shapes == nil || len(got.Shapes) != 0 {
		t.Errorf("UserCursor = %+v, want no preview and an empty list of shapes", got)
	}
}

func TestCursorPreviewsAreCachedUntilTheCursorFileChanges(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	home := filepath.Dir(env.cfgDir)
	file := filepath.Join(home, ".local", "share", "icons", "UserCursor", "cursors", "left_ptr")
	putFile(t, file, solidCursor(2, 0xffff0000))

	first := previewOf(t, env.svc.CursorPreviews(), "UserCursor").Preview
	// The cached file is served as it is: a second listing does not render again.
	writeRawFile(t, first, []byte("kept"))
	if again := previewOf(t, env.svc.CursorPreviews(), "UserCursor").Preview; again != first || readFileStr(t, first) != "kept" {
		t.Errorf("second listing = %q (%q), want the cached %q untouched", again, readFileStr(t, again), first)
	}

	// An updated theme: the path changes with the file, so a viewer that
	// caches by path shows the new image, and the old one is not left behind.
	putFile(t, file, solidCursor(3, 0xff00ff00))
	next := previewOf(t, env.svc.CursorPreviews(), "UserCursor").Preview
	if next == first || decodePNG(t, next).Bounds().Dx() != 3 {
		t.Errorf("after the cursor changed the preview is %q, want a new 3x3 one", next)
	}
	if pathExistsForTest(first) {
		t.Errorf("the stale preview %s is still there", first)
	}

	// An uninstalled theme leaves no previews behind.
	if err := os.RemoveAll(filepath.Join(home, ".local", "share", "icons", "UserCursor")); err != nil {
		t.Fatal(err)
	}
	env.svc.CursorPreviews()
	if pathExistsForTest(filepath.Dir(next)) {
		t.Errorf("previews of the removed theme are still in %s", filepath.Dir(next))
	}
}

func TestCursorPreviewsFollowInheritsOnlyForAMissingShape(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	home := filepath.Dir(env.cfgDir)
	icons := filepath.Join(home, ".local", "share", "icons")
	putFile(t, filepath.Join(icons, "UserCursor", "cursors", "left_ptr"), solidCursor(2, 0xffff0000))
	putFile(t, filepath.Join(icons, "UserCursor", "cursors", "text"), solidCursor(3, 0xffff0000))
	putFile(t, filepath.Join(icons, "UserCursor", "index.theme"), []byte("[Icon Theme]\nInherits=Child\n"))
	// Child has its own text cursor and takes the arrow from its parent; the
	// two inherit each other, which must end.
	putFile(t, filepath.Join(icons, "Child", "cursors", "text"), solidCursor(5, 0xff0000ff))
	putFile(t, filepath.Join(icons, "Child", "index.theme"), []byte("# a comment\n[Other]\nInherits=Nowhere\n[Icon Theme]\nName=Child\nInherits = Missing , UserCursor\n"))

	child := previewOf(t, env.svc.CursorPreviews(), "Child")
	if shapeNames(child) != "arrow,text" {
		t.Fatalf("Child shapes = %q, want arrow (inherited) and text (its own)", shapeNames(child))
	}
	if decodePNG(t, child.Shapes[0].Path).Bounds().Dx() != 2 || decodePNG(t, child.Shapes[1].Path).Bounds().Dx() != 5 {
		t.Errorf("Child = %+v, want the parent's 2x2 arrow and its own 5x5 text", child)
	}
}

// A cursor theme is a download. A link that leads out of it must not make
// kaikid read, and publish as an image, a file somewhere else.
func TestCursorPreviewsDoNotFollowLinksOutOfTheTheme(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	home := filepath.Dir(env.cfgDir)
	outside := filepath.Join(home, "outside-cursor")
	putFile(t, outside, solidCursor(2, 0xffff0000))
	cursors := filepath.Join(home, ".local", "share", "icons", "UserCursor", "cursors")
	if err := os.Symlink(outside, filepath.Join(cursors, "left_ptr")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../../../../outside-cursor", filepath.Join(cursors, "default")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(cursors, "arrow"), 0o750); err != nil {
		t.Fatal(err)
	}

	if got := previewOf(t, env.svc.CursorPreviews(), "UserCursor"); got.Preview != "" || len(got.Shapes) != 0 {
		t.Errorf("UserCursor = %+v, want no preview from a file outside the theme", got)
	}
}
