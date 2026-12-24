package receipt_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

const (
	helloSHA = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	worldSHA = "486ea46224d1bb4fb680f34f7c9ad96a8f24ec88be73ea8e5a6c65260e9cb8a7"
)

func sample() receipt.Receipt {
	return receipt.Receipt{
		Status:        receipt.StatusInstalled,
		Name:          "kaiki-jp",
		PackVersion:   "0.1.2",
		Source:        "https://example.org/extra",
		Pack:          "jp",
		Enabled:       true,
		Files:         []receipt.File{{Path: "/h/.config/hypr/user.d/jp.lua", Module: "wm", SHA256: helloSHA}},
		CreatedDirs:   []string{"/h/.config/hypr/user.d"},
		ConfigSkipped: []string{"fcitx5"},
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Parallel()
	store := receipt.Store{Dir: filepath.Join(t.TempDir(), "packs")}
	if _, found, err := store.Load("kaiki-jp"); found || err != nil {
		t.Fatalf("Load of nothing = (%v, %v)", found, err)
	}
	if err := store.Save(sample()); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.Load("kaiki-jp")
	want := sample()
	want.Format = 1
	if err != nil || !found || !reflect.DeepEqual(got, want) {
		t.Errorf("Load = (%+v, %v, %v), want %+v", got, found, err, want)
	}
	info, err := os.Stat(filepath.Join(store.Dir, "kaiki-jp.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("receipt file = (%v, %v), want mode 0600", info, err)
	}
}

// The name becomes a file name, so anything but one plain segment is refused
// by every method that would build a path from it.
func TestNamesNeverLeaveTheDirectory(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	store := receipt.Store{Dir: filepath.Join(base, "packs")}
	for _, name := range []string{"", ".", "..", "../x", "a/b", "/etc/x", "A", "a.b", "-a", "a b", "a\x00", "日本", strings.Repeat("a", 129)} {
		r := sample()
		r.Name = name
		if err := store.Save(r); !errors.Is(err, receipt.ErrInvalidName) {
			t.Errorf("Save(%q) = %v, want ErrInvalidName", name, err)
		}
		if _, _, err := store.Load(name); !errors.Is(err, receipt.ErrInvalidName) {
			t.Errorf("Load(%q) = %v, want ErrInvalidName", name, err)
		}
		if _, err := store.KeepPrior(name, []byte("x"), 0o644); !errors.Is(err, receipt.ErrInvalidName) {
			t.Errorf("KeepPrior(%q) = %v, want ErrInvalidName", name, err)
		}
	}
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Errorf("a refused name wrote %v", entries)
	}
}

func TestNameFromAnyText(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"kaiki-jp":               "kaiki-jp",
		"My Rice":                "my-rice",
		"../../etc/passwd":       "etc-passwd",
		"  --x.y--  ":            "x-y",
		"日本":                     "pack",
		"":                       "pack",
		strings.Repeat("ab", 90): strings.Repeat("ab", 32),
	} {
		if got := receipt.NameFrom(raw); got != want || !receipt.ValidName(got) {
			t.Errorf("NameFrom(%q) = %q, want %q", raw, got, want)
		}
	}
}

// A receipt that cannot be read is reported and stays byte for byte, also
// when something tries to save over it, and it does not hide the others.
func TestUnreadableReceiptIsReportedAndKept(t *testing.T) {
	t.Parallel()
	valid := `"format":1,"status":"installed","enabled":true`
	for what, body := range map[string]string{
		"not JSON":         "{",
		"a newer format":   `{"format":2,"status":"installed","name":"bad"}`,
		"no format":        `{"status":"installed","name":"bad"}`,
		"an unknown state": `{"format":1,"status":"half","name":"bad"}`,
		"another name":     `{` + valid + `,"name":"good"}`,
		"a relative path":  `{` + valid + `,"name":"bad","files":[{"path":"x","sha256":"` + helloSHA + `"}]}`,
		"an unclean path":  `{` + valid + `,"name":"bad","files":[{"path":"/a/../b","sha256":"` + helloSHA + `"}]}`,
		"a bad hash":       `{` + valid + `,"name":"bad","files":[{"path":"/a","sha256":"zz"}]}`,
		"a prior outside":  `{` + valid + `,"name":"bad","files":[{"path":"/a","sha256":"` + helloSHA + `","prior":{"sha256":"../../x"}}]}`,
		"a relative dir":   `{` + valid + `,"name":"bad","created_dirs":["x"]}`,
	} {
		store := receipt.Store{Dir: t.TempDir()}
		good := sample()
		good.Name = "good"
		if err := store.Save(good); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(store.Dir, "bad.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := store.Load("bad"); !errors.Is(err, receipt.ErrUnreadable) || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: Load = %v, want ErrUnreadable naming the file", what, err)
		}
		bad := sample()
		bad.Name = "bad"
		if err := store.Save(bad); !errors.Is(err, receipt.ErrUnreadable) {
			t.Errorf("%s: Save = %v, want ErrUnreadable", what, err)
		}
		list, broken, err := store.List()
		if err != nil || len(list) != 1 || list[0].Name != "good" || len(broken) != 1 || broken[0].Name != "bad" {
			t.Errorf("%s: List = (%+v, %+v, %v)", what, list, broken, err)
		}
		if got, _ := os.ReadFile(filepath.Clean(path)); string(got) != body {
			t.Errorf("%s: the file became %q", what, got)
		}
	}
}

// A link in place of a receipt could point the next write anywhere.
func TestSymlinkedReceiptIsUnreadable(t *testing.T) {
	t.Parallel()
	store := receipt.Store{Dir: t.TempDir()}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(store.Dir, "kaiki-jp.json")); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(sample()); !errors.Is(err, receipt.ErrUnreadable) {
		t.Errorf("Save = %v, want ErrUnreadable", err)
	}
	if got, _ := os.ReadFile(filepath.Clean(target)); string(got) != "mine" {
		t.Errorf("the link's target became %q", got)
	}
}

func TestListWithoutDirectoryIsEmpty(t *testing.T) {
	t.Parallel()
	store := receipt.Store{Dir: filepath.Join(t.TempDir(), "none")}
	list, broken, err := store.List()
	if len(list) != 0 || len(broken) != 0 || err != nil {
		t.Errorf("List = (%v, %v, %v)", list, broken, err)
	}
}

// Dropping the copies of one receipt leaves the ones asked to stay, and any
// copy the receipt does not name.
func TestPriorsAreKeptAndDropped(t *testing.T) {
	t.Parallel()
	store := receipt.Store{Dir: filepath.Join(t.TempDir(), "packs")}
	hello, err := store.KeepPrior("kaiki-jp", []byte("hello"), 0o640)
	if err != nil || hello.SHA256 != helloSHA || hello.Mode != 0o640 {
		t.Fatalf("KeepPrior = (%+v, %v)", hello, err)
	}
	world, err := store.KeepPrior("kaiki-jp", []byte("world"), 0o644)
	if err != nil || world.SHA256 != worldSHA {
		t.Fatalf("KeepPrior = (%+v, %v)", world, err)
	}
	r := sample()
	r.Files = []receipt.File{
		{Path: "/a", SHA256: worldSHA, Prior: &hello},
		{Path: "/b", SHA256: helloSHA, Prior: &world},
	}
	if err := store.DropPriors(r, []string{"/b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.PriorPath("kaiki-jp", hello)); !os.IsNotExist(err) {
		t.Errorf("the dropped copy is still there: %v", err)
	}
	if got, _ := os.ReadFile(store.PriorPath("kaiki-jp", world)); string(got) != "world" {
		t.Errorf("the kept copy = %q", got)
	}
	if err := store.DropPriors(r, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "kaiki-jp")); !os.IsNotExist(err) {
		t.Errorf("an empty directory stayed: %v", err)
	}
}
