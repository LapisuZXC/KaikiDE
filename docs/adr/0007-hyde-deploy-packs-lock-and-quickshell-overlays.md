# ADR-0007: Paranormal OSS Identity, HyDE-Style Packs, Lock Screen, and Quickshell Overlays

- **Status:** Accepted
  - **Machine-local file:** `local.json` since [ADR-0009](0009-xdg-config-state-cache.md), `local.yaml` before. Packs never export or overwrite it. KaikiDE reads only the sound files from it ([`config.md`](../config.md#localjson)); other machine-specific settings go in `hypr/user.lua`.
  - **Changed later:** what a pack installed is recorded and can be removed ([ADR-0013](0013-packs-have-receipts.md)); `yomi` and `shiro` live in their own repository, only `kage` is built in ([ADR-0014](0014-base-themes-live-in-their-own-repository.md)).
- **Date:** 2026-12-16
- **Related:** [ADR-0004](0004-rice-first-priorities.md), [ADR-0005](0005-config-ownership-generated.md), [ADR-0006](0006-quickshell-pretty-ui-and-templates.md)

## Context

Preparing KaikiDE for public open-source release surfaced four architectural tensions:

1. **Personal vs. OSS identity:** the original built-in themes were personal or fan themes based on copyrighted characters, not the paranormal (`怪奇`, kaidan) look of the project.
2. **Timid deployment on clean Arch:** overly cautious "non-destructive" defaults leave a fresh Arch install without a complete runnable desktop out of the box, while the maintainer's personal setup needs to live in a separate non-fork configuration repository.
3. **Session lifecycle and locking:** `systemd --user` units bound to `graphical-session.target` do not start automatically under plain Hyprland without UWSM, and lock screen integration was previously marked out of scope.
4. **Pure-Go overlays (`internal/overlay`):** `wl_shm` text rendering with embedded `go-fonts/latin-modern` (GUST Font License) was kept solely to avoid CGO, sacrificing system font polish and Qt6 shaders despite Quickshell already being adopted in [ADR-0006](0006-quickshell-pretty-ui-and-templates.md).

## Decision

1. **Paranormal (`怪奇`) OSS theme line & style bundles:**
   Replace personal and fandom built-in themes in `configs/themes/` with original CC0/Public-Domain/CC-BY-4.0-backed tonal themes (all verified WCAG AAA): `kage` (default obsidian monochrome dark: `bg0 #09090b`, `accent1 #dcdcde`), `yomi` (twilight dusk dark: `bg0 #0e0d12`, `accent1 #c4b5dc`), and `shiro` (ink-wash light: `bg0 #eeede9`, `accent1 #2b303a`). Following HyDE's `hypr.theme` bundle model, themes also carry optional defaults beyond colors — `clock` (`style`, `position`, `size`, `font`), `ui` (`radius`, `border_width`, `glow_intensity`, `layout`), `cursor`/`cursor_size`, and `icon_themes` with Arch-standard fallbacks (`Bibata-Modern-Classic`/`Bibata-Modern-Ice`, `Papirus-Dark`/`Papirus-Light` → `Adwaita`), backed by verified 0%-AI CC0/CC-BY 4.0 bundled wallpapers. Personal themes, cursors, and custom wallpapers live outside core in user config packs.
2. **HyDE-style default install + idempotent user config packs (refines [ADR-0005](0005-config-ownership-generated.md)):**
   `./scripts/install.sh` and `kaiki deploy apply` install a complete, immediately usable default desktop on clean Arch Linux, backed by automatic pre-apply snapshots (`kaiki deploy rollback`). Personal setups live in a separate non-fork config pack applied idempotently with two explicit merge rules:
   - **Replace / override:** `hypr/user.lua` (sourced last from `hyprland.lua`), `local.yaml`, `templates/*.tmpl`, `waybar/config.jsonc`, `anim.json`, `overlay.json`, `hypridle.conf`.
   - **Additive / alongside:** `themes/*.json`, `wallpapers/<theme>/`, `emblems/`, `pkg_user.lst`.
3. **UWSM autostart and `hyprlock` + `hypridle`:**
   Adopt **`uwsm`** as the primary session manager activating `graphical-session.target` and user services, paired with a fallback guard in `hypr-kaiki.lua` when `UWSM_FINALIZE_VARNAMES` is unset. Document `greetd` (`tuigreet` / `regreet`) as opt-in without mutating `/etc` during default deploy. Bring screen locking into scope using **`hyprlock` + `hypridle`** (`loginctl lock-session`, `inhibit_sleep = 2`, `misc.allow_session_lock_restore = true`, `$LAYOUT` XKB indicator for RU/EN/JP keyboards, themed via `configs/templates/hyprlock.conf.tmpl`).
4. **Pragmatic `CGO_ENABLED=0` + Quickshell overlays:**
   Keep `kaiki` and `kaikid` CGO-free as a pragmatic choice for rolling-Arch ABI stability and static binaries rather than dogma. Migrate `desktop-clock` and `activate-linux` overlays into Quickshell QML (`shell/`, `WlrLayer.Bottom`, click-through, system fonts, Qt6 glow) so `go-fonts/latin-modern`, `tdewolff/canvas`, and `neurlang/wayland` can be retired from `go.mod`.

## Consequences

- Clean Arch installs produce a polished, runnable `kage` desktop out of the box with snapshot rollback.
- Personal setups remain clean, reproducible, and upgradeable in a separate config-pack repo without forking KaikiDE.
- Session startup, sleep locking, and overlay typography/licensing become simpler and consistent with Arch + Hyprland + Quickshell best practices.
