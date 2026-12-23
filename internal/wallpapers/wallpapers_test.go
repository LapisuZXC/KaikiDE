package wallpapers_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/wallpapers"
)

func TestList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		user, system []string
		want         []string
	}{
		{"nothing", nil, nil, nil},
		{"system only", nil, []string{"b.png", "a.jpg"}, []string{"system/a.jpg", "system/b.png"}},
		{"user only", []string{"a.webp"}, nil, []string{"user/a.webp"}},
		{"merged by name", []string{"b.png"}, []string{"a.png", "c.png"}, []string{"system/a.png", "user/b.png", "system/c.png"}},
		{"user file wins", []string{"a.png"}, []string{"a.png", "b.png"}, []string{"user/a.png", "system/b.png"}},
		{"other files are left out", []string{".hidden.png", "note.txt", "x\ny.png", `x\y.png`}, []string{"a.PNG"}, []string{"system/a.PNG"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			for root, names := range map[string][]string{"user": tc.user, "system": tc.system} {
				for _, name := range names {
					dir := filepath.Join(tmp, root, "yomi")
					if err := os.MkdirAll(dir, 0o750); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			files, err := wallpapers.List(filepath.Join(tmp, "user"), filepath.Join(tmp, "system"), "yomi")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range files {
				root := "user"
				if f.System {
					root = "system"
				}
				if f.Path != filepath.Join(tmp, root, "yomi", f.Name) {
					t.Errorf("path of %s = %s", f.Name, f.Path)
				}
				got = append(got, root+"/"+f.Name)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("List = %v, want %v", got, tc.want)
			}
		})
	}
}
