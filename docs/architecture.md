# KaikiDE architecture

KaikiDE consists of **two CGO-free Go binaries** (`kaiki`, `kaikid`) plus a thin **Quickshell Qt6 QML shell** (`shell/`, `pretty` mode) separated by the main external seam, the local Unix socket `$XDG_RUNTIME_DIR/kaiki.sock`. What it values and promises is set by [ADR-0008](adr/0008-de-inspired-by-hyde.md); the UI and packaging decisions behind this layout are in [ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md) and [ADR-0007](adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md).

```mermaid
flowchart TD
    subgraph Core["CGO-free · pure Go"]
        App["internal/app (wiring)"]
        Domains["Domain modules\ntheme · assets · calendar · overlay\nanim · diag · deploy · menu · power · osd"]
        Platform["internal/platform\nhypripc · kittyipc · imgmeta\ndbus · ipc · config · logging"]
        Proto["internal/protocol\nNDJSON JSON-RPC 2.0 + events"]
    end

    CLI["kaiki (CGO-free)\nCLI · ui dispatcher · TUI (fast mode)"]
    Daemon["kaikid (CGO-free, resident)\nPomodoro · SwayNC D-Bus · fsnotify\noverlay state & theme engine"]
    UI["Quickshell QML shell/ (pretty mode)\npanels · desktop-clock · activate-linux · OSD"]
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

Interactive surfaces come in two modes. `kaiki ui [--mode=auto|pretty|fast] <panel>` picks one per call; `auto` is the default, and there is no config setting for it ([ADR-0004](adr/0004-rice-first-priorities.md), [ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md)):

- **`pretty`** — Quickshell Qt6 QML panels triggered via `qs ipc call kaiki toggle <panel>`;
- **`fast`** — the keyboard TUI (`kaiki tui`) in a terminal.

Hotkeys call `kaiki ui <panel>`, which uses Quickshell in `auto`/`pretty` mode and falls back to `kaiki tui` when Quickshell is unavailable. Both frontends sit on the same domain logic behind `kaiki.sock`.

The volume and brightness keys call `kaiki osd`, which applies the change and hands the new level to the shell's OSD with `qs ipc call osd level`; see [`overlay.md`](overlay.md#volume-and-brightness-osd).

## Principles (`codebase-design` vocabulary)

- **Deep modules:** most of the complexity hides behind a small interface. Domain modules in `internal/<module>/` know neither `app` nor each other; `.go-arch-lint.yml` enforces the boundaries.
- **Real seams:** a port is introduced only where at least two adapters exist (several real targets, or production plus a test fake for external I/O). Examples:
  - `theme.Target` — many apps (`Available()` skips those not installed on a clean Arch; the rest apply in parallel);
  - `calendar.Notifier` — SwayNC over D-Bus in production, a fake in tests;
  - `menu.Picker` — `dmenu`-style launchers, the TUI, and graphical frontends;
  - `kaiki.sock` (`internal/protocol`) — the boundary between `kaikid`, `kaiki`, Waybar, and the Quickshell `shell/` UI (which can be replaced without touching the core).
- **Prior art first:** existing tools and libraries are preferred over custom code; see `CONTRIBUTING.md`.

## Configuration and data layers

1. **Built-in OSS defaults (`configs/`, `embed`):** complete runnable desktop defaults for `base` and `extras`, the paranormal theme line (`kage`, `yomi`, `shiro`), config templates, and bundled wallpapers and logos with a source manifest.
2. **Idempotent user config pack (`~/.config/kaiki/`):** a non-fork personal layer with explicit **replace/override** files (`hypr/user.lua`, `templates/*.tmpl`, `waybar/config.jsonc`, `anim.json`, `overlay.json`, `hypridle.conf`) and **additive/alongside** extensions (`themes/*.json`, `wallpapers/<theme>/`, `emblems/`, `logos/`, `pkg_user.lst`).
3. **User data (`~/.local/share/kaiki/`):** the personal wallpaper collection (`wallpapers/<theme>/`, including files added by drag-and-drop), the locally built `hyprimate.so`, and its `abi.json`.
4. **Reserved machine-local file (`~/.config/kaiki/local.yaml`):** packs never export or overwrite it, so it is safe for settings that belong to one machine. KaikiDE does not read it yet; monitors and other machine-specific Hyprland settings go in `hypr/user.lua`.
5. **Runtime state (`$XDG_RUNTIME_DIR/kaiki.sock`, `~/.cache/kaiki/`):** generated `animations.lua`, PNG thumbnail cache (PNG rather than JPEG to avoid a `glycin` bug), active theme, overlay state (`overlay.json`), and Pomodoro state.
