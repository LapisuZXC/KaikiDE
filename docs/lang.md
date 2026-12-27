# Input language menu (`internal/lang`)

Waybar's language button shows the current input language and opens a dropdown of all of them on click.

- **The button** (`custom/lang`) shows a short label: `EN`, `RU`, `JP`. Scroll switches to the next or previous language.
- **The key** `SHIFT + ALT`, in either order, switches to the next language (`kaiki lang next`), through the same list as the button. It also works on the lock screen, where a password may need the other layout, and apps still see `Alt + Shift` shortcuts. It is the only one: the Japanese pack turns fcitx5's own `Ctrl + Space` off, and `kb_options` should not have an xkb switch such as `grp:alt_shift_toggle` next to it, or one press switches twice.
- **The dropdown** (`shell/LangMenu.qml`) opens under the cursor, just below the bar. It is keyboard-navigable: `↑`/`↓` (or `k`/`j`, `Tab`) move, `Enter` or `Space` picks, `1`–`9` pick a row directly, `Esc` or a click outside closes it.

```text
kaiki lang [--json]                       # list: * marks the active entry
kaiki lang [--json] current
kaiki lang [--json] set [--dry-run] <id>  # ids from the list: xkb:ru, im:mozc
kaiki lang [--json] next|prev [--dry-run]
kaiki lang [--json] order                 # shows the order; 'order reset' removes it
kaiki lang order [--dry-run] <id>...      # sets it, e.g. xkb:ru xkb:us im:mozc
kaiki waybar lang                         # the streaming button
kaiki ui lang                             # the dropdown; what the click runs
```

## Two sources, one list

fcitx5 is optional. KaikiDE does not depend on it; a Japanese input pack adds it. The list merges what is there:

- **xkb layouts** come from Hyprland (`j/devices`, the `main` keyboard) and switch with `switchxkblayout all <index>`. They are always listed when Hyprland answers. Names come from xkeyboard-config's `evdev.lst`.
- **fcitx5 input methods** come from the current group of the fcitx5 controller (`org.fcitx.Fcitx5`, `/controller`, `org.fcitx.Fcitx.Controller1`: `CurrentInputMethodGroup`, `FullInputMethodGroupInfo`, `CurrentInputMethod`, `SetCurrentIM`). Engines such as `mozc` get their own rows. A keyboard method (`keyboard-ru`) whose layout xkb already has is not listed twice; one for a layout xkb lacks gets a row.

Why both: on Hyprland, fcitx5's keyboard methods do not change the compositor's layout, so a setup with `kb_layout = "us,ru"` and an fcitx5 group of `keyboard-us` + `mozc` types Russian through xkb and Japanese through fcitx5. Listing only one source would lose one of them.

Picking a row switches what it needs, method first:

- **An engine row** (`im:mozc`) activates the method, then the xkb layout the method expects (its own, or the group's default), because mozc reads keys through the current layout.
- **An xkb row** (`xkb:ru`) leaves an engine for a keyboard method (the matching one, or the group's first), then switches the layout.

The active row is the fcitx5 method when it is an engine row; otherwise it is the active xkb layout.

**The order** is Hyprland's layouts as `kb_layout` names them, then the engines. `kaiki lang order` sets another one, in `~/.config/kaiki/lang.json` (`{"order": ["xkb:ru", "xkb:us", "im:mozc"]}`), for the key, the button and the dropdown alike. A language the file does not name goes after the named ones, and one that is not there now is skipped. A broken file means the usual order, and `kaiki lang` says so. Reordering `kb_layout` would do too, but its first layout is also the one every session starts with.

## How it works

- **Never starting fcitx5.** fcitx5 ships a D-Bus activation file, so a direct call would launch it. `platform/dbus` first asks the bus `NameHasOwner("org.fcitx.Fcitx5")` and treats a stopped fcitx5 as absent.
- **The button waits for events.** `kaiki waybar lang` re-reads both sources when Hyprland's event socket reports `activelayout` or `configreloaded`, or when the fcitx5 tray icon changes (`NewIcon`; its controller has no signal for a switch). It reads them once more `300ms` after an event, which can come before the new state can be read. Every `10s` it reads them anyway, for what no event covers, such as fcitx5 starting. While a source cannot announce anything (no event socket, or fcitx5 without a tray to show its icon in) it reads every `400ms` instead. It prints a line only on change and does not need `kaikid`.
- **The dropdown** talks to `kaikid` like the other panels: `v1/lang.list` returns `{source, entries: [{id, label, name, active}]}`, and `v1/lang.set {"id"}` switches and returns the new list. A missing source is `-32003` (unavailable), an unknown id `-32001` (not found).
- **Where it opens.** `kaiki ui lang` reads the cursor (`j/cursorpos`) and calls the shell's `lang toggleAt <x> <y>`. Without a cursor it calls `toggle` and the dropdown opens at the top right. Without Quickshell, or with `--mode=fast`, the click switches to the next language instead.
- **The switch waits for focus.** fcitx5 can keep a method per window. The dropdown takes keyboard focus while open, so it closes first and sends `v1/lang.set` `150ms` later, once focus is back on the window the user types in.
