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
	Keys       string `json:"keys"`
	Action     string `json:"action"`
	Category   string `json:"category"`
	Command    string `json:"command,omitempty"`
	Dispatcher string `json:"dispatcher,omitempty"`
	Source     string `json:"source"`
	// Group and Subgroup come from a `[Group|Subgroup]` description prefix, or
	// default to the category's title; UIs group and filter rows by them.
	Group    string `json:"group,omitempty"`
	Subgroup string `json:"subgroup,omitempty"`
}

// KeybindCategories returns the list of supported keybind filter categories.
func KeybindCategories() []string {
	return []string{CategoryAll, CategoryConfiguration, CategoryWindows, CategoryApps}
}

// FormatModmask decodes a Hyprland modifier bitmask (64=SUPER, 8=ALT, 4=CTRL, 1=SHIFT).
func FormatModmask(modmask int) string {
	var mods []string
	if modmask&64 != 0 {
		mods = append(mods, "SUPER")
	}
	if modmask&8 != 0 {
		mods = append(mods, "ALT")
	}
	if modmask&4 != 0 {
		mods = append(mods, "CTRL")
	}
	if modmask&1 != 0 {
		mods = append(mods, "SHIFT")
	}
	return strings.Join(mods, "+")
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
// filtering by category and UTF-8 substring (RU/EN/JP/keys).
func (s *Service) Keybinds(ctx context.Context, category, query string) ([]KeybindEntry, error) {
	cat, err := normalizeCategory(category)
	if err != nil {
		return nil, err
	}

	entries := curatedKeybinds()
	liveBinds, err := s.fetchLiveBinds(ctx)
	if err != nil {
		return nil, err
	}
	if len(liveBinds) > 0 {
		entries = mergeKeybinds(entries, liveBinds)
	} else {
		for i := range entries {
			entries[i] = withGroup(entries[i], bindLabel{})
		}
	}

	needle := strings.ToLower(strings.TrimSpace(query))
	out := make([]KeybindEntry, 0, len(entries))
	for _, entry := range entries {
		if cat != CategoryAll && entry.Category != cat {
			continue
		}
		if needle != "" && !matchesKeybindQuery(entry, needle) {
			continue
		}
		out = append(out, entry)
	}
	return out, nil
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
			Label:       fmt.Sprintf("%-18s %s", entry.Keys, entry.Action),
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

func matchesKeybindQuery(entry KeybindEntry, needle string) bool {
	return strings.Contains(strings.ToLower(entry.Keys), needle) ||
		strings.Contains(strings.ToLower(entry.Action), needle) ||
		strings.Contains(strings.ToLower(entry.Category), needle) ||
		strings.Contains(strings.ToLower(entry.Command), needle) ||
		strings.Contains(strings.ToLower(entry.Dispatcher), needle) ||
		strings.Contains(strings.ToLower(entry.Group), needle) ||
		strings.Contains(strings.ToLower(entry.Subgroup), needle)
}

func curatedKeybinds() []KeybindEntry {
	return []KeybindEntry{
		{Keys: "SUPER+RETURN", Action: "Terminal (kitty)", Category: CategoryApps, Command: "kitty", Source: "catalog"},
		{Keys: "SUPER+D", Action: "App launcher (rofi)", Category: CategoryApps, Command: "pkill rofi || rofi -show drun", Source: "catalog"},
		{Keys: "SUPER+E", Action: "File manager (thunar)", Category: CategoryApps, Command: "thunar", Source: "catalog"},
		{Keys: "SUPER+Q", Action: "Close active window", Category: CategoryWindows, Source: "catalog"},
		{Keys: "SUPER+V", Action: "Toggle floating window", Category: CategoryWindows, Source: "catalog"},
		{Keys: "SUPER+SHIFT+T", Action: "Theme switcher", Category: CategoryConfiguration, Command: "kaiki ui theme", Source: "catalog"},
		{Keys: "SUPER+SHIFT+W", Action: "Wallpaper & configuration hub", Category: CategoryConfiguration, Command: "kaiki ui wallpaper", Source: "catalog"},
		{Keys: "SUPER+SHIFT+C", Action: "Calendar & Pomodoro", Category: CategoryConfiguration, Command: "kaiki calendar open", Source: "catalog"},
	}
}
