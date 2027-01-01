package app_test

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/launcher"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// documentedConfigs maps a section of docs/config.md to the structs a user's
// file is read into. A settings file with a struct gets a line here, and
// from then on a new key cannot land without its line in the docs.
func documentedConfigs() map[string][]any {
	return map[string][]any{
		"anim.json":    {anim.Config{}},
		"overlay.json": {overlay.Config{}},
		"fonts.json":   {theme.FontConfig{}},
		"ui.json":      {theme.UIOverride{}},
		"desktop.json": {desktop.Patch{}},
		"sounds.json":  {sound.Config{}},
		"lang.json":    {lang.Order{}},
		// Its marks are read by a method of their own and checked by review.
		"launcher.json": {launcher.Config{}},
		// The per-app rules are read key by key and checked by review.
		"notifications.json": {notify.Settings{}},
		"theme.json":         {theme.Settings{}},
		"targets.json":       {theme.DeclarativeTargetSpec{}},
		"themes/<id>.json":   {theme.RawTheme{}, theme.Palette{}},
	}
}

// handDocumented are the settings files read key by key, without a struct to
// walk: their section must exist, and its keys are checked by review.
func handDocumented() []string {
	return []string{"local.json", "calendar.json", "features.json", "pkg_user.lst", "pkg_aur.lst"}
}

func TestEveryConfigKeyIsInTheReference(t *testing.T) {
	t.Parallel()

	sections := configDocSections(t)
	for file, types := range documentedConfigs() {
		body, ok := sections[file]
		if !ok {
			t.Errorf("docs/config.md has no section \"## `%s`\"", file)
			continue
		}
		for _, v := range types {
			for _, key := range jsonKeys(reflect.TypeOf(v), map[reflect.Type]bool{}) {
				if !strings.Contains(body, "`"+key+"`") {
					t.Errorf("docs/config.md, section %s: key `%s` of %T is not documented", file, key, v)
				}
			}
		}
	}
	for _, file := range handDocumented() {
		if _, ok := sections[file]; !ok {
			t.Errorf("docs/config.md has no section \"## `%s`\"", file)
		}
	}
}

// The walk itself: nested structs, pointers, lists and maps are followed, so
// a key added three levels down is still found.
func TestJSONKeysFollowsNestedTypes(t *testing.T) {
	t.Parallel()

	type leaf struct {
		Deep string `json:"deep"`
	}
	type root struct {
		Plain  string          `json:"plain,omitempty"`
		Ptr    *leaf           `json:"ptr"`
		List   []leaf          `json:"list"`
		ByName map[string]leaf `json:"by_name"`
		Hidden string          `json:"-"`
		NoTag  string
	}
	got := jsonKeys(reflect.TypeOf(root{}), map[reflect.Type]bool{})
	want := []string{"by_name", "deep", "list", "plain", "ptr"}
	if !slices.Equal(got, want) {
		t.Errorf("jsonKeys = %v, want %v", got, want)
	}
}

// configDocSections splits docs/config.md by its "## `name`" headings.
func configDocSections(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../docs/config.md")
	if err != nil {
		t.Fatalf("read docs/config.md: %v", err)
	}
	heading := regexp.MustCompile("(?m)^## (?:`([^`]+)`)?.*$")
	doc := string(raw)
	marks := heading.FindAllStringSubmatchIndex(doc, -1)
	sections := map[string]string{}
	for i, m := range marks {
		if m[2] < 0 {
			continue // a heading that is not a file name
		}
		end := len(doc)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		sections[doc[m[2]:m[3]]] = doc[m[1]:end]
	}
	return sections
}

// jsonKeys lists the JSON names a value of type t can carry, sorted.
func jsonKeys(t reflect.Type, seen map[reflect.Type]bool) []string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return nil
	}
	seen[t] = true
	var keys []string
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" {
			keys = append(keys, jsonKeys(f.Type, seen)...)
			continue
		}
		if name == "" || name == "-" {
			continue
		}
		keys = append(keys, name)
		keys = append(keys, jsonKeys(f.Type, seen)...)
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}
