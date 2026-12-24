package menu

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// Keybind catalog categories supported by KaikiDE.
const (
	CategoryAll           = "all"
	CategoryConfiguration = "configuration"
	CategoryWindows       = "windows"
	CategoryApps          = "apps"
)

// KeybindEntry describes a hotkey from the curated catalog and/or live Hyprland j/binds.
type KeybindEntry struct {
	// ID names the row: a search returns it under the same id as the full list.
	ID         string `json:"id"`
	Keys       string `json:"keys"`
	Action     string `json:"action"`
	Category   string `json:"category"`
	Command    string `json:"command,omitempty"`
	Dispatcher string `json:"dispatcher,omitempty"`
	Source     string `json:"source"`
	// Group and Subgroup come from a `[Group|Subgroup]` description prefix, or
	// default to the category's title; UIs group and filter rows by them.
	Group string `json:"group,omitempty"`
	// GroupMark is the kanji shown beside the group's name, if it has one.
	GroupMark string `json:"group_mark,omitempty"`
	Subgroup  string `json:"subgroup,omitempty"`
	// Caps are the readable names of Keys, one per key, for a UI to draw.
	Caps []string `json:"caps,omitempty"`
	// FinalCaps are the keys after the modifiers when the row stands for several
	// binds (the four arrows); the last of Caps then names them all.
	FinalCaps []string `json:"final_caps,omitempty"`
	// Submap names the submap the bind works in; empty for a global bind.
	Submap string `json:"submap,omitempty"`
	// Trigger is "hold" or "release" for a bind that does not fire on a press.
	Trigger string `json:"trigger,omitempty"`
	// AlsoBound marks a key with several binds: Hyprland runs all of them.
	AlsoBound bool `json:"also_bound,omitempty"`
	// File is the config file the bind is written in, by its v1/config.files id,
	// and Line its line there. Both are left out when they are not certain; a row
	// that stands for several binds has them only when all of its binds agree.
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`

	// SearchOnly marks a plain media key: its cap says what it does, so only a
	// search lists it.
	SearchOnly bool `json:"search_only,omitempty"`
}

// Label is the action with what else a reader has to know about the bind, for
// the text frontends.
func (e KeybindEntry) Label() string {
	var notes []string
	if e.Submap != "" {
		notes = append(notes, "in submap "+e.Submap)
	}
	if e.Trigger != "" {
		notes = append(notes, "on "+e.Trigger)
	}
	if e.AlsoBound {
		notes = append(notes, "also bound")
	}
	if len(notes) == 0 {
		return e.Action
	}
	return e.Action + " (" + strings.Join(notes, ", ") + ")"
}

// KeybindCategories returns the list of supported keybind filter categories.
func KeybindCategories() []string {
	return []string{CategoryAll, CategoryConfiguration, CategoryWindows, CategoryApps}
}

// lockModifiers are the Caps Lock and Num Lock bits of a modmask.
const lockModifiers = 2 | 16

// FormatModmask decodes a Hyprland modifier bitmask (64=SUPER, 8=ALT, 4=CTRL,
// 1=SHIFT, 2=CAPS, 32=MOD3, 128=MOD5).
func FormatModmask(modmask int) string {
	return strings.Join(modifierNames(modmask), "+")
}

// modifierNames lists the modifiers in the order a combo is written. Num Lock
// is left out: a lock state is not a key anyone presses.
func modifierNames(modmask int) []string {
	var mods []string
	for _, m := range []struct {
		bit  int
		name string
	}{{64, "SUPER"}, {8, "ALT"}, {4, "CTRL"}, {1, "SHIFT"}, {2, "CAPS"}, {32, "MOD3"}, {128, "MOD5"}} {
		if modmask&m.bit != 0 {
			mods = append(mods, m.name)
		}
	}
	return mods
}

// NormalizeCombo builds the canonical text representation of a key combination.
func NormalizeCombo(modmask int, key string) string {
	cleanKey := strings.ToUpper(strings.TrimSpace(key))
	mods := FormatModmask(modmask)
	if mods == "" {
		return cleanKey
	}
	if cleanKey == "" {
		return mods
	}
	return mods + "+" + cleanKey
}

// Keybinds merges the curated KaikiDE catalog with live Hyprland bindings,
// filtering by category and query (see FilterKeybinds).
func (s *Service) Keybinds(ctx context.Context, category, query string) ([]KeybindEntry, error) {
	cat, err := normalizeCategory(category)
	if err != nil {
		return nil, err
	}

	liveBinds, err := s.fetchLiveBinds(ctx)
	if err != nil {
		return nil, err
	}
	entries := defaultKeybinds()
	if len(liveBinds) > 0 {
		entries = mergeKeybinds(curatedKeybinds(), liveBinds, s.bindPlaces())
	}
	assignKeybindIDs(entries)

	searching := strings.TrimSpace(query) != ""
	out := make([]KeybindEntry, 0, len(entries))
	for _, entry := range entries {
		if cat != CategoryAll && entry.Category != cat {
			continue
		}
		if entry.SearchOnly && !searching {
			continue
		}
		out = append(out, entry)
	}
	return FilterKeybinds(out, query), nil
}

func (s *Service) bindPlaces() BindPlaceFunc {
	if s.places == nil {
		return func(string, string) (string, int) { return "", 0 }
	}
	return s.places()
}

// joinPlace keeps in a collapsed row only what holds for another of its binds too.
func (e *KeybindEntry) joinPlace(file string, line int) {
	if e.File != file {
		e.File = ""
	}
	if e.File == "" || e.Line != line {
		e.Line = 0
	}
}

// RunKeybind executes the command bound to a keybind entry via Hyprland IPC.
func (s *Service) RunKeybind(ctx context.Context, entry KeybindEntry) error {
	cmd := strings.TrimSpace(entry.Command)
	if cmd == "" {
		return fmt.Errorf("%w: keybind %q has no executable command", ErrInvalidEntry, entry.Keys)
	}
	if s.hypr == nil {
		return fmt.Errorf("%w: hyprland ipc not configured", ErrUnavailable)
	}
	if err := s.hypr.Exec(ctx, cmd); err != nil {
		return fmt.Errorf("exec keybind %q: %w", entry.Keys, err)
	}
	return nil
}

// RunKeybindsMenu opens an interactive keybind picker and executes the selected command if present.
// Without a live HyprClient the menu acts as a read-only reference and returns the selected entry.
func (s *Service) RunKeybindsMenu(ctx context.Context, category, query string) (KeybindEntry, error) {
	picker, err := s.requirePicker()
	if err != nil {
		return KeybindEntry{}, err
	}
	entries, err := s.Keybinds(ctx, category, query)
	if err != nil {
		return KeybindEntry{}, err
	}
	picked, err := picker.Pick(ctx, "Keybinds", buildKeybindPickItems(entries))
	if err != nil {
		return KeybindEntry{}, err
	}
	chosen, err := selectKeybindByID(entries, picked.ID)
	if err != nil {
		return KeybindEntry{}, err
	}
	if strings.TrimSpace(chosen.Command) != "" && s.hypr != nil {
		if err := s.RunKeybind(ctx, chosen); err != nil {
			return chosen, err
		}
	}
	return chosen, nil
}

func buildKeybindPickItems(entries []KeybindEntry) []PickItem {
	items := make([]PickItem, 0, len(entries))
	for idx, entry := range entries {
		items = append(items, PickItem{
			ID:          fmt.Sprintf("bind:%d", idx),
			Label:       fmt.Sprintf("%-18s %s", entry.Keys, entry.Label()),
			Description: entry.Category,
			Category:    entry.Category,
		})
	}
	return items
}

func selectKeybindByID(entries []KeybindEntry, id string) (KeybindEntry, error) {
	rawIdx, ok := strings.CutPrefix(id, "bind:")
	if !ok {
		return KeybindEntry{}, fmt.Errorf("%w: %q", ErrInvalidEntry, id)
	}
	chosenIdx, err := strconv.Atoi(rawIdx)
	if err != nil || chosenIdx < 0 || chosenIdx >= len(entries) {
		return KeybindEntry{}, fmt.Errorf("%w: %q", ErrInvalidEntry, id)
	}
	return entries[chosenIdx], nil
}

func (s *Service) fetchLiveBinds(ctx context.Context) ([]hypripc.Bind, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.hypr == nil {
		return nil, nil
	}
	binds, err := s.hypr.Binds(ctx)
	if err != nil {
		// Outside a live Hyprland session (headless CLI/tests), fall back to the curated catalog.
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, nil
	}
	return binds, nil
}

// assignKeybindIDs builds an id from what the row is, not from its place, so it
// survives a reload of the config. Equal rows are told apart by their order.
func assignKeybindIDs(entries []KeybindEntry) {
	seen := make(map[string]int, len(entries))
	for i, e := range entries {
		id := strings.Join([]string{e.Submap, e.Keys, e.Trigger, e.Group, e.Action}, "|")
		seen[id]++
		if n := seen[id]; n > 1 {
			id += "|" + strconv.Itoa(n)
		}
		entries[i].ID = id
	}
}

func normalizeCategory(category string) (string, error) {
	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		return CategoryAll, nil
	}
	if !slices.Contains(KeybindCategories(), cat) {
		return "", fmt.Errorf("%w: %q", ErrInvalidCategory, category)
	}
	return cat, nil
}

// defaultKeybinds is the catalog as rows of its own, for when there are no live binds.
func defaultKeybinds() []KeybindEntry {
	entries := curatedKeybinds()
	for i, entry := range entries {
		entry = withGroup(entry, bindLabel{})
		for _, key := range strings.Split(entry.Keys, "+") {
			entry.Caps = append(entry.Caps, keyLabel(key))
		}
		entries[i] = entry
	}
	return entries
}

func curatedKeybinds() []KeybindEntry {
	return []KeybindEntry{
		{Keys: "SUPER+RETURN", Action: "Terminal (kitty)", Category: CategoryApps, Command: "kitty", Source: "catalog"},
		{Keys: "SUPER+D", Action: "App launcher (rofi)", Category: CategoryApps, Command: "pkill rofi || rofi -show drun", Source: "catalog"},
		{Keys: "SUPER+E", Action: "File manager (thunar)", Category: CategoryApps, Command: "thunar", Source: "catalog"},
		{Keys: "SUPER+Q", Action: "Close active window", Category: CategoryWindows, Source: "catalog"},
		{Keys: "SUPER+V", Action: "Toggle floating window", Category: CategoryWindows, Source: "catalog"},
		{Keys: "SUPER+SHIFT+T", Action: "Theme switcher", Category: CategoryConfiguration, Command: "kaiki ui theme", Source: "catalog"},
		{Keys: "SUPER+SHIFT+W", Action: "Settings", Category: CategoryConfiguration, Command: "kaiki ui settings", Source: "catalog"},
		{Keys: "SUPER+SHIFT+C", Action: "Calendar & Pomodoro", Category: CategoryConfiguration, Command: "kaiki ui calendar", Source: "catalog"},
	}
}
