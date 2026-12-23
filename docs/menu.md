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

- **`rofi`** is the default: a required dependency, bound to the app launcher key, and themed by `internal/theme`. `rofi` 2.0 in Arch `extra` runs natively on Wayland.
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
- **Curated catalog + cleaned live bindings:** KaikiDE's base hotkeys are kept in a readable bilingual catalog across `configuration`, `windows`, and `apps`. When a live `HyprClient` is available, `j/binds` entries are merged by canonical combination (`64=SUPER, 8=ALT, 4=CTRL, 1=SHIFT`): binds on `XF86*` hardware keys are left out, incompatible live bindings replace stale catalog labels instead of keeping outdated descriptions, catalog combinations that Hyprland does not bind are hidden, rows follow Hyprland's registration order (the order of `hl.bind` lines in the config, so reordering the config reorders the reference), numbered workspace bindings (`1`–`0`) collapse into compact range rows, and executable path prefixes such as `~/.local/bin/` are stripped from display labels. Outside a live Hyprland session, search degrades to the catalog without an error.
- **Lua config binds are opaque:** Hyprland's Lua config reports every bind as `HL.Dispatcher(<name>)` with a Lua reference id as the arg, so the command cannot be read over IPC. Such binds are mapped onto the hyprlang dispatcher names (workspace numbers, focus directions, and wheel direction are inferred from the key), an exec bind with a hidden command keeps the catalog entry for its combination, and otherwise reads as "Run command". The bind's `description` option (`hl.bind(keys, dsp, { description = "…" })`) is the reliable label: it wins over the catalog and generated labels and feeds category matching, which is why the shipped keybind modules describe every bind.
- **Groups:** a `[Group|Subgroup] text` description prefix (the HyDE convention) sets the row's `group`/`subgroup` and is stripped from the label; without a prefix the group is the category's title (`Apps`, `Windows`, `Configuration`). `[Hidden]` hides a bind; besides the `XF86*` keys nothing else does, so what a description or a command says never drops a row. Groups keep config order, so one module per group makes the module list the reference's group order. `category` keeps its four values for the CLI/TUI; the Quickshell panel builds its filter pills and section headers from groups.
- **Multilingual search:** substring filtering works on lowercase UTF-8 (EN, RU, JP, keys, category, command).

### Clipboard (`clip`)
- **Graceful skip:** a missing `cliphist` or `wl-copy` returns `ErrUnavailable` instead of panicking or breaking the other menus.
- **Binary pipeline:** image previews of the form `[[ binary data <size> <fmt> <WxH> ]]` are recognized without compiling a regex per line, and restoring to the clipboard passes raw bytes from `cliphist decode` directly to `wl-copy`'s `stdin`, without attaching Go pipes to `stdout`/`stderr` (so `wl-copy`'s background fork does not block the command from exiting).

## CLI

```bash
kaiki menu [--json] power [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui] [--action=<id>] [--yes]
kaiki menu [--json] wifi [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui]
kaiki menu [--json] keybinds [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui] [--category=all|configuration|windows|apps] [--query=<text>]
kaiki menu [--json] clip [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui]
```

Canceling a selection (`Esc` or the `Cancel` entry) exits the CLI with code `0` and no noise on `stderr`.
