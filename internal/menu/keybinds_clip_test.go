package menu_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestKeybindsCategoriesAndCatalogExclusions(t *testing.T) {
	t.Parallel()

	wantCats := []string{"all", "configuration", "windows", "apps"}
	if got := menu.KeybindCategories(); !slices.Equal(got, wantCats) {
		t.Fatalf("KeybindCategories() = %v, want %v", got, wantCats)
	}

	svc := menu.NewService(menu.Deps{})
	ctx := context.Background()
	for _, removed := range []string{"media", "tools", "rice", "invalid-cat"} {
		if _, err := svc.Keybinds(ctx, removed, ""); !errors.Is(err, menu.ErrInvalidCategory) {
			t.Errorf("Keybinds(%q) err = %v, want ErrInvalidCategory", removed, err)
		}
	}

	catalog, err := svc.Keybinds(ctx, "all", "")
	if err != nil {
		t.Fatalf("Keybinds(all): %v", err)
	}
	if len(catalog) == 0 {
		t.Fatal("catalog must not be empty")
	}
	for _, entry := range catalog {
		if entry.Category == "media" || entry.Category == "tools" || entry.Category == "rice" {
			t.Errorf("catalog entry %+v has removed category", entry)
		}
		if len(entry.Keys) >= 4 && entry.Keys[:4] == "XF86" {
			t.Errorf("catalog entry %+v must not contain XF86 key", entry)
		}
	}
}

func TestKeybindsMergeLiveCleaningAndExclusions(t *testing.T) {
	t.Parallel()

	binds := []hypripc.Bind{
		// Compatible live overrides keep curated action and update command.
		{Modmask: 64, Key: "return", Dispatcher: "exec", Arg: "kitty --single-instance"},
		{Modmask: 65, Key: "t", Dispatcher: "exec", Arg: "~/.local/bin/kaiki ui theme"},
		{Modmask: 64, Key: "d", Dispatcher: "exec", Arg: "fuzzel"},
		// Incompatible live overrides must NOT keep stale catalog action or category.
		{Modmask: 64, Key: "f", Dispatcher: "exec", Arg: "firefox"},
		{Modmask: 64, Key: "e", Dispatcher: "exec", Arg: "obsidian"},
		// A media command on an ordinary key is a bind like any other.
		{Modmask: 64, Key: "space", Dispatcher: "exec", Arg: "playerctl play-pause"},
		// Configuration (theme/wallpaper/clock) and cleaned ~/.local/bin/ labels.
		{Modmask: 65, Key: "w", Dispatcher: "exec", Arg: "~/.local/bin/kaiki ui settings"},
		{Modmask: 65, Key: "up", Dispatcher: "exec", Arg: "~/.local/bin/kaiki theme wallpaper next"},
		{Modmask: 65, Key: "down", Dispatcher: "exec", Arg: "~/.local/bin/kaiki theme wallpaper prev"},
		{Modmask: 65, Key: "n", Dispatcher: "exec", Arg: "~/.local/bin/custom-app --flag"},
		// Window dispatchers.
		{Modmask: 64, Key: "v", Dispatcher: "togglefloating", Arg: ""},
		{Modmask: 64, Key: "left", Dispatcher: "movefocus", Arg: "left"},
		{Modmask: 64, Key: "s", Dispatcher: "togglespecialworkspace", Arg: "magic"},
		{Modmask: 65, Key: "s", Dispatcher: "movetoworkspace", Arg: "special:magic"},
		// Hardware keys are left out; kaiki's own tools are not.
		{Modmask: 0, Key: "XF86AudioRaiseVolume", Dispatcher: "exec", Arg: "wpctl set-volume @DEFAULT_AUDIO_SINK@ 5%+"},
		{Modmask: 0, Key: "XF86MonBrightnessUp", Dispatcher: "exec", Arg: "brightnessctl s 10%+"},
		{Modmask: 64, Key: "m", Dispatcher: "exec", Arg: "~/.local/bin/kaiki menu power"},
		{Modmask: 65, Key: "v", Dispatcher: "exec", Arg: "~/.local/bin/kaiki ui clip"},
		{Modmask: 64, Key: "slash", Dispatcher: "exec", Arg: "~/.local/bin/kaiki ui keybinds"},
		{Modmask: 65, Key: "p", Dispatcher: "exec", Arg: "~/.local/bin/screenshot-edit"},
	}
	// Add 10 workspace switch and 10 move-to-workspace binds.
	for i := 1; i <= 10; i++ {
		key := string(rune('0' + (i % 10)))
		arg := "10"
		if i < 10 {
			arg = string(rune('0' + i))
		}
		binds = append(binds,
			hypripc.Bind{Modmask: 64, Key: key, Dispatcher: "workspace", Arg: arg},
			hypripc.Bind{Modmask: 65, Key: key, Dispatcher: "movetoworkspace", Arg: arg},
		)
	}

	all, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "all", "")
	if err != nil {
		t.Fatalf("Keybinds(all): %v", err)
	}
	byKeys := make(map[string]menu.KeybindEntry, len(all))
	for _, entry := range all {
		byKeys[entry.Keys] = entry
	}

	if e := byKeys["SUPER+RETURN"]; e.Source != "merged" || e.Command != "kitty --single-instance" || e.Category != "apps" {
		t.Errorf("SUPER+RETURN = %+v, want merged kitty apps bind", e)
	}
	if e := byKeys["SUPER+SHIFT+T"]; e.Source != "merged" || e.Category != "configuration" || e.Command != "~/.local/bin/kaiki ui theme" {
		t.Errorf("SUPER+SHIFT+T = %+v, want merged configuration bind", e)
	}
	if e := byKeys["SUPER+D"]; e.Source != "merged" || e.Category != "apps" || e.Command != "fuzzel" {
		t.Errorf("SUPER+D = %+v, want merged launcher apps bind", e)
	}
	if e := byKeys["SUPER+F"]; e.Source != "live" || e.Category != "apps" || e.Action != "firefox" || e.Command != "firefox" {
		t.Errorf("SUPER+F = %+v, want live apps firefox (not stale fullscreen)", e)
	}
	if e := byKeys["SUPER+E"]; e.Source != "live" || e.Category != "apps" || e.Action != "obsidian" {
		t.Errorf("SUPER+E = %+v, want live apps obsidian (not stale thunar)", e)
	}
	if e := byKeys["SUPER+SHIFT+W"]; e.Source != "merged" || e.Category != "configuration" || e.Action != "Settings" || e.Command != "~/.local/bin/kaiki ui settings" {
		t.Errorf("SUPER+SHIFT+W = %+v, want merged Settings", e)
	}
	if e := byKeys["SUPER+SHIFT+UP"]; e.Category != "configuration" || e.Action != "Next wallpaper" {
		t.Errorf("SUPER+SHIFT+UP = %+v, want configuration Next wallpaper", e)
	}
	if e := byKeys["SUPER+SHIFT+DOWN"]; e.Category != "configuration" || e.Action != "Previous wallpaper" {
		t.Errorf("SUPER+SHIFT+DOWN = %+v, want configuration Previous wallpaper", e)
	}
	if e := byKeys["SUPER+SHIFT+N"]; e.Category != "apps" || e.Action != "custom-app --flag" || e.Command != "~/.local/bin/custom-app --flag" {
		t.Errorf("SUPER+SHIFT+N = %+v, want cleaned label without ~/.local/bin/", e)
	}
	if e := byKeys["SUPER+V"]; e.Source != "merged" || e.Category != "windows" || e.Action != "Toggle floating window" {
		t.Errorf("SUPER+V = %+v, want merged Toggle floating window", e)
	}
	if e := byKeys["SUPER+LEFT"]; e.Category != "windows" || e.Action != "Focus left" {
		t.Errorf("SUPER+LEFT = %+v, want windows Focus left", e)
	}
	if e := byKeys["SUPER+S"]; e.Category != "windows" || e.Action != "Toggle scratchpad (magic)" {
		t.Errorf("SUPER+S = %+v, want windows Toggle scratchpad (magic)", e)
	}
	if e := byKeys["SUPER+SHIFT+S"]; e.Category != "windows" || e.Action != "Move window to scratchpad (magic)" {
		t.Errorf("SUPER+SHIFT+S = %+v, want windows Move window to scratchpad (magic)", e)
	}

	for keys, action := range map[string]string{
		"SUPER+SPACE": "playerctl play-pause", "SUPER+M": "kaiki menu power", "SUPER+SHIFT+V": "kaiki ui clip",
		"SUPER+SLASH": "kaiki ui keybinds", "SUPER+SHIFT+P": "screenshot-edit",
	} {
		if e := byKeys[keys]; e.Action != action {
			t.Errorf("%s = %+v, want action %q", keys, e, action)
		}
	}

	// Collapsed workspace ranges.
	if e := byKeys["SUPER+1-0"]; e.Category != "windows" || e.Action != "Switch workspace (1-10)" {
		t.Errorf("SUPER+1-0 = %+v, want collapsed Switch workspace (1-10)", e)
	}
	if e := byKeys["SUPER+SHIFT+1-0"]; e.Category != "windows" || e.Action != "Move window to workspace (1-10)" {
		t.Errorf("SUPER+SHIFT+1-0 = %+v, want collapsed Move window to workspace (1-10)", e)
	}
	for _, shouldBeAbsent := range []string{
		"SUPER+1", "SUPER+0", "SUPER+SHIFT+1", "SUPER+SHIFT+0",
		"XF86AUDIORAISEVOLUME", "XF86MONBRIGHTNESSUP",
	} {
		if e, exists := byKeys[shouldBeAbsent]; exists {
			t.Errorf("unexpected bind %s present: %+v", shouldBeAbsent, e)
		}
	}
}

func TestKeybindsSingleWorkspaceNotCollapsed(t *testing.T) {
	t.Parallel()

	hypr := &fakeHypr{
		binds: []hypripc.Bind{{Modmask: 64, Key: "1", Dispatcher: "workspace", Arg: "1"}},
	}
	entries, err := menu.NewService(menu.Deps{Hypr: hypr}).Keybinds(context.Background(), "windows", "workspace")
	if err != nil {
		t.Fatalf("Keybinds: %v", err)
	}
	if len(entries) != 1 || entries[0].Keys != "SUPER+1" || entries[0].Action != "Switch to workspace 1" {
		t.Fatalf("entries = %+v, want single SUPER+1 Switch to workspace 1", entries)
	}
}

func TestKeybindsMultilingualFilterAndValidation(t *testing.T) {
	t.Parallel()

	hypr := &fakeHypr{
		binds: []hypripc.Bind{
			{Modmask: 65, Key: "n", Dispatcher: "exec", Arg: "obsidian"},
			{Modmask: 65, Key: "r", Dispatcher: "exec", Arg: "reader --заметки"},
			{Modmask: 65, Key: "t", Dispatcher: "exec", Arg: "kaiki ui theme"},
		},
	}
	svc := menu.NewService(menu.Deps{Hypr: hypr})
	ctx := context.Background()

	ruMatches, err := svc.Keybinds(ctx, "apps", "ЗАМЕТКИ")
	if err != nil || len(ruMatches) != 1 || ruMatches[0].Keys != "SUPER+SHIFT+R" {
		t.Errorf("RU filter = (%+v, %v), want SUPER+SHIFT+R", ruMatches, err)
	}
	cfgMatches, err := svc.Keybinds(ctx, "configuration", "SWITCHER")
	if err != nil || len(cfgMatches) != 1 || cfgMatches[0].Keys != "SUPER+SHIFT+T" {
		t.Errorf("cfg filter = (%+v, %v), want SUPER+SHIFT+T", cfgMatches, err)
	}
	enMatches, err := svc.Keybinds(ctx, "apps", "obsidian")
	if err != nil || len(enMatches) != 1 || enMatches[0].Keys != "SUPER+SHIFT+N" {
		t.Errorf("EN filter = (%+v, %v), want SUPER+SHIFT+N", enMatches, err)
	}
	if _, err := svc.Keybinds(ctx, "invalid-cat", ""); !errors.Is(err, menu.ErrInvalidCategory) {
		t.Errorf("invalid category err = %v, want ErrInvalidCategory", err)
	}
}

func TestKeybindsFallbackCancelAndRunMenu(t *testing.T) {
	t.Parallel()

	fallbackSvc := menu.NewService(menu.Deps{Hypr: &fakeHypr{bindsErr: hypripc.ErrUnavailable}})
	entries, err := fallbackSvc.Keybinds(context.Background(), "", "kitty")
	if err != nil || len(entries) != 1 || entries[0].Source != "catalog" {
		t.Fatalf("fallback entries = (%+v, %v), want catalog SUPER+RETURN", entries, err)
	}

	ctxCanceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fallbackSvc.Keybinds(ctxCanceled, "all", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled Keybinds err = %v, want context.Canceled", err)
	}

	badPickSvc := menu.NewService(menu.Deps{Picker: &fakePicker{pickID: "bind:0foo"}})
	if _, err := badPickSvc.RunKeybindsMenu(context.Background(), "apps", "kitty"); !errors.Is(err, menu.ErrInvalidEntry) {
		t.Errorf("trailing garbage bind id err = %v, want ErrInvalidEntry", err)
	}

	hypr := &fakeHypr{}
	svc := menu.NewService(menu.Deps{Hypr: hypr, Picker: &fakePicker{pickID: "bind:0"}})
	chosen, err := svc.RunKeybindsMenu(context.Background(), "apps", "kitty")
	if err != nil || chosen.Keys != "SUPER+RETURN" {
		t.Fatalf("RunKeybindsMenu = (%+v, %v), want SUPER+RETURN", chosen, err)
	}
	if !slices.Equal(hypr.execCmds, []string{"kitty"}) {
		t.Errorf("hypr.Exec calls = %v, want [kitty]", hypr.execCmds)
	}
}

func TestClipListAndGracefulSkip(t *testing.T) {
	t.Parallel()

	if _, err := menu.NewService(menu.Deps{Runner: &fakeRunner{}}).ClipList(context.Background()); !errors.Is(err, menu.ErrUnavailable) {
		t.Errorf("ClipList without cliphist = %v, want ErrUnavailable", err)
	}

	entries, err := menu.NewService(menu.Deps{Runner: newFakeClipRunner(nil)}).ClipList(context.Background())
	if err != nil || len(entries) != 2 {
		t.Fatalf("ClipList = (%+v, %v), want 2 entries", entries, err)
	}
	if !entries[0].IsImage || entries[0].Format != "png" || entries[0].Dims != "1920x1080" || entries[0].Size != "128 KiB" {
		t.Errorf("entries[0] = %+v, want png 1920x1080 128 KiB", entries[0])
	}
	if entries[1].IsImage || entries[1].Preview != "こんにちは KaikiDE" {
		t.Errorf("entries[1] = %+v, want text entry", entries[1])
	}
}

func TestClipCopyAndDelete(t *testing.T) {
	t.Parallel()

	pngBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a}
	runner := newFakeClipRunner(pngBytes)
	svc := menu.NewService(menu.Deps{Runner: runner})
	ctx := context.Background()

	if err := svc.ClipCopy(ctx, "42\t[[ binary data 128 KiB png 1920x1080 ]]"); err != nil {
		t.Fatalf("ClipCopy: %v", err)
	}
	if last := runner.calls[len(runner.calls)-1]; last.name != "wl-copy" || !bytes.Equal(last.stdin, pngBytes) {
		t.Errorf("wl-copy call = (%q, %x), want raw PNG bytes", last.name, last.stdin)
	}
	if err := svc.ClipDelete(ctx, "41\tこんにちは KaikiDE"); err != nil {
		t.Fatalf("ClipDelete: %v", err)
	}
}

func TestRunClipMenuCopyWipeAndDecline(t *testing.T) {
	t.Parallel()

	runner := newFakeClipRunner([]byte("copied-payload"))
	svc := menu.NewService(menu.Deps{Runner: runner, Picker: &fakePicker{pickID: "41"}})
	chosen, err := svc.RunClipMenu(context.Background())
	if err != nil || chosen.ID != "41" {
		t.Fatalf("RunClipMenu(copy) = (%+v, %v), want id 41", chosen, err)
	}

	declinedRunner := newFakeClipRunner(nil)
	declinedPicker := &fakePicker{pickID: "clip:wipe", confirm: false}
	if _, err := menu.NewService(menu.Deps{Runner: declinedRunner, Picker: declinedPicker}).RunClipMenu(context.Background()); !errors.Is(err, menu.ErrCanceled) {
		t.Fatalf("declined wipe err = %v, want ErrCanceled", err)
	}
	if len(declinedRunner.calls) != 1 {
		t.Errorf("declined wipe must only call cliphist list, got %+v", declinedRunner.calls)
	}

	wipeRunner := newFakeClipRunner(nil)
	wipePicker := &fakePicker{pickID: "clip:wipe", confirm: true}
	if _, err := menu.NewService(menu.Deps{Runner: wipeRunner, Picker: wipePicker}).RunClipMenu(context.Background()); err != nil {
		t.Fatalf("RunClipMenu(wipe): %v", err)
	}
	if last := wipeRunner.calls[len(wipeRunner.calls)-1]; !slices.Equal(last.args, []string{"wipe"}) {
		t.Errorf("last cliphist call = %+v, want wipe", last)
	}
}

func newFakeClipRunner(decoded []byte) *fakeRunner {
	return &fakeRunner{
		bins: map[string]bool{"cliphist": true, "wl-copy": true},
		handler: func(name string, args []string, _ []byte) ([]byte, []byte, error) {
			if name == "cliphist" && len(args) == 1 && args[0] == "list" {
				return []byte("42\t[[ binary data 128 KiB png 1920x1080 ]]\n41\tこんにちは KaikiDE\n"), nil, nil
			}
			if name == "cliphist" && len(args) == 1 && args[0] == "decode" {
				return decoded, nil, nil
			}
			return nil, nil, nil
		},
	}
}

// A bind for the settings hub is a configuration bind under any of its
// commands: a section's own, or `kaiki ui wallpaper` from an older keybind file.
func TestKeybindsSettingsHubCommands(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		arg, key, combo, source string
	}{
		{"kaiki ui wallpaper", "w", "SUPER+SHIFT+W", "merged"},
		{"kaiki ui settings fonts", "w", "SUPER+SHIFT+W", "merged"},
		{"kaiki ui settings", "f", "SUPER+SHIFT+F", "live"},
	} {
		binds := []hypripc.Bind{{Modmask: 65, Key: tc.key, Dispatcher: "exec", Arg: tc.arg}}
		all, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "all", "")
		if err != nil {
			t.Fatalf("Keybinds(all): %v", err)
		}
		found := false
		for _, e := range all {
			if e.Keys != tc.combo {
				continue
			}
			found = true
			if e.Source != tc.source || e.Category != "configuration" || e.Action != "Settings" || e.Command != tc.arg {
				t.Errorf("%s → %q = %+v, want %s configuration Settings", tc.combo, tc.arg, e, tc.source)
			}
		}
		if !found {
			t.Errorf("%s → %q is not listed", tc.combo, tc.arg)
		}
	}
}
