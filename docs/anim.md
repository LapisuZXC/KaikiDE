# Animation module (`internal/anim`) and `hyprimate`

The module implements [ADR-0003](adr/0003-hyprimate-abi-fallback.md): `hyprimate` is the default first-class engine (`engine=auto`), and any ABI change after `pacman -Syu` automatically and safely falls back to native Hyprland bezier curves with a user notification.

## Data flow

```mermaid
flowchart LR
  CFG["~/.config/kaiki/anim.json"] --> SVC["anim.Service"]
  ABI["~/.local/share/kaiki/hyprimate/abi.json + hyprimate.so"] --> RES["ResolveEngine"]
  HYPR["platform/hypripc (Version/Plugins)"] --> RES
  SVC --> RES
  RES -->|ABI ok| HYPRLUA["RenderAnimationsLua (hyprimate + invariants)"]
  RES -->|ABI mismatch / missing .so| NATLUA["RenderAnimationsLua (native bezier)"]
  RES -->|Fallback| NOTIFY["Notifier (desktop notification)"]
  HYPRLUA --> OUT["~/.cache/kaiki/animations.lua"]
  NATLUA --> OUT
  OUT --> RELOAD["hypripc PluginLoad/Unload + Reload"]
```

A theme switch writes `animations.lua` between the theme's `theme.lua` and the reload (`theme.ApplyOptions.SyncHypr`), so Hyprland reads both in one reload. If the animations cannot be applied, the `hyprland` target reloads by itself; if that target is off, the animations are applied after the switch.

## The shell follows the same settings

Quickshell reads `intensity` and `speed` live over `kaiki.sock` and times every shell transition with them through `ms()` in `shell/KaikiClient.qml`: a panel replacing another in the open window, hover and selection colours, the OSD's level bar and the notification hub. A surface appearing or going (a panel window, the OSD, the language menu) is Hyprland's to animate (`windowsIn`, `layersIn`, hyprimate), so the shell does not move it a second time. `speed` scales durations (`fast` 0.7×, `smooth` 1.35×, `normal` 1×), `reduced` shortens them by 30% and `minimal` makes them instant. A row picked with the keyboard lights at once and eases only as it fades, so a held arrow key leaves no smear. Per-theme values in `anim.json` make this the theme's motion token.

## What `animations.lua` does not set

The corner radius and the border width belong to the theme and `ui.json` and are written to `theme.lua` ([`theme.md`](theme.md#per-theme-look-uijson)). `animations.lua` loads after it, so it sets neither; from `decoration` it keeps the opacity, shadow, blur and `rounding_power = 2.4` (the curve of the corner, not its size).

## `hyprimate` invariants

With `hyprimate` active, the generator guarantees six rules (without them the plugin crashes or ignores transparent/maximized windows):

1. `decoration.wobble.enabled = false` — native wobble is incompatible with `hyprimate` (always kept outside the plugin-loaded gate so the plugin can load).
2. `decoration.inactive_opacity = 1.0` — semi-transparent inactive windows bypass the deformation (applied inside the `hl.get_loaded_plugins()` gate; native `0.96` applies when unloaded).
3. `hl.window_rule({ name = "hyprimate-no-window-blur", match = { class = "negative:^kitty$" }, no_blur = true })` when `blur_enabled = true` (or `.*` when `blur_enabled = false`) — disables blur on windows that require `CWindow::shouldBlur() == false` for deformation while preserving frosted-glass blur for Kitty and Wayland layers (gated behind `hl.get_loaded_plugins()`).
4. `plugin.hyprimate.workspace.enabled = false`, `during_workspace_switch = false`, `workspace_movement = false` — native `slide` on workspaces without 3D shaders (wrapped in `if hyprimate_loaded then ... end` so an unloaded plugin never causes `unknown config key` errors at startup).
5. `suppress_event = "maximize"` in `~/.config/hypr/hyprland.lua` — checked by `kaiki anim status`.
6. `hl.window_rule({ name = "hyprimate-no-tiled-kitty-shadow", match = { class = "^kitty$", float = false }, no_shadow = true })` when `blur_enabled = true` — hyprimate drops every effect of a blurred window whose shadow reaches past the screen edge, and with ordinary gaps the shadow of a tiled window does. A floating kitty keeps its shadow.

hyprimate keeps the effect of a window in motion through a config reload, and every move that follows carries the old effect on. A theme switch moves windows itself, as the bar restarts. When `animations.lua` changed, `Apply` therefore turns `open` and `movement` off with `/eval` right before the reload, which frees those windows for the new style. The two are separate requests on purpose: in one `[[BATCH]]` the plugin sees only the final settings and frees nothing.

## ABI & runtime fallback layers

1. **Full `abiHash` verification:** `abi.json` records `abi_hash` from `Hyprland --version` (`Version ABI string`), and `ResolveEngine` compares it against `j/version`'s `abiHash` (catching library ABI bumps such as `hyprgraphics` even when the Hyprland tag and commit stay unchanged).
2. **Symlink resolution (`RUNPATH`):** `ResolveEngine` resolves symlinks on `hyprimate.so` via `filepath.EvalSymlinks` so `$ORIGIN/wasmtime` resolves relative to the real binary directory.
3. **Lua `hl.get_loaded_plugins()` gate:** `animations.lua` checks whether `hyprimate` is loaded before registering `plugin.hyprimate.*` keys, and notifies on `hyprland.start` if `hyprctl plugin load` fails and the plugin is not loaded.
4. **Live `PluginLoad` rollback:** if `Apply` fails to load `hyprimate.so` at runtime, it automatically rewrites `animations.lua` with native bezier curves, reloads Hyprland, and sends a fallback notification. A refused load is no failure when the plugin is in Hyprland's list: at login both `animations.lua` and `kaiki theme switch` load it, and the later one is refused.

## Reproducible user-space build

`kaiki anim build-hyprimate` runs without `sudo` inside `~/.local/share/kaiki/hyprimate/`:

- builds the pinned upstream commit `anim.HyprimateRef` with our patch, `internal/anim/patches/hyprimate.patch`. `--ref=<commit|branch>` tries another one, without the patch. To bump the pin, fit the patch to the new commit, build and run it live, then update the constant;
- the patch does three things. A floating window opens with the effect; upstream leaves it to Hyprland. A window whose rule names an `animation` keeps that one. A window that fills the screen closes with the effect in every style: Hyprland counts 2 px around each window, and the styles that need the whole picture of it refused one that reached past the screen;
- verifies the WASI SDK and Wasmtime archives against the pinned `anim.WASISDKSHA256` / `anim.WasmtimeSHA256`, so a replaced release asset aborts the build;
- checks system tools (`git`, `cmake`, `make`, `c++`, `pkg-config hyprland`, `tar`);
- downloads (strictly via an HTTPS GitHub allowlist with every redirect checked) and caches WASI SDK 25.0 and the Wasmtime 51 C API in `toolchain/`;
- builds `hyprimate.so` with `CMAKE_INSTALL_PREFIX=~/.local/share/kaiki/hyprimate`, `CMAKE_INSTALL_LIBDIR=.`, `CMAKE_INSTALL_DATADIR=~/.local/share/kaiki/hyprimate/share`, and an `RPATH` to `libwasmtime.so`, caps parallel C++ compilation based on system RAM (`--jobs` overrides the automatic cap: `1` for `<=8 GiB`, `2` for `<=16 GiB`, `3` for `<=24 GiB`, `4` above), runs `cmake --install` (installing `hyprimate.so`, `wasmtime/libwasmtime.so`, and `share/hyprimate/shaders/`), and writes the `abi.json` stamp (`hyprland_tag`, `hyprland_commit`, `abi_hash`, `so_sha256`, `built_at`) from the installed `Hyprland --version`. If the running Hyprland session has an older `abiHash`, `rebuild-hyprimate` skips live loading and asks for a Hyprland restart.

- **Per-theme presets (`themes.<id>`):** each theme may bundle an `anim` default (`kage` -> `smoke`, `yomi` -> `gaze`, `shiro` -> `paper`), and `kaiki anim set` / `v1/anim.set` stores edits per theme in `~/.config/kaiki/anim.json` (`themes.<id>`), automatically synced on `kaiki theme switch` and resettable via `{ reset_theme: true }`.
- **Edits are patches:** `v1/anim.set` takes only the fields to change and `kaikid` merges them into `anim.json` (see [`protocol.md`](protocol.md#settings-writes-are-patches)). `kaiki anim set` sends its flags the same way, so the daemon is the one writer while it runs and the settings hub hears of the change, with `--no-apply` too; without a daemon the CLI merges into the file itself. A change that sets a value already in effect writes nothing, and an `anim.json` that does not parse is reported and left untouched.
- **Keys and layers:** every key of `anim.json` with its values and default is in [`config.md`](config.md#animjson); `kaiki config explain anim` says which layer (default, theme, your override) each value in force comes from.

## Commands

```bash
kaiki anim [--json] status
kaiki anim [--json] apply [--dry-run] [--quiet]
kaiki anim [--json] set [--engine=auto|hyprimate|native] [--style=cloth] [--intensity=full|reduced|minimal] [--speed=fast|normal|smooth] [--drag=true|false] [--blur=true|false] [--no-apply] [--dry-run]
kaiki anim [--json] build-hyprimate [--force] [--jobs=<N>] [--ref=<commit>]
kaiki anim [--json] rebuild-hyprimate [--force] [--jobs=<N>] [--ref=<commit>]
```

## The `gaze` style

`gaze` is Kaiki's own look, not a style of hyprimate. It is four effect packages, one per window event, in `internal/anim/gaze/`: a manifest each (`open.json`, `close.json`, `move.json`, `resize.json`), shared GLSL (`kit.glsl`, the eye shaders), and a small WASM guest each, compiled from `src/`.

- **Installing.** The packages are embedded in the binary. `kaiki anim apply` writes the ones that differ to `~/.local/share/kaiki/effects/gaze/` and names them in `animations.lua` as `plugin.hyprimate.window.<event>.effect`. hyprimate shows no animation at all for a package it cannot read, so if they cannot be written the style renders as `swarm`; `kaiki anim apply` says why.
- **Length.** Open takes 1.0 s and close 0.8 s at normal speed, and both follow `speed` and `intensity`. Move and resize have no length: they end when the window rests and the button is up.
- **Floating windows** open as an eye too, with the plugin built by `kaiki anim build-hyprimate` (it has our patch, see above). With a plugin from before 0.7 they grow in with Hyprland's own `popin`, which the plugin reports as a resize, so the eyes of `resize` surround them.
- **The pointer** is given once, when the event starts. Open and close stare at that point; move and resize carry it along with the window or with the edges being dragged.
- **Changing it.** After editing `src/`, run `make effects` and commit the `.wasm` files with `src/sources.sha256`; a test fails when they are out of step. A new `anim.HyprimateRef` may change the package format: check all four events before moving the pin.
