# Theme engine (`internal/theme`) and palette math (`internal/platform/wcag`)

`internal/theme` owns theme schemas, inheritance (`extends`), automatic derivation of palettes and the 16 ANSI colors, WCAG 2.1 contrast validation, persistent state (`~/.local/state/kaiki/state.json`: the active theme and the wallpaper chosen per theme), and parallel application to every installed app.

> Per [ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md), plain-text target configs render via embedded Go `text/template` files (`configs/templates/*.tmpl`) that users can override without recompiling by placing matching files in `~/.config/kaiki/templates/<name>`.

```mermaid
flowchart LR
    CLI["kaiki theme [--json]\n(internal/app)"] --> Theme["internal/theme\nService"]
    Configs["configs/themes/*.json\nconfigs/templates/*.tmpl\n(embed.FS)"] --> Theme
    UserThemes["~/.config/kaiki/themes/*.json\n~/.config/kaiki/templates/*.tmpl\n~/.config/kaiki/targets.json\n~/.config/kaiki/theme.json"] --> Theme
    Theme --> WCAG["platform/wcag"]
    Theme --> REN["renameio/v2"]
    Theme -->|"Target (internal seam, parallel)"| Targets["21 targets: hyprland · hyprlock · waybar · swaync · rofi\nkitty · tmux · neovim · shell\ngtk · qt · fontconfig · obsidian · firefox\nchromium · telegram · telegram-restart · learnharness · readers · wallpaper · login\n+ declarative targets.json"]
    Targets --> Hypr["platform/hypripc"]
    Targets --> Kitty["platform/kittyipc"]
```

## Structure and key invariants

1. **Built-in and user themes:** `kage` is embedded in the binary through `configs.Themes` (`embed.FS`), so there is a theme without a network; `yomi` and `shiro` come from [`kaiki-theme-base`](repositories.md), which `install.sh` imports ([ADR-0014](adr/0014-base-themes-live-in-their-own-repository.md)). A machine that used one of them when it was built in keeps it: see "Themes that moved out" below; files in `~/.config/kaiki/themes/*.json` extend or override them by `id`. A user file that cannot be used (a syntax error, a value out of range, a name that is not a theme id) does not stop the other themes: `list`, `validate`, the TUI and the theme panel show it with the reason, `next` and `prev` skip it, and only asking for it, or for a theme that extends it, fails. A broken copy of a built-in theme is reported the same way instead of giving way to the built-in in silence, and a selected theme whose file breaks stays selected.
2. **Style-bundle defaults (`clock`, `ui`, `anim`, `fonts`):** themes may declare optional `clock` (`style`, `position`, `size`, `font`), `ui` (`radius`, `border_width`, `glow_intensity`, `layout`, `launcher`), `anim` (`engine`, `window_style`, `intensity`, `speed`, `drag_enabled`, `border_shimmer`, `blur_enabled`), and `fonts` (`ui`, `mono`, `cjk`, `size`, `fallback`, `packages`) defaults inherited across `extends` (with `glow_intensity` reset on `dark ↔ light` flips). `clock` (`~/.config/kaiki/overlay.json` `themes.<id>`), `anim` (`~/.config/kaiki/anim.json` `themes.<id>`), and `fonts` (`~/.config/kaiki/fonts.json` `themes.<id>`, with user-imported `.ttf`/`.otf`/`.ttc` files stored in `~/.local/share/fonts/kaiki/`) persist per theme and sync automatically on `kaiki theme switch` with `{ reset_theme: true }`, while Quickshell reads `ui`/`fonts`/`anim`/`overlay` live over `kaiki.sock`. The look (`ui` and the cursor) has its own per-theme layer, `~/.config/kaiki/ui.json`; see [Per-theme look](#per-theme-look-uijson). A `fonts.json` that does not parse is not read as empty: themes fall back to their own fonts, and `kaiki theme fonts set` / `v1/theme.fonts_set` fail with an error naming the file instead of overwriting it, so the overrides of the other themes are still there once the typo is fixed. While the file is broken, `kaiki theme delete` and a theme import leave it alone too, so a deleted theme's font override stays in it until removed by hand.
   - **Reading colors (`reading`):** a theme may bring its own colors for long texts with marked words: `text`, `new` (a word met for the first time), `learning`, `note` (small text by a word, such as furigana) and `due` (the line under a word to review), each `#rrggbb` and each optional. KaikiDE does not use them; it validates them and passes them on in `kaiki theme --json current`, and leaves `reading` out for a theme without them, so that a reading program derives its own from the palette. A child theme inherits the block unless it changes `colors`. An installed theme that differs from the imported one only by lacking the block is updated, not refused.
   - **Oddities (`oddities`):** `true` lets the shell be a little wrong in this theme: one eye of the [eye launcher](launcher.md) watches you. Without the field a child theme follows the theme it extends, and any other has none. An installed theme that differs from the imported one only by lacking the field is updated, not refused.
3. **Overridable app templates & declarative targets:** plain-text app outputs (`hypr.lua.tmpl`, `hyprlock.conf.tmpl`, `hypridle.conf.tmpl` (rendered from the idle times, not the theme: [`desktop.md`](desktop.md#idle-times-and-hypridleconf)), `waybar.css.tmpl`, `swaync.css.tmpl`, `swaync-style.css.tmpl`, `rofi.rasi.tmpl`, `rofi-config.rasi.tmpl`, `kitty.conf.tmpl`, `tmux.conf.tmpl`, `nvim-palette.lua.tmpl`, `nvim-colors.lua.tmpl`, `nvim-plugin.lua.tmpl`, `starship.toml.tmpl`, `gtk-settings.ini.tmpl`, `gtk-colors.css.tmpl`, `qtct-colors.conf.tmpl`, `qtct.conf.tmpl`, `kde-colors.tmpl`, `fontconfig.conf.tmpl`, `fontconfig-apps.conf.tmpl`, `sddm-login.conf.tmpl`, `learnharness-*.tmpl`, `obsidian.css.tmpl`, `telegram-colors.tmpl`, `zathurarc.tmpl`, `swayimg.lua.tmpl`, `mpv.conf.tmpl`, `uosc.conf.tmpl`) live in `configs.Templates` (`configs/templates/*.tmpl`). Before rendering a template, `internal/theme` checks `~/.config/kaiki/templates/<name>` and uses it verbatim when present, exposing `.Colors.*`, `.FGOn.*`, `.Accent1H/.Accent1S/.Accent1L`, `.ANSI`, `.Clock.*`, `.UI.*`, `.Fonts.*`, `.ThemeIDs`, metadata fields (`.ID`, `.Variant`, `.IconTheme`, `.Cursor`, `.CursorSize`, `.Wallpaper`), and helpers (`stripHash`, `rgbCSV`, `q`, `mixHex`, `xmlEsc`). Users can add extra apps without editing Go code via `~/.config/kaiki/targets.json` (`{"targets": [...]}` with `name`, `template`, `output`, optional `if_bin`, `if_path`, and argv `reload_cmd`), where `output` paths are validated against escaping `$HOME` or `$XDG_CONFIG_HOME` (including symlinks). Structured JSON/ZIP targets and live INI/JSON merges remain in Go so unknown user keys are never clobbered.
4. **Minimal schema and `extends`:** `label + bg0 + accent1` is enough. The variant (`dark`/`light`), surfaces (`bg1`, `bg2`, `border_in`), text (`fg0`, `fg1`, `muted`), the secondary accent (`accent2`, a `+41°` HLS shift), the contrasting `accent1_fg`, semantic colors, and the 16 ANSI colors are derived automatically. The `extends` chain is protected against cycles (`ErrCyclicInheritance`) and resets derived colors when the variant flips `dark ↔ light`.
5. **WCAG 2.1 thresholds (`Validate`):** `fg0/bg0 >= 4.5:1` (warning below `7.0:1`), `fg1/bg0 >= 4.5:1`, `accent1_fg/accent1 >= 4.5:1`, `accent1/bg0 >= 3.0:1`. `Apply` rejects an invalid theme before writing any file.
6. **Parallel targets with graceful skip:** all target adapters behind the internal `target` seam check `Available(env)`. Apps not installed on a clean Arch get status `skipped`, and so do targets that are off in `targets.json` (see [Optional app targets](#optional-app-targets)); the rest run in parallel goroutines with a deterministic `ApplyReport`.
7. **Toolkit invariants:**
   - **Fontconfig (`99-kaiki-theme.conf`):** renders `~/.config/fontconfig/conf.d/99-kaiki-theme.conf` mapping `sans-serif` / `system-ui` to `.Fonts.UI` (with `.Fonts.CJK` fallback) and `monospace` to `.Fonts.Mono` for Electron, Chromium, and desktop apps that do not expose their own font setting.
   - **GTK3/GTK4 live reload:** a wrapper `~/.local/share/themes/kaiki-<id>/gtk-3.0/gtk.css` + a **zero-byte** `~/.config/gtk-3.0/gtk.css` + switching `gsettings` (`gtk-theme`, `font-name`, `document-font-name`, `monospace-font-name`).
   - **Qt/KDE6:** `qt5ct.conf`, `qt6ct.conf`, `kdeglobals` (`AccentColor`, `LastUsedCustomAccentColor`, `font`, `fixed`), and `Kaiki.colors` without installing `plasma-integration`; shared `qt5ct.conf`, `qt6ct.conf`, and `kdeglobals` use non-destructive INI merging updating `[Appearance]`/`[Fonts]`/`[General]` while preserving unrelated sections and keys (ADR-0005), plus live-repainting open Dolphin windows and signaling `KGlobalSettings.notifyChange` (`0`, `1`, `4`) via `dbus-send`/`qdbus6`. Qt reads the `qt5ct` and `qt6ct` files only with `QT_QPA_PLATFORMTHEME=qt6ct` (both plugins answer to it); the default `hyprland.lua` sets it.
   - **Obsidian:** non-destructive merge of `appearance.json` (`theme`, `accentColor`, enabling `kaiki` while preserving custom keys/snippets).
   - **SwayNC & Rofi:** writes `theme.css`/`theme.rasi`, generates `swaync/style.css` / `rofi/config.rasi` when absent and never rewrites one that exists, and syncs `rofi/theme.rasi` on wallpaper changes for a theme without a sprite (`CycleWallpaper`/`SetWallpaper`). `theme.rasi` also sets rofi's own palette names (`foreground`, `background`, `separatorcolor`, `border-color`) from the theme, because rofi merges its built-in theme underneath and styles what `config.rasi` never names, such as the error dialog's text, through them.
   - **Hyprlock:** renders `~/.config/hypr/hyprlock.conf` (`hyprlock.conf.tmpl`) synced to palette colors, `UI` tokens, active wallpaper, and XKB `$LAYOUT`; updated on both theme switches and wallpaper changes (`CycleWallpaper`/`SetWallpaper`).
   - **Neovim:** renders `kaiki_palette.lua`, full `colors/kaiki.lua`, and LazyVim live-reload `lua/plugins/z_kaiki.lua` when `lua/plugins/` exists.
   - **Firefox (`pywalfox`):** writes `~/.cache/wal/colors.json` and runs `pywalfox <variant>` + `update`. Because Pywalfox assumes dark ink in `color0` to synthesize light-mode text (`color16 = color0 * 2.25`), `firefoxTarget` maps light themes' dark `fg0` into `color0` and `bg2` into `color7`, enforcing WCAG AA contrast across derived Pywalfox toolbar/tab slots in both `light` and `dark` variants.
   - **Telegram Desktop:** a `.tdesktop-theme` ZIP rendered from `telegram-colors.tmpl` (`#00000000` instead of `transparent`, explicit `historyUnreadBarBg`, and a 64×64 PNG `tiled.png`).
   - **Wallpaper copies:** `awww` unpacks and resizes the file at each change, so `kaikid` keeps copies at `~/.cache/kaiki/wallpapers/<width>x<height>/`, not compressed (PAM) and just large enough to cover the largest screen (`PrepareWallpapers`; `platform/imgscale`). It makes them in the background after its start, a theme switch, a wallpaper change or an import: first of the wallpaper in use, then of those other themes were left with, then of the rest of the theme, up to 512 MB. Copies whose wallpaper is gone or changed are dropped. Only `awww` is given the copy: the state, events and templates name the wallpaper itself. A wallpaper over 40 megapixels or in WebP has no copy.
8. **Fastfetch logo (`fastfetch`):** a theme names its own terminal icon, separate from the wallpapers: `"fastfetch": {"logo": "<name>.png", "width": 22, "tint": true}`. `logo` is a plain filename ending in lowercase `.png` (at most 4096×4096 when tinted), looked up in `~/.local/share/kaiki/logos/` first, so a user file replaces a built-in one of the same name, then in the logos built into the binary (`configs.Logos`, `configs/logos/*.png`). `width` is in terminal columns (default 22, at most 120). With `tint`, only the image's alpha is kept and painted in the theme's `accent1`, so one line mask follows palette edits and themes that extend a built-in one; without it the file is used as is. On `kaiki theme switch` the shell target writes the result to `~/.config/fastfetch/kaiki-logo.png` and points `config.jsonc` at it with the `kitty-direct` logo type, so the icon shows in kitty, the required terminal; other terminals need their own fastfetch logo settings. A child's `fastfetch` block replaces the parent's whole, so a colored sticker does not inherit `"tint": true`. A missing or unreadable logo never fails a switch: fastfetch falls back to its default logo in theme colors, the stale `kaiki-logo.png` is removed, and `kaiki theme validate` reports a warning. The same picture is the left half of the app launcher: the rofi target writes it to `~/.config/rofi/kaiki-sprite.png`, cut to what is visible and centered above the mode buttons, scaled only by whole factors so that pixel art stays sharp. A theme without a logo, or with one that cannot be read, has its wallpaper there.
9. **Portable theme bundles (`export` / `import`):** themes export into deterministic `.tar.gz` archives (`theme.json`, `wallpapers/`, `logos/`, `fonts/`, `cursors/`; a built-in logo is included too, and import leaves names that match a built-in logo to the binary instead of installing a user copy that would shadow it; imported logos must carry a PNG signature). Default exports bake resolved live state (`clock`, `anim`, `fonts` and `ui.json` overrides, and active wallpaper), while `--raw` preserves unmerged source `extends`. `import` stages into a temporary directory, blocks archive path/symlink escapes and invalid fonts/WCAG palettes before writing, checks ID collisions against built-in themes and `~/.config/kaiki/themes/` (the refusal names the id from `theme.json` and where the taken copy lives, since a bundle's file name need not match it; `--force` creates a backup; `--as=<new-id>` renames), records newly installed non-shared assets in `~/.local/share/kaiki/manifests/<id>.json`, and installs theme JSON, wallpapers, logos, user fonts (refreshing `fc-cache`), and cursors. `kaiki theme delete` (and `v1/theme.delete`) removes only unshared manifest-owned assets alongside generated `kaiki-<id>` GTK/Qt artifacts and per-theme entries in `state.json`, `fonts.json`, `ui.json`, `anim.json`, and `overlay.json`, preserving sibling themes cleanly. A user copy of a built-in theme (from `import --force`, or a file of that id) is deleted the same way: the copy and what its bundle brought go, wallpapers that were there before stay, and the built-in theme is in effect again, re-applied when it is the active one. A built-in theme without a user copy cannot be deleted. A cursor theme the bundle installed stays while another theme's `ui.json` entry selects it, and a font file stays while another theme's file or `fonts.json` entry names its family and no other installed file has it. Archives made by `git archive` and the source downloads of GitHub and GitLab import as they are. The fields `wallpaper_dir` and `emblem` and the bundle directory `emblems/`, which nothing ever showed, are ignored in older themes and bundles.
10. **Wallpaper packs and theme repositories:** a bundle with `pack.json` (`{"theme": "<id>", "default": "<file>"}`) instead of `theme.json` is a wallpaper pack. It adds its `wallpapers/` to an existing theme (`~/.local/share/kaiki/wallpapers/<id>/`) without writing a theme file, so a pack for a built-in theme never shadows it and the theme keeps receiving fixes. The theme's bundled wallpapers stay next to the added ones ([`assets.md`](assets.md)). `default`, when set, becomes the theme's selected wallpaper (applied live when the theme is active). A file already there under the same name with other content is the user's and is replaced only with `--force`; the same file again is skipped, so re-importing is safe. A `pack.json` with `version` or `modules` belongs to a config pack and is refused with a pointer to `kaiki pack apply` ([`deploy.md`](deploy.md), "Pack format"). `import` also takes a git URL (`https://`, `ssh://`, `git@`, `file://`): it makes a shallow clone with prompts off (`platform/gitrepo`, shared with `kaiki pack apply <git-url>`) and imports every bundle directory at its top level, themes before packs. A bundle that cannot be imported is reported and the others are still installed; the exit code is then 1. A theme bundle whose theme is installed already, unchanged, is no conflict: its wallpapers, logos, fonts and cursors are added and the theme file, the selected wallpaper and the user's font and look settings stay (`kept` in `--json`). A theme that differs still needs `--as` or `--force`. That is how art which cannot ship in this repository (see "Assets and licenses" in `CONTRIBUTING.md`) reaches users, the way HyDE keeps its theme galleries in their own repositories.
11. **User configs are kept (`platform/writeguard`, shared with `kaiki pack apply`):** targets write files they do not own outright (`~/.config/starship.toml`, `fastfetch/config.jsonc`, `hyprlock.conf`, GTK `settings.ini` and `gtk.css`, the zathura/swayimg/mpv configs and others) through one guard (`internal/platform/writeguard`, which `kaiki pack apply` uses too). It keeps a ledger of what it last wrote (`~/.local/state/kaiki/written.json`, path to SHA-256). Targets write in parallel; writes that overlap share one hold of the ledger's lock and one save of it, and a file that already holds the content is not written. Before replacing content it did not write, or that the user changed since, it copies that content to `<file>.kaiki-backup` (then `.kaiki-backup.1`, `.2`, …; the first copy, the user's original, is never overwritten) and lists the copy in the report (`Kept your previous … as …`). A file with KaikiDE's `Auto-generated by kaiki` header and no ledger entry predates the ledger and counts as KaikiDE's own. A target that merges into a file (`kdeglobals`, `qt5ct.conf`, `qt6ct.conf`), and the settings a switch brings in line (`anim.json`, `overlay.json`), go into the ledger too, but only while the file held nothing of the user's; rollback of a pack relies on it. Other files under KaikiDE's own directories (`~/.config/kaiki/`, `~/.local/state/kaiki/`, `~/.cache/kaiki/`, `~/.local/share/kaiki/`) are written directly. Several `kaiki` processes can write at once: each write holds a lock on the state directory from the look at the file until the ledger names the new content, so one process never takes another's output for the user's edit. A `state.json` that does not parse is kept the same way, as `state.json.kaiki-backup`, before a new one replaces it. This is what keeps the "safe to try" promise of [ADR-0008](adr/0008-de-inspired-by-hyde.md) through every theme switch, not only at install. A target that is a symbolic link stays one: `platform/atomicfile` writes the file it points to.

## Per-theme look (`ui.json`)

A theme sets its corner radius, border width, glow, notification card shape and launcher (`ui`) and its cursor (`cursor`, `cursor_size`). `~/.config/kaiki/ui.json` holds what you changed, per theme, and nothing else:

```json
{
  "themes": {
    "kage": { "radius": 8, "cursor": "Bibata-Modern-Ice", "cursor_size": 32 }
  }
}
```

- **Fields and ranges:** `radius` 0–48, `border_width` 0–8, `glow_intensity` 0–1, `layout` `glass` / `ledger` / `shrine` (the shape of a notification card in the `stacks` layout, see [`notifications.md`](notifications.md#layout); talismans ignore it), `cursor` (the name of a cursor theme in `~/.local/share/icons`, `~/.icons` or `/usr/share/icons`), `cursor_size` 16–128, `launcher` `rofi` / `eyes` (what the launcher key opens, see [`launcher.md`](launcher.md)). A field left out keeps the theme's own value.
- **Where it applies.** `theme.Load` puts the entry on top of the theme after the font override, so every consumer sees one resolved theme: the `hyprland`, `hyprlock`, `rofi` and `gtk` targets render the radius, the border and the cursor, and the shell's panels read them from `v1/theme.current`. A change to the active theme re-renders those four targets (Hyprland reloads and the live cursor is set); a change to another theme waits for the switch to it. Because the entry belongs to a theme, it survives switching away and back.
- **One owner for window geometry.** The generated `~/.config/hypr/theme.lua` returns the theme's table and also sets `general.border_size` and `decoration.rounding` itself, so a `hyprland.lua` that only loads the file follows the theme and `ui.json`. `animations.lua` sets neither (it loads later and would win); it keeps only `rounding_power`, the curve of the corner, which is a constant of the look and not a size. An `hl.config` of your own that comes after `theme.lua` still overrides both, so a hard-coded `border_size` or `rounding` in your `hyprland.lua` makes the Desktop section's radius and border stop at the panels.
- **The shell frames its own window.** The panel window (title `KaikiDE · …`) draws its card with the theme's radius and border in QML. The `float-kaiki-shell` rule in `theme.lua` therefore gives it `rounding = 0`, `border_size = 0`, `no_shadow` and `no_blur`: Hyprland's frame has another corner curve (`rounding_power`) than Qt's circular one and showed through at the corners, and its shadow and blur fill the square window, not the rounded card. Layer-shell panels (apps hub, notifications, OSD) were never framed by Hyprland.
- **Who writes it.** The settings hub's Desktop section, `kaiki theme ui set|reset` and `v1/theme.ui_set` ([`protocol.md`](protocol.md#settings-writes-are-patches)); all three send only the fields that change. A value set back to the theme's own is removed from the file, so the field follows the theme again, and a theme with nothing left has no entry.
- **One lock for every writer.** kaikid, `kaiki theme ui` run without it, a theme delete and an import each read the file, change one entry and write it whole, so they take the same lock (on `~/.config/kaiki/`, as for `notifications.json`) and no entry is lost when two of them meet.
- **Hand edits.** The file is read on every use; kaikid keeps no copy. An edit shows the next time the hub opens or `kaiki theme ui` runs, and reaches the targets with the next theme switch or `kaiki theme ui set`.
- **A broken file is an error, never overwritten.** If `ui.json` does not parse or holds a value out of range, themes fall back to their own look, `kaiki theme ui` and the hub show the reason, and every write fails with an error naming the file until it is fixed. A cursor theme that is not installed is not an error in the file (it may have come from another machine); `kaiki theme ui set --cursor=` refuses one.
- **Delete, import, export, packs.** `kaiki theme delete` drops the theme's entry (and the cached previews of a cursor theme it removes); importing a bundle over an existing id drops it too, since the bundle brings its own look; a default export bakes the look in effect into the bundle's `theme.json`. `kaiki pack` carries the file as `wm/ui.json` ([`deploy.md`](deploy.md)).

```sh
kaiki theme [--json] ui [status] [--theme=<id>]
kaiki theme [--json] ui set [--theme=<id>] [--radius=<0-48>] [--border-width=<0-8>] [--glow=<0-1>] [--layout=glass|ledger|shrine] [--cursor=<name>] [--cursor-size=<16-128>]
kaiki theme [--json] ui reset [--theme=<id>] [field...]   # no field: the whole theme
```

### Cursor previews

The settings hub shows each cursor theme by its own cursors, and Qt cannot load a cursor file. kaikid renders them (`v1/theme.cursors`, [`protocol.md`](protocol.md#cursor-previews)):

- **What is listed.** The installed cursor themes, the same names and order as `cursors` of `v1/theme.ui_status`: a directory of `~/.local/share/icons`, `~/.icons` or `/usr/share/icons` that has a `cursors/` directory.
- **Shapes.** `arrow` (`left_ptr`, else `default`, `arrow`), `pointer` (`pointer`, `hand2`, `hand1`, `pointing_hand`), `text` (`text`, `xterm`, `ibeam`) and `wait` (`wait`, `watch`). A shape the theme has under none of these names is looked for in the themes its `index.theme` inherits; a shape found nowhere is left out, and a theme with none is listed without pictures.
- **Rendering.** `internal/platform/xcursor` reads the table of contents of the file and the one image nearest the nominal size 48 (the first frame of an animated cursor), never the whole file. The empty part of the canvas is cut off and the rest is written as a PNG.
- **Cache.** `~/.cache/kaiki/cursor-previews/<theme>/<shape>-<key>.png`. The key is made from the cursor file's path, modification time and size, so a PNG is rendered once and an updated theme gets new files under new names (a viewer that caches by path shows the new image). Each listing removes the PNGs it did not account for: those of a changed file and of a theme no longer installed.
- **A cursor theme is a download.** A file that is not an Xcursor file, is cut short or declares an image larger than 1024 px is skipped; a link is followed only while it stays inside the theme's directory, so a theme cannot make kaikid read a file elsewhere and publish it as an image.

## Optional app targets

Five built-in targets are off until you switch them on, because they go beyond KaikiDE's own configs:

- **`obsidian`** writes `snippets/kaiki.css` and edits `appearance.json` (theme, accent, enabled snippets) in every vault listed in `~/.config/obsidian/obsidian.json`.
- **`telegram`** writes `~/.cache/kaiki/telegram/kaiki.tdesktop-theme`, which you then open in Telegram Desktop to apply.
- **`chromium`** writes an unpacked theme extension to `~/.cache/kaiki/chromium-theme/`, which you then load from `chrome://extensions`.
- **`learnharness`** writes the plugin `kaiki-font` into `~/.config/LearnHarness/data/plugins/` ([below](#fonts-in-other-apps)).
- **`telegram-restart`** restarts a running Telegram Desktop when the theme's font changes ([below](#fonts-in-other-apps)).

Switch them on in `~/.config/kaiki/targets.json`, under `builtin`:

```json
{
  "builtin": { "obsidian": true, "telegram": true, "chromium": true }
}
```

[`examples/targets.json`](examples/targets.json) is a complete file with these switches, one program under `font_apps` and one declared target; it needs your own `~/.config/kaiki/templates/btop.theme.tmpl`.

- **Every built-in target has a switch.** All but the five above are on by default; `"waybar": false` (or any other name from the diagram above) makes KaikiDE leave that app alone.
- **A target that is off writes nothing.** `kaiki theme switch` lists it as `[skipped] obsidian (off in targets.json)`; the JSON report carries `"detail": "off in targets.json"`. A font change (`kaiki theme fonts set`) skips it too. Files written while it was on are left as they are.
- **Switching a target on does not install the app.** A target whose app is missing is still skipped.
- **A name `builtin` does not know is an error.** The switch reports a failed `targets.json` entry naming it, and the rest of the file still applies. A file that does not parse fails the same way and leaves every switch at its default.
- **Packs can carry the file.** `targets.json` travels in a config pack as `apps/targets.json`, and the plan of `kaiki pack apply` lists the output and the command of every target in it, and every built-in target it switches on or off for you, and every program under `font_apps` ([`deploy.md`](deploy.md)).

## Fonts in other apps

GTK and Qt apps get the theme's fonts from their toolkit, and any app that asks for `sans-serif`, `system-ui` or `monospace` gets them from fontconfig. An app that names a font (`Segoe UI`, `Roboto`, `Consolas`) must be named. Do it in the settings hub, **Fonts → Other apps** (`kaiki ui settings fonts`), which lists the open programs to pick from, or in `~/.config/kaiki/targets.json`:

```json
{
  "font_apps": [
    { "program": "Pritunl" },
    { "program": "SomeApp", "ui": ["Its Own Sans"], "mono": ["Its Own Mono"] }
  ]
}
```

- **What it does.** `fontconfig/conf.d/98-kaiki-apps.conf` gives these programs the theme's fonts in place of the commonly named ones and of those in `ui` and `mono`. The file is rewritten at every theme switch and font change; a program taken off the list loses its rule.
- **`program` is the file name of the running executable**, in its exact case: `readlink /proc/<pid>/exe` shows it. Apps that run on the system's Electron all share the name `electron`.
- **Restart the app** to see a new font: programs read fontconfig when they start.
- **It cannot reach a font the app brings with it.** Such an app needs support of its own, as LearnHarness has.
- **Leave out PDF viewers, office suites and browsers.** Their documents and pages name fonts too and would be shown with the wrong ones.

**LearnHarness** brings its own fonts. Switch it on in the hub, or set `"learnharness": true` under `builtin` and switch the theme once. Then open **Settings → Community plugins** in LearnHarness, leave its restricted mode if it is on (that allows every community plugin you enable), refresh the list and enable **Kaiki font**. From then on a new font shows as soon as its window gets the focus.

**Telegram** reads its font only when it starts, and only with the system font chosen in its settings. With `"telegram-restart": true` KaikiDE quits a running Telegram and starts it again (its window on the workspace it had, or in the tray if it had none) when the theme's text font changes, and once after you set the switch. A call or an upload in progress is cut off, which is why it is off by default. A Telegram that is not running stays closed.

## Commands

```sh
kaiki theme [--json] list
kaiki theme [--json] current
kaiki theme [--json] validate [theme-id]
kaiki theme [--json] switch [--dry-run] [--no-notify] [theme-id|next|prev]
kaiki theme [--json] wallpaper [next|prev] [--no-notify]
kaiki theme [--json] fonts list                            # the installed families, your font files among them
kaiki theme [--json] fonts set [--theme=<id>] [--ui=<family>] [--mono=<family>] [--cjk=<family>] [--size=<n>] [--reset]
kaiki theme [--json] fonts import <font-file> [font-file...] # copies them to your fonts
kaiki theme [--json] fonts delete <filename>               # only a file imported this way
kaiki theme [--json] ui <status|set|reset> [args...]
kaiki theme [--json] export [theme-id] [out.tar.gz] [--raw]
kaiki theme [--json] import <archive|dir|git-url> [--force|--keep] [--as=<new-id>] [--dry-run]
kaiki theme [--json] delete <theme-id> [--dry-run] [--yes] [--no-backup] [--keep-wallpapers]
kaiki diag [--json] validate
```

- **`wallpaper`**, like `switch`, goes through `kaikid` when it runs: the change waits for a running switch and the panels hear of it. Without the daemon the command does the work itself.
- **`fonts set` and `ui set`** save first and update the apps' configs after. When one of those fails, or `targets.json` has a mistake, the command exits with 1 and says `saved, but an app's config was not updated`, naming the target.
- **Open kitty windows** change colors through their control sockets: `$XDG_RUNTIME_DIR/kitty-kaiki*`, which the starter `kitty.conf` opens, and `/tmp/kitty-kaiki*`, which an older one does. Only sockets owned by you are used.

## Themes that moved out

`configs/moved/` holds the definitions and logos of `yomi` and `shiro`, which were built in up to 0.4. They are not listed as themes. When one is in use and not installed (it is the active theme, the `default_theme`, or a user's theme extends it), it loads as before, and `kaikid` at its start or the next theme switch writes it to `~/.config/kaiki/themes/` with its logo. From then on it is an ordinary user theme. No network is needed.

Its packaged wallpapers are gone after the upgrade. When the chosen one is, `kaikid` looks for the same file among the theme's own wallpapers and records it. Otherwise it shows another one of the theme's, or `kage`'s, without recording that as a choice, and says once how to get them: `kaiki theme import https://github.com/LapisuZXC/kaiki-theme-base --keep`. That import adds the wallpapers and shows the chosen one. `--keep` leaves a theme you have edited as it is and adds only the wallpapers to it; without it, the import of an edited theme is refused. A copy that still equals the definition of an earlier release (`configs/moved/former/`) is not an edited one: the import replaces the definition, keeps your settings for the theme and its wallpaper, and reports `updated`.

If the copy cannot be written, for example because the themes directory is read-only, a theme switch goes on and reports a warning. The old theme then needs the import.

`kaiki theme delete` shows what it would remove and asks; `--yes` skips the question and is required without a terminal, `--dry-run` only shows. It first copies the theme file, its wallpapers with any folders you made among them, and the logos, emblems, fonts and cursor themes it removes to `~/.local/share/kaiki/backups/themes/`, unless you pass `--no-backup`. A link among the wallpapers or cursors is copied as a link.

`kaiki theme delete` refuses a moved theme while it is the `default_theme` or another theme extends it, because it would come back. A switch to a moved theme that is not installed fails with the import command in the message.

In the theme panel `yomi` and `shiro` have no delete button, as `kage` has none, also when you have edited them (`base` in `v1/theme.list`). `kaiki theme delete` removes them.
