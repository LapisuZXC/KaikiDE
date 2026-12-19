# Click-through overlays (`internal/overlay` and `shell/`)

Desktop overlays (`desktop-clock` and the optional `activate-linux` watermark) split cleanly along the `kaiki.sock` seam ([ADR-0007](adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md)):

- **`internal/overlay` (`kaikid` + `kaiki overlay`):** owns validation, theme-derived clock defaults and per-theme overrides (`themes.<id>`) in `~/.config/kaiki/overlay.json` (a setting, so it survives clearing the cache), synced automatically on `kaiki theme switch` and resettable via `{ reset_theme: true }`, publishing `overlay` events over `$XDG_RUNTIME_DIR/kaiki.sock`.
- **Quickshell Qt6 QML (`shell/DesktopClockOverlay.qml`, `shell/ActivateLinuxOverlay.qml`):** renders click-through `PanelWindow` / `WlrLayershell` windows using system fonts (`JetBrainsMono Nerd Font`, `Noto Sans CJK JP`) and native Qt6 QML typography/Canvas.

## Wayland layer configuration (`shell/`)

- **`DesktopClockOverlay.qml`:** `WlrLayer.Bottom`, `ExclusionMode.Ignore`, `WlrKeyboardFocus.None`, and an empty `mask: Region {}` input mask (**fully click-through**).
- **Six `desktop-clock` styles:** `stacked` (Poster Stack), `outline` (Neon Outline via QML `Canvas`), `editorial` (Editorial), `cyber` (Cyber HUD with a seconds progress bar), `analog` (Analog Dial via QML `Canvas`), `japanese` (Kanji Minimal with `Noto Sans CJK JP`, e.g. `月曜日`).
- **Six anchors & three scales:** `top-left`, `top-center`, `top-right`, `center`, `bottom-left`, `bottom-right`; sizes `S` (`0.78×`), `M` (`1.0×`), `L` (`1.24×`).
- **`ActivateLinuxOverlay.qml`:** `WlrLayer.Overlay`, `ExclusionMode.Ignore`, empty `mask: Region {}`, `ru` / `en` languages, disabled by default on clean Arch and toggled via `kaiki overlay toggle activate` or `v1/overlay.toggle`.

## Commands and RPC

```bash
kaiki overlay [--json] status
kaiki overlay [--json] clock [--enabled=true|false] [--style=stacked|outline|editorial|cyber|analog|japanese] [--position=top-left|top-center|top-right|center|bottom-left|bottom-right] [--size=S|M|L]
kaiki overlay [--json] activate [--enabled=true|false] [--lang=ru|en]
kaiki overlay [--json] toggle <clock|activate>
```

`kaiki.sock` methods: `v1/overlay.status`, `v1/overlay.set`, `v1/overlay.toggle`; events are published on the `overlay` topic.
