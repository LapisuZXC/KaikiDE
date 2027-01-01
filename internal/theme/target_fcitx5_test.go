package theme_test

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// switchWithFcitx5 applies a theme in home as if only fcitx5 were installed.
func switchWithFcitx5(t *testing.T, home, id string) *fakeRunner {
	t.Helper()
	runner := &fakeRunner{}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir: home, ConfigDir: filepath.Join(home, ".config"), DataDir: filepath.Join(home, "data"),
		StateFile: filepath.Join(home, "state.json"), WaylandDisplay: "wayland-1",
		LookPath: func(name string) (string, error) {
			if name == "fcitx5" || name == "busctl" {
				return "/usr/bin/" + name, nil
			}
			return "", os.ErrNotExist
		},
		Runner: runner,
	})
	rep, err := svc.Apply(context.Background(), id, theme.ApplyOptions{NoNotify: true})
	if err != nil || rep.Failed != 0 {
		t.Fatalf("Apply(%s) = (failed %d, %v): %+v", id, rep.Failed, err, rep.Results)
	}
	return runner
}

func TestFcitx5FollowsTheTheme(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runner := switchWithFcitx5(t, home, "yomi")

	dir := filepath.Join(home, ".local", "share", "fcitx5", "themes", "kaiki")
	conf := readFileStr(t, filepath.Join(dir, "theme.conf"))
	for _, want := range []string{"HighlightCandidateColor=#e6e3f0", "Image=panel.svg", "Image=highlight.svg",
		// fcitx5 reads an optional color from a section of its own; written as
		// a plain key it is ignored without a word.
		"[InputPanel/CandidateCommentColor]\nValue=#aba6bf\n",
		"[InputPanel/HighlightCandidateLabelColor]\nValue=#c4b5dc\n",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("theme.conf lacks %q:\n%s", want, conf)
		}
	}
	for name, want := range map[string]string{
		"panel.svg":     `fill="#16141d"`,
		"highlight.svg": `fill="#3d3849"`,
		"prev.svg":      "#aba6bf",
		"next.svg":      "#aba6bf",
		"arrow.svg":     "#aba6bf",
		"radio.svg":     "#c4b5dc",
	} {
		svg := readFileStr(t, filepath.Join(dir, name))
		if !strings.Contains(svg, want) {
			t.Errorf("%s lacks %q:\n%s", name, want, svg)
		}
		if err := xml.Unmarshal([]byte(svg), new(struct{})); err != nil {
			t.Errorf("%s is not XML: %v", name, err)
		}
	}
	if got := readFileStr(t, filepath.Join(home, ".config", "fcitx5", "conf", "classicui.conf")); got != "Theme=kaiki\nDarkTheme=kaiki\nFont=\"JetBrainsMono Nerd Font 10\"\n" {
		t.Errorf("classicui.conf = %q", got)
	}
	// fcitx5 is asked to read the theme again and is never started by the question.
	reload := []string{
		"busctl", "--user", "--auto-start=no", "call", "org.fcitx.Fcitx5", "/controller",
		"org.fcitx.Fcitx.Controller1", "ReloadAddonConfig", "s", "classicui",
	}
	if !slices.ContainsFunc(runner.calls, func(c []string) bool { return slices.Equal(c, reload) }) {
		t.Errorf("no reload of classicui in %v", runner.calls)
	}
}

// The window's settings belong to the user: a theme they chose stays, and so
// does every other line of the file.
func TestFcitx5KeepsTheUsersChoice(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ have, want string }{
		"other theme": {
			"Theme=Nord-Dark\nDarkTheme=Nord-Dark\nFont=\"Sans 14\"\n",
			"Theme=Nord-Dark\nDarkTheme=Nord-Dark\nFont=\"Sans 14\"\n",
		},
		"stock theme": {
			"# Theme\nTheme=default\nFont=\"Sans 14\"\nDarkTheme=default-dark\n",
			"# Theme\nTheme=kaiki\nFont=\"Sans 14\"\nDarkTheme=kaiki\n",
		},
		"one of two": {
			"Theme=default\nDarkTheme=Nord-Dark\n",
			"Theme=kaiki\nDarkTheme=Nord-Dark\n",
		},
		"only a light theme chosen": {
			"Theme=Nord-Light\n",
			"Theme=Nord-Light\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			path := filepath.Join(home, ".config", "fcitx5", "conf", "classicui.conf")
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			writeJSONFile(t, path, c.have)
			switchWithFcitx5(t, home, "kage")
			if got := readFileStr(t, path); got != c.want {
				t.Errorf("classicui.conf = %q, want %q", got, c.want)
			}
		})
	}
}

// fcitx5 stretches what the margins leave of a picture. Nothing left is a hole
// in the panel or behind the chosen word.
func TestFcitx5PicturesAreLargerThanTheirMargins(t *testing.T) {
	t.Parallel()
	for _, radius := range []int{0, 4, 14, 32} {
		t.Run(strconv.Itoa(radius), func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			writeThemeUI(t, home, radius)
			switchWithFcitx5(t, home, "kage")
			dir := filepath.Join(home, ".local", "share", "fcitx5", "themes", "kaiki")
			conf := readFileStr(t, filepath.Join(dir, "theme.conf"))
			for section, picture := range map[string]string{
				"InputPanel/Background": "panel.svg", "InputPanel/Highlight": "highlight.svg",
				"Menu/Background": "panel.svg", "Menu/Highlight": "highlight.svg",
			} {
				var left, right, top, bottom, width, height int
				_, margins, ok := strings.Cut(conf, "["+section+"/Margin]\n")
				if !ok {
					t.Fatalf("no margins for %s:\n%s", section, conf)
				}
				if _, err := fmt.Sscanf(margins, "Left=%d\nRight=%d\nTop=%d\nBottom=%d", &left, &right, &top, &bottom); err != nil {
					t.Fatalf("margins of %s: %v", section, err)
				}
				svg := readFileStr(t, filepath.Join(dir, picture))
				_, size, _ := strings.Cut(svg, "width=")
				if _, err := fmt.Sscanf(strings.ReplaceAll(size, `"`, " "), " %d height= %d", &width, &height); err != nil {
					t.Fatalf("size of %s: %v", picture, err)
				}
				if width <= left+right || height <= top+bottom {
					t.Errorf("%s is %dx%d, its margins in %s take %dx%d", picture, width, height, section, left+right, top+bottom)
				}
			}
		})
	}
}

// writeThemeUI sets the corner radius of Kage as the settings hub does.
func writeThemeUI(t *testing.T, home string, radius int) {
	t.Helper()
	dir := filepath.Join(home, ".config", "kaiki")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(dir, "ui.json"), fmt.Sprintf(`{"themes": {"kage": {"radius": %d}}}`, radius))
}

// The font follows the theme until the user saves settings of their own.
func TestFcitx5FontFollowsUntilTheUserSavesTheFile(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	path := filepath.Join(home, ".config", "fcitx5", "conf", "classicui.conf")
	switchWithFcitx5(t, home, "kage")
	setThemeFont(t, home, "Noto Sans")
	switchWithFcitx5(t, home, "kage")
	if got := readFileStr(t, path); !strings.Contains(got, `Font="Noto Sans 10"`) {
		t.Errorf("the font did not follow the theme: %q", got)
	}
	writeJSONFile(t, path, "Theme=kaiki\nFont=\"Sans 14\"\n")
	switchWithFcitx5(t, home, "kage")
	if got := readFileStr(t, path); !strings.Contains(got, `Font="Sans 14"`) {
		t.Errorf("the user's font was replaced: %q", got)
	}
}

func setThemeFont(t *testing.T, home, family string) {
	t.Helper()
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "fonts.json"),
		fmt.Sprintf(`{"themes": {"kage": {"ui": %q}}}`, family))
}

func TestFcitx5SkippedWhenNotInstalled(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir: home, ConfigDir: filepath.Join(home, ".config"), DataDir: filepath.Join(home, "data"),
		StateFile: filepath.Join(home, "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})
	if _, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".config/fcitx5", ".local/share/fcitx5"} {
		if _, err := os.Stat(filepath.Join(home, path)); err == nil {
			t.Errorf("%s was created without fcitx5", path)
		}
	}
}
