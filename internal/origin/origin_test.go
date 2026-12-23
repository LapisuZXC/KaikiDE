package origin_test

import (
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
)

type look struct {
	Style string `json:"style,omitempty"`
	Size  string `json:"size,omitempty"`
	Blur  *bool  `json:"blur,omitempty"`
}

func ptr(v bool) *bool { return &v }

func TestFieldsListsOnlyWhatIsSet(t *testing.T) {
	t.Parallel()

	got := origin.Fields(look{Style: "cloth", Blur: ptr(false)})
	if len(got) != 2 || string(got["style"]) != `"cloth"` || string(got["blur"]) != "false" {
		t.Errorf("Fields = %v, want style and blur only", got)
	}
	if got := origin.Fields(nil); len(got) != 0 {
		t.Errorf("Fields(nil) = %v, want empty", got)
	}
}

func TestLayersNamesTheLayerOfEachField(t *testing.T) {
	t.Parallel()

	themeSrc := origin.Sources{"style": {Layer: origin.Theme, Theme: "base"}}
	cases := []struct {
		name      string
		effective look
		theme     look
		userTheme look
		want      origin.Sources
	}{
		{
			name:      "built-in values",
			effective: look{Style: "cloth", Size: "M"},
			want: origin.Sources{
				"style": {Layer: origin.Default},
				"size":  {Layer: origin.Default},
			},
		},
		{
			name:      "the theme's value, set by the parent it extends",
			effective: look{Style: "smoke", Size: "M"},
			theme:     look{Style: "smoke"},
			want: origin.Sources{
				"style": {Layer: origin.Theme, Theme: "base"},
				"size":  {Layer: origin.Default},
			},
		},
		{
			name:      "a global key that differs from the theme and the default",
			effective: look{Style: "burn", Size: "L"},
			theme:     look{Style: "smoke"},
			want: origin.Sources{
				"style": {Layer: origin.User, File: "/c/x.json"},
				"size":  {Layer: origin.User, File: "/c/x.json"},
			},
		},
		{
			// A change in the hub saves the whole look for the theme, so
			// the entry also holds the fields the user never touched.
			name:      "of a saved override, only the fields that differ from the theme and the default",
			effective: look{Style: "smoke", Size: "L"},
			theme:     look{Style: "smoke"},
			userTheme: look{Style: "smoke", Size: "L"},
			want: origin.Sources{
				"style": {Layer: origin.Theme, Theme: "base"},
				"size":  {Layer: origin.UserTheme, File: "/c/x.json", Theme: "kage"},
			},
		},
		{
			name:      "a saved override that brings a themed field back to the default",
			effective: look{Style: "cloth", Size: "M"},
			theme:     look{Style: "smoke"},
			userTheme: look{Style: "cloth", Size: "M"},
			want: origin.Sources{
				"style": {Layer: origin.UserTheme, File: "/c/x.json", Theme: "kage"},
				"size":  {Layer: origin.Default},
			},
		},
		{
			// The global key was edited by hand after the override was
			// saved: the value in force is the global one.
			name:      "a global key that differs from the saved override",
			effective: look{Style: "burn", Size: "M"},
			theme:     look{Style: "smoke"},
			userTheme: look{Style: "paper", Size: "M"},
			want: origin.Sources{
				"style": {Layer: origin.User, File: "/c/x.json"},
				"size":  {Layer: origin.Default},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := origin.Layers{
				Effective: origin.Fields(tc.effective),
				Default:   origin.Fields(look{Style: "cloth", Size: "M"}),
				Theme:     origin.Fields(tc.theme),
				UserTheme: origin.Fields(tc.userTheme),
				ThemeID:   "kage",
				ThemeSrc:  themeSrc,
				File:      "/c/x.json",
			}.Sources()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Sources = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestLayersFallsBackToTheActiveThemeWithoutItsOrigin(t *testing.T) {
	t.Parallel()

	got := origin.Layers{
		Effective: origin.Fields(look{Size: "L"}),
		Theme:     origin.Fields(look{Size: "L"}),
		ThemeID:   "kage",
	}.Sources()
	want := origin.Sources{"size": {Layer: origin.Theme, Theme: "kage"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sources = %+v, want %+v", got, want)
	}
}

func TestLayersWithoutAFileHaveNoUserValues(t *testing.T) {
	t.Parallel()

	got := origin.Layers{
		Effective: origin.Fields(look{Style: "cloth", Size: "L"}),
		Default:   origin.Fields(look{Style: "cloth", Size: "M"}),
		Theme:     origin.Fields(look{Style: "smoke", Size: "L"}),
		ThemeID:   "kage",
		File:      "/c/x.json",
		NoFile:    true,
	}.Sources()
	want := origin.Sources{
		"style": {Layer: origin.Default},
		"size":  {Layer: origin.Theme, Theme: "kage"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sources = %+v, want %+v", got, want)
	}
}

func TestLayersCountADefaultValueOverTheThemeAsTheUsers(t *testing.T) {
	t.Parallel()

	got := origin.Layers{
		Effective: origin.Fields(look{Style: "cloth"}),
		Default:   origin.Fields(look{Style: "cloth"}),
		Theme:     origin.Fields(look{Style: "smoke"}),
		File:      "/c/x.json",
	}.Sources()
	if want := (origin.Sources{"style": {Layer: origin.User, File: "/c/x.json"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("Sources = %+v, want %+v", got, want)
	}
}

func TestSubAndPrefixedMoveBetweenAFileAndItsBlock(t *testing.T) {
	t.Parallel()

	all := origin.Sources{
		"anim.speed":  {Layer: origin.Theme, Theme: "kage"},
		"clock.style": {Layer: origin.Theme, Theme: "yomi"},
	}
	sub := all.Sub("anim")
	if want := (origin.Sources{"speed": {Layer: origin.Theme, Theme: "kage"}}); !reflect.DeepEqual(sub, want) {
		t.Errorf("Sub = %+v, want %+v", sub, want)
	}
	back := sub.Prefixed("anim")
	if want := (origin.Sources{"anim.speed": {Layer: origin.Theme, Theme: "kage"}}); !reflect.DeepEqual(back, want) {
		t.Errorf("Prefixed = %+v, want %+v", back, want)
	}
}
