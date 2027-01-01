# KaikiDE documentation map

The docs explain **how** the system works and **why** key decisions were made. Exact import edges live in [`.go-arch-lint.yml`](../.go-arch-lint.yml), build targets in the [`Makefile`](../Makefile), development rules in [`CONTRIBUTING.md`](../CONTRIBUTING.md).

## General

| Document | About |
|---|---|
| [`architecture.md`](architecture.md) | Two CGO-free binaries, Quickshell UI, deep modules, and seams |
| [`config.md`](config.md) | Every settings file and key, the layers a value comes from, and `kaiki config explain` |

## Decisions (ADR)

| ADR | Decision |
|---|---|
| [`adr/0001-ui-strategy-g3.md`](adr/0001-ui-strategy-g3.md) | Hybrid UI strategy G3 *(superseded by ADR-0006 and ADR-0007; the two-binary split still holds)* |
| [`adr/0002-ipc-ndjson-jsonrpc.md`](adr/0002-ipc-ndjson-jsonrpc.md) | Main seam `$XDG_RUNTIME_DIR/kaiki.sock`: versioned NDJSON (JSON-RPC 2.0 + subscriptions) |
| [`adr/0003-hyprimate-abi-fallback.md`](adr/0003-hyprimate-abi-fallback.md) | `hyprimate` as a first-class engine in `base` with auto-build and ABI fallback |
| [`adr/0004-rice-first-priorities.md`](adr/0004-rice-first-priorities.md) | Priorities, `pretty`/`fast` UI modes, prior art first *(superseded by ADR-0008; UI modes and resource ceilings still hold)* |
| [`adr/0005-config-ownership-generated.md`](adr/0005-config-ownership-generated.md) | Config ownership (`~/.config/kaiki/generated/*`), non-destructive INI/JSON merges, core `base`/`extras` boundary |
| [`adr/0006-quickshell-pretty-ui-and-templates.md`](adr/0006-quickshell-pretty-ui-and-templates.md) | Quickshell QML for `pretty` UI, retire `cmd/kaiki-ui` (`gotk4`), user-overridable Go theme templates |
| [`adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md`](adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md) | Paranormal OSS theme line, HyDE-style default deploy + idempotent config packs, UWSM + `hyprlock`, Quickshell overlays |
| [`adr/0008-de-inspired-by-hyde.md`](adr/0008-de-inspired-by-hyde.md) | Identity: a DE inspired by HyDE; `hyprimate` out of the box and safe install as differentiators; values with acceptance requirements |
| [`adr/0009-xdg-config-state-cache.md`](adr/0009-xdg-config-state-cache.md) | Settings in `~/.config/kaiki` (JSON only), state in `~/.local/state/kaiki`, rebuildable files in `~/.cache/kaiki`; copy-only migration from 0.1 (`internal/layout`) |
| [`adr/0010-kaikid-notification-daemon.md`](adr/0010-kaikid-notification-daemon.md) | kaikid owns `org.freedesktop.Notifications`; `internal/notify` holds the state, the shell only draws it (delivered in three steps) |
| [`adr/0011-neovim-is-the-editor.md`](adr/0011-neovim-is-the-editor.md) | Neovim is a base dependency and the default `EDITOR`/`VISUAL`; a value the user sets wins |
| [`adr/0012-monitoring-is-a-development-tool.md`](adr/0012-monitoring-is-a-development-tool.md) | Metrics, traces and Grafana are for development, behind the build tag `monitor` and one command |
| [`adr/0013-packs-have-receipts.md`](adr/0013-packs-have-receipts.md) | Every config pack leaves a receipt; a file has one owner; rollback keeps edits (amends 0007) |
| [`adr/0014-base-themes-live-in-their-own-repository.md`](adr/0014-base-themes-live-in-their-own-repository.md) | The core has Kage alone; Yomi and Shiro come from `kaiki-theme-base`, and one in use survives the upgrade |
| [`adr/0015-wine-by-default.md`](adr/0015-wine-by-default.md) | Wine is installed by default, can be declined, and is not a dependency of the package |
| [`adr/0016-eye-launcher-beside-rofi.md`](adr/0016-eye-launcher-beside-rofi.md) | A first-party launcher is an option beside rofi |

## Modules

- [`diag.md`](diag.md) — native diagnostics `kaiki diag` and the `platform/hypripc` transport
- [`assets.md`](assets.md) — local wallpaper catalog and `import` command (`platform/imgmeta`, `renameio`)
- [`theme.md`](theme.md) — theme engine, WCAG (`platform/wcag`), cursor previews (`platform/xcursor`), and parallel app targets
- [`anim.md`](anim.md) — `hyprimate` animation engine, ABI stamp/fallback, and reproducible user-space build
- [`protocol.md`](protocol.md) — the `kaiki.sock` contract (`internal/protocol`) and Unix socket transport (`platform/ipc`)
- [`calendar.md`](calendar.md) — daily notes (local, or an Obsidian vault by choice), time blocks, Pomodoro, `platform/dbus`, and `platform/watch`
- [`daemon.md`](daemon.md) — the `kaikid` daemon, adaptive scheduler, and streaming `kaiki waybar`
- [`monitoring.md`](monitoring.md) — measuring `kaikid` while developing it: `make measure`, charts and traces in Grafana
- [`power.md`](power.md) — the Waybar battery cup and caffeine mode (`kaiki caffeine`)
- [`launcher.md`](launcher.md) — the eye launcher beside rofi: choosing it, its keys, and how it reads and starts applications (`kaiki ui launcher`)
- [`apps.md`](apps.md) — the apps hub in place of the tray: background apps with their menus and open windows by workspace (`kaiki ui apps`)
- [`lang.md`](lang.md) — the Waybar language button and dropdown: xkb layouts merged with fcitx5 input methods (`kaiki lang`)
- [`notifications.md`](notifications.md) — kaikid as the notification daemon and the shell that draws it: talisman popups, the hub, Do Not Disturb, `kaiki notify` and the Waybar bell
- [`sound.md`](sound.md) — sound feedback: the events and their switches, USB and battery events (`platform/uevent`, UPower over `platform/dbus`), the freedesktop sound theme lookup, `kaiki sound`, and the bundled Shrine theme rendered by `tools/soundgen`
- [`panels.md`](panels.md) — the shell's panels outside the settings hub: the parts they are built from and their keys
- [`settings-hub.md`](settings-hub.md) — the settings hub (`SUPER + SHIFT + W`, `kaiki ui settings [section]`): its sections, the shared `Setting*` components and the keyboard map
- [`desktop.md`](desktop.md) — desktop settings that belong to no theme (`desktop.json`): idle lock, screen-off and suspend times rendered into `hypridle.conf`, volume and brightness key steps, `kaiki desktop`
- [`overlay.md`](overlay.md) — Quickshell click-through overlays (`desktop-clock`, the volume and brightness OSD), `internal/overlay` config/RPC and `kaiki osd`
- [`menu.md`](menu.md) — system menus domain (`power`, `wifi`, `keybinds`, `clip`) and the `dmenu` adapter (`fuzzel`/`rofi`/`wofi`)
- [`tui.md`](tui.md) — keyboard TUI (`fast` mode) over `kaiki.sock` and the `--picker=tui` picker
- [`login.md`](login.md) — the graphical login screen (SDDM): what `kaiki login` changes and how it follows the theme
- [`wine.md`](wine.md) — Windows programs through Wine: what `kaiki wine` sets up, whose `~/.wine` it touches, and why Wayland comes first
- [`repositories.md`](repositories.md) — the theme and pack repositories around the core, and what depends on what
- [`deploy.md`](deploy.md) — declarative install on a clean Arch, profiles, `PKGBUILD`, rollback, and config packs (including add-on packs from git, `platform/gitrepo`)
- [`plugins.md`](plugins.md) — pack plugins: the `plugin.json` manifest, bar buttons, panels, background services, what a pack's plan shows, `kaiki plugin`, and what is and is not protected
- [`release.md`](release.md) — source tarball and the release workflow
