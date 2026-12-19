# ADR-0001: Hybrid UI strategy G3 (CGO-free daemon + `bubbletea` TUI + `gotk4` on demand)

- **Status:** Superseded (accepted 2026-12-10).
  - The priority premise is replaced by [ADR-0004](0004-rice-first-priorities.md) and then [ADR-0008](0008-de-inspired-by-hyde.md).
  - The `gotk4` `kaiki-ui` binary is replaced by [ADR-0006](0006-quickshell-pretty-ui-and-templates.md) (Quickshell).
  - The pure-Go Wayland overlays are replaced by [ADR-0007](0007-hyde-deploy-packs-lock-and-quickshell-overlays.md).
  - **Still in force:**
    - two CGO-free Go binaries (`kaikid` and `kaiki`);
    - the `bubbletea` TUI;
    - the rule that UI clients hold no business logic.

## Context

In the `v0` prototype, three resident Python + GTK3 processes (`desktop-clock`, `activate-linux`, `calendar-daemon`) used ~90–140 MB of RAM around the clock, and interactive menus took ~180–450 ms to cold-start. The target display is `1920×1080` at fractional scale `1.5` (logical `1280×720`), so compact layouts, `fcitx5-mozc` (RU/EN/JP) in input fields, a convenient mouse-driven calendar and wallpaper picker (including drag-and-drop), and a codebase that is easy to own in Go all matter.

## Decision

Adopt **strategy G3**:

1. **`kaikid` (CGO-free, one resident process):** owns all domain logic, timers, D-Bus, the `kaiki.sock` socket, and lightweight click-through overlays without input (`desktop-clock`, optional `activate-linux`) via pure-Go Wayland (`wl_shm` + `wlr-layer-shell`).
2. **`kaiki` (CGO-free):** a single CLI plus keyboard menus as a `bubbletea` TUI in a floating `kitty` window (native `fcitx5-mozc` and Kitty Graphics Protocol without CGO).
3. **`kaiki-ui` (separate CGO binary on `gotk4` + `gtk4-layer-shell`):** launched only on demand for mouse-driven surfaces (calendar, wallpaper picker with drag-and-drop, optionally clipboard); uses no memory when closed and contains **no business logic**.

## Rejected alternatives

- **G1 (all GUI and resident overlays on `gotk4`):** simpler font rendering at scale `1.5`, but keeps a CGO/GTK4 process resident (~25–35 MB, estimated).
- **G2 (100% pure Go, no GTK):** no CGO and fast builds, but the calendar and the wallpaper panel with drag-and-drop are less convenient in a TUI than in a GTK4 window.

## Consequences

- **Plus:** minimal resident memory, fast CGO-free core builds, `fcitx5-mozc` in both graphical menus and the TUI, and the option to replace `kaiki-ui` (for example with Rust) behind the same `kaiki.sock`.
- **Cost:** careful pure-Go font rendering and fractional scaling in `platform/wlshm` for the overlays, and GTK4 C headers when building `kaiki-ui` on a clean Arch install.
