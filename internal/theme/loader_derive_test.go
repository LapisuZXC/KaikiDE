package theme_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestBuiltinThemesDiscoverLoadAndValidate(t *testing.T) {
	t.Parallel()

	svc := newWithBaseThemes(t, theme.Deps{
		StateFile: filepath.Join(t.TempDir(), "state.json"),
	})

	list, err := svc.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("List len = %d, want 3 themes", len(list))
	}
	wantOrder := []string{"kage", "yomi", "shiro"}
	for i, wantID := range wantOrder {
		if list[i].ID != wantID {
			t.Errorf("list[%d].ID = %q, want %q", i, list[i].ID, wantID)
		}
		if len(list[i].Swatches) != 3 {
			t.Errorf("list[%d].Swatches = %v, want 3 swatch colors", i, list[i].Swatches)
		}
	}

	results, err := svc.ValidateAll()
	if err != nil {
		t.Fatalf("ValidateAll failed: %v", err)
	}
	for _, r := range results {
		if !r.Valid || len(r.Errors) > 0 || len(r.Warnings) > 0 {
			t.Errorf("theme %s has validation issues: errors=%v warnings=%v", r.ID, r.Errors, r.Warnings)
		}
	}
}

func TestMinimalThemeDerivationDarkAndLight(t *testing.T) {
	t.Parallel()

	userDir := t.TempDir()
	writeJSONFile(t, filepath.Join(userDir, "minimal-dark.json"), `{"label":"Minimal Dark","colors":{"bg0":"#11131a","accent1":"#5ce1e6"}}`)
	writeJSONFile(t, filepath.Join(userDir, "minimal-light.json"), `{"label":"Minimal Light","colors":{"bg0":"#f5f6fa","accent1":"#2a5bd7"}}`)

	svc := newWithBaseThemes(t, theme.Deps{UserThemesDir: userDir})

	assertMinimalTheme(t, svc, "minimal-dark", "dark")
	assertMinimalTheme(t, svc, "minimal-light", "light")
}

func assertMinimalTheme(t *testing.T, svc *theme.Service, id, wantVariant string) {
	t.Helper()
	got, err := svc.Load(id)
	if err != nil {
		t.Fatalf("Load %s: %v", id, err)
	}
	if got.Variant != wantVariant || len(got.ANSI) != 16 || got.Colors.Accent2 == "" || got.Colors.FG0 == "" {
		t.Errorf("%s: variant=%s ansi=%d colors=%+v", id, got.Variant, len(got.ANSI), got.Colors)
	}
	if res := theme.Validate(got); !res.Valid {
		t.Errorf("%s validation errors: %v", id, res.Errors)
	}
}

func TestThemeInheritanceVariantFlipAndCycleDetection(t *testing.T) {
	t.Parallel()

	userDir := t.TempDir()
	// Parent with explicit "variant":"dark" verifies stale variant reset when bg0 becomes light.
	writeJSONFile(t, filepath.Join(userDir, "explicit-dark.json"), `{
		"label": "Explicit Dark",
		"variant": "dark",
		"cursor": "custom-cursor",
		"clock": {"style": "outline", "position": "top-left"},
		"ui": {"radius": 8, "glow_intensity": 0.4, "layout": "shrine"},
		"anim": {"window_style": "smoke", "intensity": "full", "speed": "smooth", "blur_enabled": true},
		"colors": {"bg0": "#101114", "accent1": "#39c5bb", "accent2": "#a8d8ff"}
	}`)
	writeJSONFile(t, filepath.Join(userDir, "flipped-light.json"), `{
		"extends": "explicit-dark",
		"label": "Flipped Light",
		"default_wallpaper": "flipped.png",
		"anim": {"window_style": "paper", "blur_enabled": false},
		"colors": {"bg0": "#f3f7fc", "accent1": "#0d7c86"}
	}`)
	writeJSONFile(t, filepath.Join(userDir, "cyc-a.json"), `{"extends":"cyc-b","colors":{"bg0":"#101114"}}`)
	writeJSONFile(t, filepath.Join(userDir, "cyc-b.json"), `{"extends":"cyc-a","colors":{"bg0":"#101114"}}`)

	svc := newWithBaseThemes(t, theme.Deps{UserThemesDir: userDir})

	child, err := svc.Load("flipped-light")
	if err != nil {
		t.Fatalf("Load flipped-light: %v", err)
	}
	if child.Variant != "light" || child.Cursor != "custom-cursor" || child.DefaultWallpaper != "flipped.png" {
		t.Errorf("flipped-light = %+v, want light variant inheriting cursor and overriding default_wallpaper", child)
	}
	if child.Clock.Style != "outline" || child.Clock.Position != "top-left" || child.Clock.Size != "M" {
		t.Errorf("flipped-light clock = %+v, want inherited outline/top-left/M", child.Clock)
	}
	if child.UI.Radius != 8 || child.UI.GlowIntensity != 0.0 || child.UI.Layout != "shrine" {
		t.Errorf("flipped-light ui = %+v, want radius=8, glow reset to 0.0 on flip, layout=shrine", child.UI)
	}
	if child.Anim.WindowStyle != "paper" || child.Anim.Intensity != "full" || child.Anim.Speed != "smooth" || child.Anim.BlurEnabled == nil || *child.Anim.BlurEnabled {
		t.Errorf("flipped-light anim = %+v, want paper + inherited full/smooth + blur_enabled=false", child.Anim)
	}
	if child.Colors.Accent2 == "#a8d8ff" {
		t.Errorf("accent2 was not re-derived on dark->light flip")
	}
	if res := theme.Validate(child); !res.Valid {
		t.Errorf("flipped-light validation errors: %v", res.Errors)
	}

	if _, err := svc.Load("cyc-a"); !errors.Is(err, theme.ErrCyclicInheritance) {
		t.Errorf("cycle err = %v, want ErrCyclicInheritance", err)
	}
}

func TestValidateDetectsLowWCAGContrastAndBadFields(t *testing.T) {
	t.Parallel()

	userDir := t.TempDir()
	writeJSONFile(t, filepath.Join(userDir, "bad-contrast.json"), `{
		"label": "Bad",
		"colors": {
			"bg0": "#101114",
			"fg0": "#22252b",
			"fg1": "#22252b",
			"accent1": "#181a1f",
			"accent1_fg": "#1e2026"
		}
	}`)
	svc := newWithBaseThemes(t, theme.Deps{UserThemesDir: userDir})
	resolved, err := svc.Load("bad-contrast")
	if err != nil {
		t.Fatalf("Load bad-contrast: %v", err)
	}
	res := theme.Validate(resolved)
	if res.Valid || len(res.Errors) != 4 {
		t.Errorf("bad-contrast errors = %v (len %d), want all 4 WCAG failures", res.Errors, len(res.Errors))
	}

	// Verify metadata validation and the remaining 10 derived palette fields.
	broken := resolved
	broken.ID = ""
	broken.Label = ""
	broken.Variant = "sepia"
	broken.Colors.BG1 = "not-hex"
	broken.Colors.OK = "#12"
	resBroken := theme.Validate(broken)
	if resBroken.Valid || len(resBroken.Errors) < 5 {
		t.Errorf("broken metadata/palette errors = %v, want >= 5 errors", resBroken.Errors)
	}
}

func TestLoaderRejectsABrokenThemeFileWithoutBlockingTheOthers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		filename string
		content  string
	}{
		{"reserved next", "next.json", `{"colors":{"bg0":"#101114"}}`},
		{"dotdot id", "..json", `{"colors":{"bg0":"#101114"}}`},
		{"uppercase id", "BadName.json", `{"colors":{"bg0":"#101114"}}`},
		{"newline in label", "ok-id.json", `{"label":"Line1\nLine2","colors":{"bg0":"#101114"}}`},
		{"space in cursor", "ok-id.json", `{"cursor":"foo bar","colors":{"bg0":"#101114"}}`},
		{"traversal wallpaper", "ok-id.json", `{"default_wallpaper":"../secret.png","colors":{"bg0":"#101114"}}`},
		{"newline in clock.style", "ok-id.json", `{"clock":{"style":"editorial\nbad"},"colors":{"bg0":"#101114"}}`},
		{"ui.radius out of range", "ok-id.json", `{"ui":{"radius":64},"colors":{"bg0":"#101114"}}`},
		{"ui.border_width out of range", "ok-id.json", `{"ui":{"border_width":-1},"colors":{"bg0":"#101114"}}`},
		{"ui.glow_intensity out of range", "ok-id.json", `{"ui":{"glow_intensity":1.5},"colors":{"bg0":"#101114"}}`},
		{"invalid anim window_style", "ok-id.json", `{"anim":{"window_style":"wobbly-bogus"},"colors":{"bg0":"#101114"}}`},
		{"invalid anim speed", "ok-id.json", `{"anim":{"speed":"ludicrous"},"colors":{"bg0":"#101114"}}`},
		{"fonts.size too small", "ok-id.json", `{"fonts":{"size":5},"colors":{"bg0":"#101114"}}`},
		{"fonts.size too large", "ok-id.json", `{"fonts":{"size":33},"colors":{"bg0":"#101114"}}`},
		{"newline in fonts.ui", "ok-id.json", `{"fonts":{"ui":"Inter\nBad"},"colors":{"bg0":"#101114"}}`},
		{"quote in fonts.mono", "ok-id.json", `{"fonts":{"mono":"Mono\"Inject"},"colors":{"bg0":"#101114"}}`},
		{"corrupt json", "ok-id.json", `{broken`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeJSONFile(t, filepath.Join(dir, tc.filename), tc.content)
			svc := newWithBaseThemes(t, theme.Deps{UserThemesDir: dir})

			id := strings.TrimSuffix(tc.filename, ".json")
			if _, err := svc.Load(id); !errors.Is(err, theme.ErrInvalidTheme) {
				t.Errorf("Load(%q) err = %v, want ErrInvalidTheme", id, err)
			}
			if got, err := svc.CurrentID(); err != nil || got != "kage" {
				t.Errorf("CurrentID = (%q, %v), want kage", got, err)
			}
			if got, err := svc.ResolveTargetID("shiro"); err != nil || got != "shiro" {
				t.Errorf("ResolveTargetID(shiro) = (%q, %v), want shiro", got, err)
			}
			assertBrokenThemeListed(t, svc, id)
		})
	}
}

// assertBrokenThemeListed checks that both listings show the three built-in
// themes as usable and id as broken, with a reason.
func assertBrokenThemeListed(t *testing.T, svc *theme.Service, id string) {
	t.Helper()
	list, err := svc.List()
	if err != nil || len(list) != 4 {
		t.Fatalf("List = (%+v, %v), want 4 entries", list, err)
	}
	for _, it := range list {
		if (it.Error != "") != (it.ID == id) {
			t.Errorf("List entry %q error = %q, want an error only for %q", it.ID, it.Error, id)
		}
	}
	results, err := svc.ValidateAll()
	if err != nil || len(results) != 4 {
		t.Fatalf("ValidateAll = (%+v, %v), want 4 results", results, err)
	}
	for _, r := range results {
		if r.Valid == (r.ID == id) {
			t.Errorf("ValidateAll %q valid = %v, errors = %v", r.ID, r.Valid, r.Errors)
		}
	}
}

func TestBrokenThemeFailsOnlyForItselfAndItsChildren(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dir := filepath.Join(home, ".config", "kaiki", "themes")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(dir, "wip.json"), `{broken`)
	writeJSONFile(t, filepath.Join(dir, "child.json"), `{"extends":"wip","label":"Child"}`)
	// A broken user copy of a built-in theme must not fall back to the built-in in silence.
	writeJSONFile(t, filepath.Join(dir, "yomi.json"), `{broken`)
	svc := newWithBaseThemes(t, theme.Deps{HomeDir: home})

	for _, id := range []string{"wip", "child", "yomi"} {
		if _, err := svc.Apply(t.Context(), id, theme.ApplyOptions{DryRun: true}); !errors.Is(err, theme.ErrInvalidTheme) || !strings.Contains(err.Error(), ".json") {
			t.Errorf("Apply(%q) err = %v, want ErrInvalidTheme naming the file", id, err)
		}
	}
	if _, err := svc.Apply(t.Context(), "kage", theme.ApplyOptions{DryRun: true}); err != nil {
		t.Errorf("Apply(kage) next to broken files: %v", err)
	}

	if err := svc.SaveState(theme.State{Theme: "kage"}); err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]string{"next": "shiro", "prev": "shiro"} {
		if got, err := svc.ResolveTargetID(target); err != nil || got != want {
			t.Errorf("ResolveTargetID(%s) = (%q, %v), want %q: broken themes are skipped", target, got, err, want)
		}
	}

	// The broken theme stays the active one: falling back would switch the
	// desktop to another theme because of a typo.
	if err := svc.SaveState(theme.State{Theme: "wip"}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.CurrentID(); err != nil || got != "wip" {
		t.Errorf("CurrentID = (%q, %v), want wip", got, err)
	}
	if got, err := svc.ResolveTargetID("next"); err != nil || got == "" || got == "wip" || got == "child" || got == "yomi" {
		t.Errorf("next from a broken theme = (%q, %v), want a usable theme", got, err)
	}
}

func TestThemeStateCurrentNextPrev(t *testing.T) {
	t.Parallel()

	statePath := filepath.Join(t.TempDir(), "state.json")
	svc := newWithBaseThemes(t, theme.Deps{StateFile: statePath})

	cur, err := svc.CurrentID()
	if err != nil || cur != "kage" {
		t.Fatalf("default CurrentID = (%q, %v), want kage", cur, err)
	}
	next, err := svc.ResolveTargetID("next")
	if err != nil || next != "yomi" {
		t.Errorf("next = (%q, %v), want yomi", next, err)
	}
	prev, err := svc.ResolveTargetID("prev")
	if err != nil || prev != "shiro" {
		t.Errorf("prev = (%q, %v), want shiro", prev, err)
	}
}

func TestDeriveANSIForegroundContrastOnBG0(t *testing.T) {
	t.Parallel()

	svc := newWithBaseThemes(t, theme.Deps{
		StateFile: filepath.Join(t.TempDir(), "state.json"),
	})
	for _, id := range []string{"kage", "yomi", "shiro"} {
		resolved, err := svc.Load(id)
		if err != nil {
			t.Fatalf("Load(%q) failed: %v", id, err)
		}
		wantAnim := map[string]string{"kage": "smoke", "yomi": "swarm", "shiro": "paper"}[id]
		if resolved.Anim.WindowStyle != wantAnim {
			t.Errorf("%s Anim.WindowStyle = %q, want %q", id, resolved.Anim.WindowStyle, wantAnim)
		}
		bg, err := wcag.ParseHex(resolved.Colors.BG0)
		if err != nil {
			t.Fatalf("ParseHex(BG0): %v", err)
		}
		for i := 1; i < len(resolved.ANSI); i++ {
			fg, err := wcag.ParseHex(resolved.ANSI[i])
			if err != nil {
				t.Fatalf("%s ANSI[%d] invalid hex %q: %v", id, i, resolved.ANSI[i], err)
			}
			if ratio := wcag.ContrastRatio(fg, bg); ratio < 4.5 {
				t.Errorf("%s ANSI[%d] (%s) on BG0 (%s) contrast = %.2f:1, want >= 4.5:1", id, i, resolved.ANSI[i], resolved.Colors.BG0, ratio)
			}
		}
	}
}

func TestFontsDefaultsAndInheritance(t *testing.T) {
	t.Parallel()

	userDir := t.TempDir()
	writeJSONFile(t, filepath.Join(userDir, "no-fonts.json"), `{"label":"No Fonts","colors":{"bg0":"#101114","accent1":"#5ce1e6"}}`)
	writeJSONFile(t, filepath.Join(userDir, "font-parent.json"), `{
		"label": "Font Parent",
		"fonts": {
			"ui": "Inter",
			"mono": "Iosevka Nerd Font",
			"cjk": "Noto Sans CJK SC",
			"size": 11,
			"fallback": ["Noto Color Emoji"],
			"packages": ["inter-font", "ttc-iosevka"]
		},
		"colors": {"bg0":"#101114","accent1":"#5ce1e6"}
	}`)
	writeJSONFile(t, filepath.Join(userDir, "font-child.json"), `{
		"extends": "font-parent",
		"label": "Font Child",
		"fonts": {
			"ui": "IBM Plex Sans",
			"size": 12
		}
	}`)

	svc := newWithBaseThemes(t, theme.Deps{UserThemesDir: userDir})

	def, err := svc.Load("no-fonts")
	if err != nil {
		t.Fatalf("Load no-fonts: %v", err)
	}
	if def.Fonts.UI != "JetBrainsMono Nerd Font" || def.Fonts.Mono != "JetBrainsMono Nerd Font" || def.Fonts.CJK != "Noto Sans CJK JP" || def.Fonts.Size != 10 {
		t.Errorf("default fonts = %+v, want JetBrainsMono Nerd Font / Noto Sans CJK JP / 10", def.Fonts)
	}

	child, err := svc.Load("font-child")
	if err != nil {
		t.Fatalf("Load font-child: %v", err)
	}
	if child.Fonts.UI != "IBM Plex Sans" || child.Fonts.Size != 12 {
		t.Errorf("child overridden fonts = %+v, want ui=IBM Plex Sans size=12", child.Fonts)
	}
	if child.Fonts.Mono != "Iosevka Nerd Font" || child.Fonts.CJK != "Noto Sans CJK SC" {
		t.Errorf("child inherited fonts = %+v, want mono=Iosevka Nerd Font cjk=Noto Sans CJK SC", child.Fonts)
	}
	if len(child.Fonts.Fallback) != 1 || child.Fonts.Fallback[0] != "Noto Color Emoji" || len(child.Fonts.Packages) != 2 {
		t.Errorf("child inherited fallback/packages = %+v", child.Fonts)
	}
}

func writeJSONFile(t *testing.T, path, content string) {
	t.Helper()
	// gosec's taint analysis (G703) flags this helper or not depending on
	// unrelated edits elsewhere in the package's tests. Every caller passes
	// a path under t.TempDir().
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { // #nosec G703 -- test helper, paths under t.TempDir()
		t.Fatalf("write %s: %v", path, err)
	}
}

// mustWriteThemeFile creates the directories on the way too.
func mustWriteThemeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, path, content)
}
