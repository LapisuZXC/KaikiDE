# System menus domain (`internal/menu`) and launcher strategy

`internal/menu` implements the logic of four everyday KaikiDE menus — **Power**, **Wi-Fi**, **Keybinds**, and **Clipboard** — with no tie to a particular UI frontend and no CGO.

## Architecture and seams

```mermaid
flowchart LR
    CLI["kaiki menu"] --> SVC["menu.Service"]
    TUI["kaiki tui"] --> SVC
    SVC -->|Picker| DMENU["DMenuPicker (fuzzel / rofi / wofi) / tui.Picker"]
    SVC -->|HyprClient| HYPR["platform/hypripc (.socket.sock)"]
    SVC -->|CommandRunner| SYS["nmcli / cliphist / wl-copy / systemctl"]
```

The module relies on three narrow consumer ports:

- **`CommandRunner`** — runs external system tools with raw `[]byte` stdin/stdout and `LookPath` (needed to pass binary PNG/JPEG from `cliphist decode` to `wl-copy` without corrupting it).
- **`HyprClient`** — reads live bindings (`j/binds`), executes commands (`hl.dsp.exec_cmd`), and exits the session (`hl.dsp.exit()`).
- **`Picker`** — interactive selection (`Pick`), confirmation of dangerous actions (`Confirm`), and password input (`PromptSecret`).

Thanks to `Picker`, the same domain logic runs on top of:

1. an external Wayland dmenu-style launcher (`DMenuPicker`: auto-detects `fuzzel` → `rofi` → `wofi`; `rofi` is the one KaikiDE installs);
2. the built-in `bubbletea` TUI (`kaiki tui`, the `fast` UI mode; no external binaries, native `fcitx5-mozc` in `kitty`);
3. a headless `--list` / `--json` mode for scripts and tests.

A graphical frontend for the `pretty` UI mode ([ADR-0004](adr/0004-rice-first-priorities.md)) plugs in behind the same seam; the shortcut reference (`keybinds`) is the first surface to get one.

## Why the launcher is not built into the domain

Based on a comparison of native Wayland launchers:

- **`rofi`** is the default: a required dependency, opened by the launcher key and the bar button (`kaiki ui launcher`) unless the user chose the eye launcher ([`launcher.md`](launcher.md)), and themed by `internal/theme`. `rofi` 2.0 in Arch `extra` runs natively on Wayland.
- **`fuzzel`** is optional and preferred by `DMenuPicker` when installed: packaged in Arch's official `extra` repo, fast start (~30–60 ms), no memory when idle, native `wp_fractional_scale_v1` (crisp at fractional scale), `fcitx5-mozc`, and a `--dmenu --index --password` mode.
- **`wofi`** works through the same `DMenuPicker` too.
- For `fuzzel` and `rofi`, the adapter uses index output (`--index` / `-format i`) to avoid collisions between entries with similar text or special characters.

## Subdomain invariants

### Power (`power`)
- **Mandatory confirmation of destructive actions:** `logout`, `reboot`, and `poweroff` are guarded in the domain (`ErrConfirmationRequired`), not only in the UI. The interactive flow calls `Picker.Confirm`; the direct CLI requires an explicit `--yes`.
- **Logout without `killall`:** `logout` goes through `hypripc` (`/dispatch hl.dsp.exit()`).
- **`lock`:** KaikiDE installs and themes `hyprlock` ([ADR-0007](adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md)); for setups without it, `lock` tries `hyprlock` → `swaylock` → `loginctl lock-session` and returns `ErrUnavailable` if none is installed.

### Wi-Fi (`wifi`)
- **`nmcli -t` escaping and locale:** in terse mode `nmcli` escapes colons inside SSIDs as `\:` and backslashes as `\\`, and localizes words like `enabled`/`yes` under non-English locales. The adapter runs `nmcli` with `LC_ALL=C.UTF-8` and `LANGUAGE=C` (no keyword translation, UTF-8 SSIDs preserved), and `SplitNMCLIEscaped` parses fields character by character.
- **Deduplication and ordering:** multiple BSSIDs with the same SSID collapse into one entry, preferring `Active`, then the strongest `Signal`; the final list is always sorted `Active` → `Signal desc` → `SSID asc`.
- **Passwords only for new secured networks:** saved NetworkManager profiles (`802-11-wireless`) are brought up directly with `nmcli connection up uuid <uuid>`, without prompting. A profile is found by its SSID, not its name, which NetworkManager and the user can change ("Home 1"); of several for one network the active one is used, else the last one used.
- **The password is never an argument.** Every user of the machine can read those (`/proc/<pid>/cmdline`), so a new network is joined with `nmcli --ask device wifi connect <ssid>` and the password is written to its stdin.

### Keybinds (`keybinds`)
- **Live bindings, cleaned:** when a live `HyprClient` is available, the reference lists the `j/binds` entries. Executable path prefixes such as `~/.local/bin/` are stripped from labels. The small curated catalog only names a bind whose readable command or dispatcher confirms the match; catalog combinations that Hyprland does not bind are not listed. Outside a live Hyprland session the catalog is the whole answer, without an error; every entry then has `source: catalog`, and the Quickshell panel says that these are the shipped defaults.
- **Every bind of a key is listed:** Hyprland runs all of them, so only exact repeats are dropped, and the others are marked `also_bound`. A bind inside a submap carries `submap` and sits in its own group ("In resize mode"); a long-press or release bind carries `trigger` (`hold`, `release`). A key bound by number is shown as `code:<n>`.
- **Digit rows collapse:** neighbouring digits (`1`–`0`) become one row when their descriptions differ only by a running number: "Focus monitor 1" to "Focus monitor 3" reads "Focus monitor 1-3". Digits with different texts keep their own rows. Without a description the label is "Switch workspace (1-10)".
- **Arrow rows fold:** four binds on the arrow keys become one row when their descriptions differ only by the direction word that names the key: "Focus left", "Focus right", "Focus up" and "Focus down" read "Focus" on `SUPER+Arrows`, with the four arrows in `final_caps`. A missing arrow, another text, a second bind on one of the keys or a command the picker can run keeps the rows apart.
- **Sides of a modifier fold:** binds on modifiers alone that show the same caps and say the same become one row: `SHIFT + ALT_L`, `ALT + SHIFT_L` and their right-hand twins read `ALT + SHIFT`. Binds without a description stay apart, since nothing says they do the same.
- **Media keys:** a plain `XF86*` key is left out of the full list, because its cap says what it does, but a search finds it and marks it `search_only`. With a modifier it is listed like any other bind.
- **Lua config binds are opaque:** Hyprland's Lua config reports every bind as `HL.Dispatcher(<name>)` with a Lua reference id as the arg, so the command cannot be read over IPC. Such binds are mapped onto the hyprlang dispatcher names (workspace numbers, focus directions, and wheel direction are inferred from the key). An exec bind without a description reads "Runs a command (no description)": the catalog is never used for its label or its command, since the user may have rebound the key. The bind's `description` option (`hl.bind(keys, dsp, { description = "…" })`) is the reliable label, which is why the shipped keybind modules describe every bind.
- **Groups:** a `[Group|Subgroup] text` description prefix (the HyDE convention) sets the row's `group`/`subgroup` and is stripped from the label; without a prefix the group is the category's title (`Apps`, `Windows`, `Configuration`). A group can have a mark, a Japanese word at the end of its heading's line in the Kaiki style (`group_mark`): the groups KaikiDE ships and `Tools` have theirs (`groupMark` in `keybinds_group.go`), and one bind names it for a group of yours or of an add-on pack, or replaces it, after a colon: `[Games:遊戯|Steam] Library`. The first mark named in a group counts. A mark is a Japanese word of one to eight characters: kanji and kana, and after the first also `ー` and `・` (`ゲーム`, `覚え書き`, `木の実`); anything else after a colon (`Layer:1`, a longer word, another alphabet, a symbol) stays part of the name. The board leaves a mark out where the heading has no room for it beside the name. `[Hidden]` hides a bind; what a description or a command says never drops a row. Groups stand in the order they first appear in the config, each once: a later bind joins its group, whatever the case of the name. Rows inside a group keep config order. `category` keeps its four values for the CLI/TUI; the Quickshell board builds its columns from groups.
- **Search:** the query is split on spaces and `+`, and every word must match a key, the action, the group or subgroup, the submap or the trigger. Keys match by the name on the cap (`caps`: "Enter", "Wheel ↓", "LMB"), by Hyprland's name and by common aliases ("win", "scroll"). A single letter matches only a whole key; words match from their start, and anywhere in the text from three letters on. Key matches come first, then the action, then the group. Hidden fields such as the dispatcher are not searched. When nothing matches, the query is tried once more as if typed on the US layout with the Russian one active.
- **Row ids:** `id` is built from what a row is (submap, keys, trigger, group, action), so a search returns a row under the id it has in the full list.
- **Where a bind is written:** `file` is the config file of a bind, by its `v1/config.files` id (`hypr/keybinds/apps.lua`), and `line` its line there. Hyprland does not report either, so kaikid reads the Hyprland files of that list as text (`internal/hyprbinds`) and compares keys and description. It looks for the `hl.bind` call with both; then for a call in a loop whose written part fits both; and last for the full description elsewhere, as in a table, but not in a call that binds another key. A bind found nowhere has no `file`: when one file alone has descriptions that name its group, `group_file` names that one, and the board says "Not found; its group is in …". Two files that fit equally well give no `file`, and a row of several binds has one only when they agree. The files are read for every list, so an edit shows the next time the list is read.
- **The board (`SUPER + /`):** the Quickshell panel (`shell/KeybindsPanel.qml`) shows its groups in config order, in one to three columns: as many as leave most rows on one line in the UI font. Longer actions wrap and are never cut. A search dims what does not match and moves nothing; it selects the best match and scrolls to it. Media keys that only a search lists appear at the end of the shortest column. The arrows move between rows and, while the field is empty, between columns; with a query they stop only at matches. Tabs above the board leave one group on it (`All` shows every group); `Tab` and `Shift+Tab` go through them, and the board opens on the last one used since the shell started. A search always covers every group, and there `Tab` goes to the next group with a match. The line at the bottom shows the selected bind in full, with what else its key runs, and the file it is written in: `Ctrl+E` or a click opens it in your editor, at the bind's line in Neovim, Vim, nano, micro and Kakoune. Binds are not run from the board: Hyprland does not say what a Lua bind does.
- **Multilingual search:** substring filtering works on lowercase UTF-8 (EN, RU, JP, keys, category, command).

### Clipboard (`clip`)
- **Recording:** the starter `hyprland.lua` runs `wl-paste --watch cliphist store` at login, once for text and once for pictures. kaikid has no part in it, so the history is kept without kaikid too.
- **Switching it off:** `kaiki feature off clipboard` ends these programs at once, whether you started them with other flags or not. The panel, its keybind and the TUI tab go, and `kaiki menu clip` exits with 3. The next login skips them as well: `~/.config/kaiki/generated/hypr-kaiki.lua` lets `hl.exec_cmd` pass over them ([how](desktop.md#keybinds-of-a-part-that-is-off)), and kaikid looks again for a minute after the switch and after each of its own starts, for one that a script brings. Later than that a recorder you start yourself is left running. One that a service of your own keeps alive comes back: stop that service.
- **What stays:** the history recorded so far. `cliphist wipe` deletes it.
- **Switching it on** has Hyprland start both programs again, unless one runs already. When that fails, the switch says why, in the terminal and under Parts, and `kaiki feature on clipboard` tries again. kaikid starting with the clipboard on starts none, so a `hyprland.lua` without them stays without.
- **Graceful skip:** a missing `cliphist` or `wl-copy` returns `ErrUnavailable` instead of panicking or breaking the other menus.
- **Binary pipeline:** image previews of the form `[[ binary data <size> <fmt> <WxH> ]]` are recognized without compiling a regex per line, and restoring to the clipboard passes raw bytes from `cliphist decode` directly to `wl-copy`'s `stdin`, without attaching Go pipes to `stdout`/`stderr` (so `wl-copy`'s background fork does not block the command from exiting).
- **A failure is said, not hidden:** the panel closes only when the entry was copied; an error stays on its status line. Its keys are in [`panels.md`](panels.md#keys).
- **Wiping asks first:** the panel's Wipe button wants a second press, by mouse or keyboard, and `Esc` takes the first one back; the TUI opens a dialog. `v1/clip.wipe` itself does not ask.
- **Thumbnails:** `v1/clip.thumb` (`raw_line`) returns a small copy of an image entry as `data_uri`, at most 320x180: JPEG, or PNG when it has transparent parts. PNG, JPEG and GIF are read; another format, or a picture above 34 million pixels, is an error and its row keeps the text. The panel asks only for the rows it draws, on the connection for slow calls. Nothing is written to disk, so a wiped history leaves no pictures behind.

## CLI

```bash
kaiki menu [--json] power [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui] [--action=<id>] [--yes]
kaiki menu [--json] wifi [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui]
kaiki menu [--json] keybinds [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui] [--category=all|configuration|windows|apps] [--query=<text>]
kaiki menu [--json] clip [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui]
```

Canceling a selection (`Esc` or the `Cancel` entry) exits the CLI with code `0` and no noise on `stderr`.
