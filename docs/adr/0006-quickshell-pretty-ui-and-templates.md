# ADR-0006: Quickshell Pretty UI & Overridable Theme Templates

- **Status:** Accepted
- **Date:** 2026-12-16
- **Related:** [ADR-0002](0002-ipc-ndjson-jsonrpc.md), [ADR-0004](0004-rice-first-priorities.md), [ADR-0005](0005-config-ownership-generated.md)

## Context

After the Go core replaced the earlier Python prototype's scripts, four graphical surfaces still ran on that prototype's Python/GTK3 code: the calendar, wallpaper and theme pickers, and the shortcut reference. ADR-0004 required a live prior-art evaluation before resuming GUI work or changing theme target writers.

Checking the host Arch Linux environment and ecosystem tradeoffs:
1. **`gotk4`:** CGO GTK4 bindings compile slowly, duplicate toolkit layout code in Go, and offer weaker shader/glow expressiveness for the paranormal (`怪奇`) look.
2. **AGS / Astal:** fragmented across AUR packages (`gjs` + TypeScript + Vala `libastal-4`).
3. **Quickshell (Qt6 QML):** available in the official Arch repository (`pacman -S quickshell`), reuses Qt6 libraries already installed on the system, supports instant hot-reload (`qs`), native `wlr-layer-shell`, system fonts, shaders/glow, and `IpcHandler` (`qs ipc call`), and keeps zero business logic in QML by talking to `kaikid` over `$XDG_RUNTIME_DIR/kaiki.sock`.
4. **Theme generators (`matugen`, `wallust`) vs Go targets:** `internal/theme` already ran 16 targets (18 today) in parallel (~230 ms) with WCAG 2.1 checks, live Kitty/Hyprland IPC, Telegram `.tdesktop-theme` ZIP packaging, and non-destructive Qt/Obsidian merging ([ADR-0005](0005-config-ownership-generated.md)). Replacing it with `matugen` would sacrifice hand-tuned palettes and non-destructive INI/JSON merging.

## Decision

1. **`pretty` GUI = Quickshell (Qt6 QML):**
   Graphical surfaces live under `shell/` as thin QML components connected to `kaikid` over `$XDG_RUNTIME_DIR/kaiki.sock`. `kaiki ui <panel>` runs `qs ipc call kaiki toggle <panel>` in `pretty`/`auto` mode and falls back automatically to `kaiki tui <panel>` (`fast` mode) if Quickshell is unavailable.
2. **Retire `cmd/kaiki-ui` and `gotk4`:**
   Port the pure-Go UI RPC methods (`v1/anim.set`, `v1/assets.list`, `v1/assets.import`, `v1/clip.*`, plus `v1/theme.wallpaper`, `v1/theme.set_wallpaper`, `v1/keybinds.list`) into `kaikid`, then remove `cmd/kaiki-ui` and `make build-ui`. The repository builds strictly two CGO-free Go binaries (`kaiki`, `kaikid`) alongside QML `shell/`.
3. **User-overridable Go `text/template` theme writers:**
   Keep the parallel Go theme engine (`internal/theme`) and externalize plain-text target outputs into embedded `configs/templates/*` with user overrides in `~/.config/kaiki/templates/*` so colors/styles can be customized without recompiling Go.

The delivery steps (M5.1–M5.4) are recorded in `CHANGELOG.md`.

## Consequences

- Zero CGO dependencies in the entire Go codebase (`kaiki` and `kaikid` stay `CGO_ENABLED=0`).
- Fast visual iteration in QML with hot reload and Qt6 shader effects, while keeping all domain logic and state in Go.
- Customizing per-app theme formatting becomes a template edit without touching Go source.
