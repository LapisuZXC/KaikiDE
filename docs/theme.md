# Theme engine (`internal/theme`) and palette math (`internal/platform/wcag`)

`internal/theme` owns theme schemas, inheritance (`extends`), automatic derivation of palettes and the 16 ANSI colors, WCAG 2.1 contrast validation, persistent state (`state.json`), and parallel application to every installed app.

> Per [ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md), plain-text target configs render via embedded Go `text/template` files (`configs/templates/*.tmpl`) that users can override without recompiling by placing matching files in `~/.config/kaiki/templates/<name>`.

```mermaid
flowchart LR
    CLI["kaiki theme [--json]\n(internal/app)"] --> Theme["internal/theme\nService"]
    Configs["configs/themes/*.json\nconfigs/templates/*.tmpl\n(embed.FS)"] --> Theme
    UserThemes["~/.config/kaiki/themes/*.json\n~/.config/kaiki/templates/*.tmpl\n~/.config/kaiki/targets.yaml"] --> Theme
    Theme --> WCAG["platform/wcag"]
    Theme --> REN["renameio/v2"]
    Theme -->|"Target (internal seam, parallel)"| Targets["18 targets: hyprland · hyprlock · waybar · swaync · rofi\nkitty · tmux · neovim · shell\ngtk · qt · fontconfig · obsidian · firefox\nchromium · telegram · readers · wallpaper\n+ declarative targets.yaml"]
    Targets --> Hypr["platform/hypripc"]
    Targets --> Kitty["platform/kittyipc"]
```

## Structure and key invariants

1. **Built-in and user themes:** three OSS paranormal themes (`kage`, `yomi`, `shiro`) are embedded in the binary through `configs.Themes` (`embed.FS`); files in `~/.config/kaiki/themes/*.json` extend or override them by `id`.
2. **Style-bundle defaults (`clock`, `ui`, `anim`, `fonts`):** themes may declare optional `clock` (`style`, `position`, `size`, `font`), `ui` (`radius`, `border_width`, `glow_intensity`, `layout`), `anim` (`engine`, `window_style`, `intensity`, `speed`, `drag_enabled`, `border_shimmer`, `blur_enabled`), and `fonts` (`ui`, `mono`, `cjk`, `size`, `fallback`, `packages`) defaults inherited across `extends` (with `glow_intensity` reset on `dark ↔ light` flips). `clock` (`~/.cache/kaiki/overlay.json` `themes.<id>`), `anim` (`~/.config/kaiki/anim.json` `themes.<id>`), and `fonts` (`~/.config/kaiki/fonts.json` `themes.<id>`, with user-imported `.ttf`/`.otf`/`.ttc` files stored in `~/.local/share/fonts/kaiki/`) persist per theme and sync automatically on `kaiki theme switch` with `{ reset_theme: true }`, while Quickshell reads `ui`/`fonts`/`anim`/`overlay` live over `kaiki.sock`.
3. **Overridable app templates & declarative targets:** plain-text app outputs (`hypr.lua.tmpl`, `hyprlock.conf.tmpl`, `hypridle.conf.tmpl`, `waybar.css.tmpl`, `swaync.css.tmpl`, `swaync-style.css.tmpl`, `rofi.rasi.tmpl`, `rofi-config.rasi.tmpl`, `kitty.conf.tmpl`, `tmux.conf.tmpl`, `nvim-palette.lua.tmpl`, `nvim-colors.lua.tmpl`, `nvim-plugin.lua.tmpl`, `starship.toml.tmpl`, `gtk-settings.ini.tmpl`, `gtk-colors.css.tmpl`, `qtct-colors.conf.tmpl`, `qtct.conf.tmpl`, `kde-colors.tmpl`, `fontconfig.conf.tmpl`, `obsidian.css.tmpl`, `telegram-colors.tmpl`, `zathurarc.tmpl`, `swayimg.lua.tmpl`, `mpv.conf.tmpl`, `uosc.conf.tmpl`) live in `configs.Templates` (`configs/templates/*.tmpl`). Before rendering a template, `internal/theme` checks `~/.config/kaiki/templates/<name>` and uses it verbatim when present, exposing `.Colors.*`, `.FGOn.*`, `.Accent1H/.Accent1S/.Accent1L`, `.ANSI`, `.Clock.*`, `.UI.*`, `.Fonts.*`, `.ThemeIDs`, metadata fields (`.ID`, `.Variant`, `.IconTheme`, `.Cursor`, `.CursorSize`, `.Wallpaper`), and helpers (`stripHash`, `rgbCSV`, `q`, `mixHex`, `xmlEsc`). Users can add extra apps without editing Go code via `~/.config/kaiki/targets.yaml` (`name`, `template`, `output`, optional `if_bin`, `if_path`, and argv `reload_cmd`), where `output` paths are validated against escaping `$HOME` or `$XDG_CONFIG_HOME` (including symlinks). Structured JSON/ZIP targets and live INI/JSON merges remain in Go so unknown user keys are never clobbered.
4. **Minimal schema and `extends`:** `label + bg0 + accent1` is enough. The variant (`dark`/`light`), surfaces (`bg1`, `bg2`, `border_in`), text (`fg0`, `fg1`, `muted`), the secondary accent (`accent2`, a `+41°` HLS shift), the contrasting `accent1_fg`, semantic colors, and the 16 ANSI colors are derived automatically. The `extends` chain is protected against cycles (`ErrCyclicInheritance`) and resets derived colors when the variant flips `dark ↔ light`.
5. **WCAG 2.1 thresholds (`Validate`):** `fg0/bg0 >= 4.5:1` (warning below `7.0:1`), `fg1/bg0 >= 4.5:1`, `accent1_fg/accent1 >= 4.5:1`, `accent1/bg0 >= 3.0:1`. `Apply` rejects an invalid theme before writing any file.
6. **Parallel targets with graceful skip:** all target adapters behind the internal `target` seam check `Available(env)`. Apps not installed on a clean Arch get status `skipped`; the rest run in parallel goroutines with a deterministic `ApplyReport`.
7. **Toolkit invariants:**
   - **Fontconfig (`99-kaiki-theme.conf`):** renders `~/.config/fontconfig/conf.d/99-kaiki-theme.conf` mapping `sans-serif` / `system-ui` to `.Fonts.UI` (with `.Fonts.CJK` fallback) and `monospace` to `.Fonts.Mono` for Electron, Chromium, and desktop apps that do not expose their own font setting.
   - **GTK3/GTK4 live reload:** a wrapper `~/.local/share/themes/kaiki-<id>/gtk-3.0/gtk.css` + a **zero-byte** `~/.config/gtk-3.0/gtk.css` + switching `gsettings` (`gtk-theme`, `font-name`, `document-font-name`, `monospace-font-name`).
   - **Qt/KDE6:** `qt5ct.conf`, `qt6ct.conf`, `kdeglobals` (`AccentColor`, `LastUsedCustomAccentColor`, `font`, `fixed`), and `Kaiki.colors` without installing `plasma-integration`; shared `qt5ct.conf`, `qt6ct.conf`, and `kdeglobals` use non-destructive INI merging updating `[Appearance]`/`[Fonts]`/`[General]` while preserving unrelated sections and keys (ADR-0005), plus live-repainting open Dolphin windows and signaling `KGlobalSettings.notifyChange` (`0`, `1`, `4`) via `dbus-send`/`qdbus6`.
   - **Obsidian:** non-destructive merge of `appearance.json` (`theme`, `accentColor`, enabling `kaiki` and removing stale `arch-rice` while preserving custom keys/snippets).
   - **SwayNC & Rofi:** writes `theme.css`/`theme.rasi`, generates `swaync/style.css` / `rofi/config.rasi` when absent, migrates legacy inline `theme-switch` blocks to `@import "theme.css"` / `@import "theme.rasi"`, and syncs `rofi/theme.rasi` on wallpaper changes (`CycleWallpaper`/`SetWallpaper`).
   - **Hyprlock:** renders `~/.config/hypr/hyprlock.conf` (`hyprlock.conf.tmpl`) synced to palette colors, `UI` tokens, active wallpaper, and XKB `$LAYOUT`; updated on both theme switches and wallpaper changes (`CycleWallpaper`/`SetWallpaper`).
   - **Neovim:** renders `kaiki_palette.lua`, full `colors/kaiki.lua`, and LazyVim live-reload `lua/plugins/z_kaiki.lua` (removing legacy `z_arch_rice.lua` when `lua/plugins/` exists).
   - **Firefox (`pywalfox`):** writes `~/.cache/wal/colors.json` and runs `pywalfox <variant>` + `update`. Because Pywalfox assumes dark ink in `color0` to synthesize light-mode text (`color16 = color0 * 2.25`), `firefoxTarget` maps light themes' dark `fg0` into `color0` and `bg2` into `color7`, enforcing WCAG AA contrast across derived Pywalfox toolbar/tab slots in both `light` and `dark` variants.
   - **Telegram Desktop:** a `.tdesktop-theme` ZIP rendered from `telegram-colors.tmpl` (`#00000000` instead of `transparent`, explicit `historyUnreadBarBg`, and a 64×64 PNG `tiled.png`).
8. **Fastfetch logo (`fastfetch`):** a theme names its own terminal icon, separate from the emblem and the wallpapers: `"fastfetch": {"logo": "<name>.png", "width": 22, "tint": true}`. `logo` is a plain filename ending in lowercase `.png` (at most 4096×4096 when tinted), looked up in `~/.local/share/kaiki/logos/` first, so a user file replaces a built-in one of the same name, then in the logos built into the binary (`configs.Logos`, `configs/logos/*.png`). `width` is in terminal columns (default 22, at most 120). With `tint`, only the image's alpha is kept and painted in the theme's `accent1`, so one line mask follows palette edits and themes that extend a built-in one; without it the file is used as is. On `kaiki theme switch` the shell target writes the result to `~/.config/fastfetch/kaiki-logo.png` and points `config.jsonc` at it with the `kitty-direct` logo type, so the icon shows in kitty, the required terminal; other terminals need their own fastfetch logo settings. A child's `fastfetch` block replaces the parent's whole, so a colored sticker does not inherit `"tint": true`. A missing or unreadable logo never fails a switch: fastfetch falls back to its default logo in theme colors, the stale `kaiki-logo.png` is removed, and `kaiki theme validate` reports a warning.
9. **Portable theme bundles (`export` / `import`):** themes export into deterministic `.tar.gz` archives (`theme.json`, `wallpapers/`, `emblems/`, `logos/`, `fonts/`, `cursors/`; a built-in logo is included too, and import leaves names that match a built-in logo to the binary instead of installing a user copy that would shadow it; imported logos must carry a PNG signature). Default exports bake resolved live state (`clock`, `anim`, `fonts` overrides, and active wallpaper), while `--raw` preserves unmerged source `extends`. `import` stages into a temporary directory, blocks archive path/symlink escapes and invalid fonts/WCAG palettes before writing, checks ID collisions (`--force` creates a backup; `--as=<new-id>` renames), records newly installed non-shared assets in `~/.local/share/kaiki/manifests/<id>.json`, and installs theme JSON, wallpapers, emblems, logos, user fonts (refreshing `fc-cache`), and cursors. `kaiki theme delete` (and `v1/theme.delete`) removes only unshared manifest-owned assets alongside generated `kaiki-<id>` GTK/Qt artifacts and per-theme entries in `state.json`, `fonts.json`, `anim.json`, and `overlay.json`, preserving sibling themes cleanly.

## Commands

```sh
kaiki theme [--json] list
kaiki theme [--json] current
kaiki theme [--json] validate [theme-id]
kaiki theme [--json] switch [--dry-run] [--no-notify] [theme-id|next|prev]
kaiki theme [--json] wallpaper [next|prev] [--no-notify]
kaiki theme [--json] fonts <list|set|import|delete> [args...]
kaiki theme [--json] export [theme-id] [out.tar.gz] [--raw]
kaiki theme [--json] import <archive|dir> [--force] [--as=<new-id>] [--dry-run]
kaiki theme [--json] delete <theme-id> [--dry-run] [--no-backup] [--keep-wallpapers]
kaiki diag [--json] validate
```
