# KaikiDE architecture

KaikiDE consists of **two CGO-free Go binaries** (`kaiki`, `kaikid`) plus a thin **Quickshell Qt6 QML shell** (`shell/`, `pretty` mode) separated by the main external seam, the local Unix socket `$XDG_RUNTIME_DIR/kaiki.sock`. What it values and promises is set by [ADR-0008](adr/0008-de-inspired-by-hyde.md); the UI and packaging decisions behind this layout are in [ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md) and [ADR-0007](adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md).

```mermaid
flowchart TD
    subgraph Core["CGO-free · pure Go"]
        App["internal/app (wiring)"]
        Domains["Domain modules\ntheme · assets · calendar · overlay\nanim · diag · deploy · menu · power · osd · desktop · apps · sound · plugin · receipt · feature"]
        Platform["internal/platform\nhypripc · kittyipc · dirlock · imgmeta · imgscale · jsonkeep · xcursor\ndbus · uevent · ipc · config · logging"]
        Proto["internal/protocol\nNDJSON JSON-RPC 2.0 + events"]
    end

    CLI["kaiki (CGO-free)\nCLI · ui dispatcher · TUI (fast mode)"]
    Daemon["kaikid (CGO-free, resident)\nPomodoro · notifications D-Bus · fsnotify\noverlay state & theme engine"]
    UI["Quickshell QML shell/ (pretty mode)\npanels · desktop-clock · OSD"]
    Waybar["Waybar (stream, no fork/exec)"]
    Hypr["Hyprland 0.57 (Lua) + hyprimate"]

    CLI --> App
    Daemon --> App
    UI --> Proto
    App --> Domains
    Domains --> Platform
    Domains --> Proto
    CLI <-->|"kaiki.sock"| Daemon
    UI <-->|"kaiki.sock"| Daemon
    Daemon -->|"NDJSON stream"| Waybar
    Daemon -->|"Unix socket"| Hypr
    CLI -->|"Unix socket"| Hypr
```

## UI modes

Interactive surfaces come in two modes. `kaiki ui [--mode=auto|pretty|fast] <panel>` picks one per call; `auto` is the default, and there is no config setting for it, but for the launcher, where `auto` opens the one of the theme, or the one chosen for it in `ui.json` ([ADR-0004](adr/0004-rice-first-priorities.md), [ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md)):

- **`pretty`** — Quickshell Qt6 QML panels triggered by the shell's `kaiki toggle <panel>`, through `kaikid` ([`v1/shell.call`](protocol.md#shell-calls)) or else `qs ipc call`;
- **`fast`** — the keyboard TUI (`kaiki tui`) in a terminal.

Hotkeys call `kaiki ui <panel>`, which uses Quickshell in `auto`/`pretty` mode and falls back to `kaiki tui` when Quickshell is unavailable. The settings hub (`kaiki ui settings [section]`) has no TUI: there the fallback names the commands that change the same settings ([`settings-hub.md`](settings-hub.md)). Both frontends sit on the same domain logic behind `kaiki.sock`.

kaikid is the notification daemon ([ADR-0010](adr/0010-kaikid-notification-daemon.md)): it owns `org.freedesktop.Notifications` through `internal/platform/dbus`, keeps the state in `internal/notify`, and pushes it to the shell over `kaiki.sock`; the shell only draws it. `internal/syshealth` finds failed systemd units and `.pacnew` files for the hub's System tab. See [`notifications.md`](notifications.md).

`internal/launcher` reads the desktop entries for the eye launcher, orders them, gives each a mark and starts one by its id through Hyprland; the shell only draws them. See [`launcher.md`](launcher.md).

`internal/apps` lists the open windows by workspace for the apps hub and focuses or closes only windows it lists; the hub reads the tray itself through Quickshell. See [`apps.md`](apps.md).

`internal/sound` decides which desktop events make a sound and finds the file in the freedesktop sound theme; kaikid plays it for notifications, the volume keys, a theme switch, the pomodoro and `kaiki sound play`, and for hardware it watches itself: USB devices through the kernel's uevent socket (`internal/platform/uevent`), the charger and the battery through UPower on the system bus (`internal/platform/dbus`). The bundled theme is rendered offline by `tools/soundgen`. See [`sound.md`](sound.md).

`internal/feature` is the registry of the built-in parts, those that can be switched off and those that cannot: the slots each one fills (commands, panels, tabs, settings sections, bar cells, RPC methods) and the choices in `~/.config/kaiki/features.json`. The gates in `internal/app` ask the registry, not a list of their own, and `daemon_features.go` starts and stops the loops of a part. `tools/shellparts` writes the shell's copy, `shell/PartsCatalog.qml` (`make shell-parts`).

`internal/plugin` reads the plugins a config pack installed (`~/.config/kaiki/plugins/<name>/plugin.json`): it validates the manifest, keeps the disabled set and the values of their settings, checks what a live cell prints and writes the Waybar file of their cells. `internal/app/plugin_stream.go` runs the program of a live cell, one process per cell, under the bar and not under kaikid. `internal/app/plugin_panel.go` keeps the window of a plugin: Quickshell with `shell/PluginHost.qml`, apart from the shell's process. `internal/app/plugin_service.go` keeps the background programs of plugins as units of the user's systemd, which supervises them; kaikid only decides which there should be. `internal/deploy` uses the same validator for the plan of `kaiki pack apply`, so the commands the user agrees to are the ones a click runs. See [`plugins.md`](plugins.md).

`internal/receipt` keeps the record of what each config pack installed, one JSON file per pack with the files it owns, their hashes and copies of what they replaced. It only reads and writes records; `internal/deploy` decides who owns what, and `internal/app` reloads Hyprland after a pack or a rollback changed its config. See [`deploy.md`](deploy.md#installed-packs-and-who-owns-a-file) and [ADR-0013](adr/0013-packs-have-receipts.md).

The volume and brightness keys call `kaiki osd`, which applies the change and hands the new level to the shell's OSD the same way (`osd level`); see [`overlay.md`](overlay.md#volume-and-brightness-osd).

## Principles (`codebase-design` vocabulary)

- **Deep modules:** most of the complexity hides behind a small interface. Domain modules in `internal/<module>/` do not know `app`, and know each other only along the few edges `.go-arch-lint.yml` lists and enforces.
- **Real seams:** a port is introduced only where at least two adapters exist (several real targets, or production plus a test fake for external I/O). Examples:
  - `theme.Target` — many apps (`Available()` skips those not installed on a clean Arch; the rest apply in parallel);
  - `calendar.Notifier` — `org.freedesktop.Notifications` over D-Bus in production (the shell's hub since 0.3), a fake in tests;
  - `menu.Picker` — `dmenu`-style launchers, the TUI, and graphical frontends;
  - `kaiki.sock` (`internal/protocol`) — the boundary between `kaikid`, `kaiki`, Waybar, and the Quickshell `shell/` UI (which can be replaced without touching the core).
- **Prior art first:** existing tools and libraries are preferred over custom code; see `CONTRIBUTING.md`.

## Configuration and data layers

1. **Built-in OSS defaults (`configs/`, `embed`):** complete runnable desktop defaults, the theme `kage` (`yomi` and `shiro` come from `kaiki-theme-base`), config templates, and bundled wallpapers and logos with a source manifest, and the generated `kaiki-shrine` sound theme (`configs/sounds/`).
2. **Settings (`~/.config/kaiki/`, `$XDG_CONFIG_HOME`):** what a user edits, one JSON file per feature: `theme.json` (`default_theme`), `anim.json`, `calendar.json`, `fonts.json`, `overlay.json`, `ui.json`, `desktop.json`, `notifications.json`, `sounds.json`, `targets.json`, `plugins.json` (the disabled plugins), `plugins/<name>/plugin.json`, `plugin-settings/<name>.json`, `templates/*.tmpl`, `themes/*.json`, `pkg_user.lst`, plus `hypr/user.lua`, `waybar/config.jsonc` and `hypridle.conf` in their apps' directories. `kaiki pack` exports and applies exactly these files (replace/override for single files, additive for themes, wallpapers, emblems, logos and the package list). A version 2 pack can also bring a Hyprland file of its own (`hypr/user.d/<name>.lua`) whole app config directories (`~/.config/<dir>/`, never where the user already has files) and plugins; see [`deploy.md`](deploy.md), "Pack format".
3. **State (`~/.local/state/kaiki/`, `$XDG_STATE_HOME`):** what the desktop remembers between runs and a user does not edit: `state.json` (the active theme and the wallpaper chosen per theme), `pomodoro.json`, `calendar.json` (the name of the vault picked last; whether Obsidian is used at all is the setting `~/.config/kaiki/calendar.json`), `notifications.json` (the notification history), `dnd.json` (Do Not Disturb), and `written.json` (the theme write guard's ledger), and `packs/` (the receipts of installed config packs). The active theme is state, not a setting: a theme switch never rewrites a settings file, and on a new machine `default_theme` picks the first theme. Packs never carry state.
4. **User data (`~/.local/share/kaiki/`):** the personal wallpaper collection (`wallpapers/<theme>/`, including files added by drag-and-drop), emblems and logos, theme asset manifests, deploy snapshots (`deploy/backups/`), the locally built `hyprimate.so` and its `abi.json`, and the installed `gaze` window effects (`effects/gaze/`).
5. **Cache (`~/.cache/kaiki/`, `$XDG_CACHE_HOME`) and runtime (`$XDG_RUNTIME_DIR/kaiki.sock`):** only what KaikiDE rebuilds on demand: generated `animations.lua`, the PNG thumbnail cache (PNG rather than JPEG to avoid a `glycin` bug), and the Chromium and Telegram theme files. Deleting the cache loses nothing.
6. **Reserved machine-local file (`~/.config/kaiki/local.json`):** packs never export or overwrite it, so it is safe for settings that belong to one machine. KaikiDE reads one thing from it, a personal sound file per event (`sounds.events.<id>.file`, see [`sound.md`](sound.md)), and keeps every other key when it writes there; monitors and other machine-specific Hyprland settings go in `hypr/user.lua`.

A settings file is written whole, so `kaikid` and every command that changes one hold the lock of `platform/dirlock` from the read to the write; two changes at once are both kept. A hand edit in an editor does not take it.

Every key of these files is listed in [`config.md`](config.md). A value in force can come from several of the layers above (a built-in default, the theme, a settings file, `local.json`); each status RPC says which one in `sources`, in the vocabulary of `internal/origin`, and `kaiki config explain` prints it.

`internal/layout` resolves these directories from the XDG variables and, on the first `kaiki` or `kaikid` start after an upgrade from 0.1, copies files from the old places (state and `overlay.json` in the cache, the ledger in the data dir, `targets.yaml` and `local.yaml` converted to JSON). It copies only where the new file is missing and never overwrites; once the new file is in place it removes the old copy from the cache or data dir (since 0.3, so the copies 0.2 kept go too), while `targets.yaml` and `local.yaml` stay where the user wrote them. A `--dry-run` command skips all of it. See [ADR-0009](adr/0009-xdg-config-state-cache.md).
