# ADR-0003: `hyprimate` as a first-class engine in `base` with auto-build and ABI fallback

- **Status:** Accepted (2026-12-10). Confirmed as KaikiDE's main differentiator by [ADR-0008](0008-de-inspired-by-hyde.md).

## Context

Physics-based WASM window animations (`JustinBacher/hyprimate`: `cloth`, `liquid`, `paper`, `bubble`, `smoke`, `swarm`) are a signature visual feature of KaikiDE. On rolling-release Arch Linux the plugin carries two risks:

1. `hyprpm` fails on Arch: the build needs WASI SDK 25.0 and the Wasmtime 51 C API with an RPATH to `libwasmtime.so`.
2. Any minor `hyprland` update via `pacman -Syu` breaks the ABI of a previously built `hyprimate.so`.

`hyprimate` also requires strict Hyprland config invariants (`wobble.enabled = false`, `suppress_event = "maximize"` on `.*`, `no_blur = true` on `.*` windows, `inactive_opacity = 1.0`, 3D workspace transitions disabled in favor of native `slide`).

## Decision

Keep `hyprimate` as the **default first-class engine in the `base` profile**, and close both risks inside `internal/anim`:

1. **Reproducible build:** `kaiki anim build-hyprimate`, offered by the installer (`scripts/install.sh`), builds a pinned upstream commit, fetches and caches WASI SDK + Wasmtime C API in user space (`~/.local/share/kaiki/hyprimate/`), builds `hyprimate.so` against the installed Hyprland headers, and writes an ABI stamp (`abi.json`: Hyprland version, commit, `abi_hash` from `Hyprland --version`, build hash, timestamp).
2. **Automatic ABI fallback & Lua gate:** before loading the plugin, `internal/anim` resolves symlinks on `hyprimate.so` and compares the running `hyprland` `abiHash` (which encodes shared library versions like `hyprgraphics` as well as tag/commit) with `abi.json`.
   - Versions and `abiHash` match → generate `animations.lua` with `hyprimate` and all required invariants, gating `plugin.hyprimate.*` and `no_blur` behind `hl.get_loaded_plugins()` so an unloaded plugin never causes `unknown config key` errors at startup; if live `PluginLoad` fails anyway, `Apply` rolls back `animations.lua` to native curves and reloads.
   - Plugin missing or ABI drifted after `pacman -Syu` → `anim` **does not break the session**: it generates native Hyprland bezier curves and sends a desktop notification suggesting `kaiki anim rebuild-hyprimate`.

## Rejected alternatives

- **Move `hyprimate` to optional `extras`:** simpler install, but the default KaikiDE loses its main visual feature.
- **Hard dependency without fallback:** breaks the desktop after every `hyprland` update on Arch.

## Consequences

- **Plus:** the signature effect out of the box, and resilience to `pacman -Syu` and clean installs.
- **Cost:** `internal/anim` maintains two generators (`hyprimate` + `native`) and a local C++/WASM plugin build loop.
