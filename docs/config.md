# Configuration reference

Every setting KaikiDE reads, file by file: the key, its values, its default, and what sets it. The feature pages explain behavior and link here for the keys. `internal/app/config_docs_test.go` walks the JSON tags of the config structs and fails `make check` when a key is missing from its section below, so this page cannot fall behind the code.

All paths are under `$XDG_CONFIG_HOME` (`~/.config`). A file that is missing means "defaults"; KaikiDE creates one only when you change something.

## Layers

An effective value comes from one of these layers. A later one wins over an earlier one. The names are the same in `kaiki config explain`, in the `sources` of the status RPCs and in the settings hub.

| Layer | Meaning | Example |
|---|---|---|
| `default` | built into the binary | `sounds.json` `volume` is 60 |
| `theme` | the active theme's file, or the nearest theme it `extends` that sets the field | `clock.style` from `kage` |
| `user` | a global key in a `~/.config/kaiki/<file>.json` | `sounds.json` `volume` |
| `user-theme` | a `themes.<id>` entry in the same file, used while that theme is active | `fonts.json` `themes.kage.ui` |
| `local` | `~/.config/kaiki/local.json`: this machine only, never in a config pack | `sounds.events.<id>.file` |
| `template` | a file in `~/.config/kaiki/templates/` that replaces a built-in template | `hyprlock.conf.tmpl` |

Three rules follow from how the files are written:

- **Keys KaikiDE does not know are kept** when it writes a settings file, so one that a newer version wrote survives a downgrade. `plugins.json` is the exception: it is refused with such a key, and so never written.
- **A theme switch writes the theme's look into `anim.json` and `overlay.json`.** The global keys there hold the look in force, so a key being present does not make it yours. A global key counts as `user` only when its value differs from what the theme and the defaults give.
- **A change made in the hub or with `kaiki anim set`, `kaiki overlay clock` or `kaiki theme fonts set` is saved for the active theme** (`themes.<id>`, layer `user-theme`). In `anim.json` and `overlay.json` the entry holds the whole look, so here too the value decides: a field reads `user-theme` only when it differs from what the theme and the defaults give, and the fields you did not change keep reading `theme` or `default`. Theme Default (`R` in the hub) removes the entry.

## `kaiki config explain`

```sh
kaiki config explain                    # every setting: field, value, layer, file
kaiki config explain anim               # one domain: anim, overlay, fonts, ui, desktop, sound, notify
kaiki config explain overlay.clock.style
kaiki config explain --json sound.events.device-added
```

```text
anim.speed            smooth     theme       built-in theme kage
fonts.ui              Inter      user-theme  ~/.config/kaiki/fonts.json (themes.kage)
overlay.clock.enabled false      user        ~/.config/kaiki/overlay.json
sound.volume          60         default     -
```

The last column is what to edit to change the value: a file, `built-in theme <id>` for a theme that ships in the binary (copy it to `~/.config/kaiki/themes/` under a new id with `extends`, or override the field in the settings file), or `-` for a built-in default. A user theme file with the id of a built-in theme is marked "replaces the built-in theme": the built-in one is then not read at all.

`--json` prints a list of `{"field", "value", "layer", "file", "theme", "shadows_builtin"}`; `file` is absolute, and absent for `default` and for a built-in theme.

With kaikid running the command reads `sources` from the status RPCs (`v1/anim.status`, `v1/overlay.status`, `v1/theme.fonts_list`, `v1/theme.ui_status`, `v1/desktop.status`, `v1/sound.status`, `v1/notify.settings`; see [`protocol.md`](protocol.md#where-a-value-comes-from)); without it, it runs the same code on the files. A file that does not parse is reported and the other domains are still printed; the exit status is then 1.

The domain fills `sources` in the code that merges its layers (`internal/origin` holds the layer names and the comparison `anim.json` and `overlay.json` share). To add a settings file: return `sources` from its status, and add one entry to `explainDomains()` in `internal/app/config_explain.go`.

## Files you can edit

```sh
kaiki config files                            # every file you may edit, by group, with its state
kaiki config files --json
kaiki config edit hypr/user.lua               # open a listed file in your editor
kaiki config edit --override waybar.css.tmpl  # make your own copy of a built-in template, then open it
kaiki config edit --dry-run fonts.json        # print the command instead of running it
```

```text
KaikiDE settings
  anim.json    yours    ~/.config/kaiki/anim.json    Window animations: engine, style, intensity, speed
  fonts.json   broken   ~/.config/kaiki/fonts.json   Font choices per theme
      error: unexpected end of JSON input
  overlay.json missing  ~/.config/kaiki/overlay.json The desktop clock: shown or hidden, style, position, size
```

The first column is the file's id, the name `edit` takes. The groups are KaikiDE settings, Themes (your `themes/*.json`), Templates, Hyprland, Waybar, Idle and lock, Editor, and Generated.

| State | Means |
|---|---|
| `missing` | the file is not there, so the defaults apply |
| `yours` | your file, and it parses |
| `broken` | the file is there but does not parse, or holds a value KaikiDE refuses; the error is on the next line |
| `generated` | KaikiDE rewrites the file, so an edit does not last; the `instead:` line names what to change |
| `built-in`, `overridden` | a template: the one in the binary is used, or your copy in `~/.config/kaiki/templates/` replaced it |

- **`hypr/hypridle.conf`** is `generated` while it keeps its first line, `# Auto-generated by kaiki deploy`: KaikiDE renders it from the idle times in `desktop.json`. It is `yours` once you delete that line: from then on `kaiki deploy apply` and the idle settings leave the file alone.
- **`environment.d/50-kaiki-editor.conf`** follows the same rule: `generated` while it keeps that first line, with `EDITOR=nvim` and `VISUAL=nvim` for the session, and `yours` once you delete the line ([`deploy.md`](deploy.md#the-editor)).
- **A user theme with the id of a built-in theme** is marked "replaces the built-in theme": the built-in one is not read at all.
- **`edit` takes an id from the list and nothing else.** A path, or a name that is not listed, is refused with exit status 2. A file that is `missing` is not created (exit status 1): the defaults keep applying until you make the file yourself. `--override` accepts only the name of a built-in template, copies it to `~/.config/kaiki/templates/` unless your copy is already there, and never overwrites.
- **What opens the file.** The editor is `$VISUAL`, else `$EDITOR`, else `nvim`: Neovim is KaikiDE's editor ([ADR-0011](adr/0011-neovim-is-the-editor.md)). In a terminal it runs right there. From a keybind or the settings hub the file opens in a window: kaikid starts the editor in `kitty`. `xdg-open` is the last resort, used only when no editor is installed or there is no `kitty`; it picks a program by file type, which need not be an editor. The editor's value is split on spaces (`code --wait` works) and started directly, never through a shell, so quotes in it are not understood; an editor that is not installed is skipped. kaikid reads `$VISUAL` and `$EDITOR` from its own environment, the systemd user session's, not your shell's. `kaiki deploy apply` sets both to `nvim` there, in `~/.config/environment.d/50-kaiki-editor.conf`; for the hub to use another editor, set both in that directory ([`deploy.md`](deploy.md#the-editor)).
- **The same list in the hub.** The Files section of the settings hub ([`settings-hub.md`](settings-hub.md)) shows it, with each file's `label` first and the state in words, and opens a file on a click or `Enter`. Over `kaiki.sock` it is `v1/config.files` and `v1/config.open` ([`protocol.md`](protocol.md#the-files-a-user-may-edit)).
- **Adding a file to the list** is one line in `internal/layout/files.go`; a settings file whose values need more than a syntax check also gets an entry in `configFileChecks()` (`internal/app/config_files.go`).

## `anim.json`

Window animations ([`anim.md`](anim.md)). Set by the hub's Animations section and `kaiki anim set`; kaikid applies a change at once.

| Key | Values | Default | Set by |
|---|---|---|---|
| `engine` | `auto`, `hyprimate`, `native` | `auto` | hub, `--engine` |
| `window_style` | `cloth`, `liquid`, `paper`, `bubble`, `smoke`, `swarm`, `construction`, `burn`, `gaze` | `cloth`; the theme's `anim.window_style` | hub, `--style` |
| `intensity` | `full`, `reduced`, `minimal` | `full` | hub, `--intensity` |
| `speed` | `fast`, `normal`, `smooth` | `normal` | hub, `--speed` |
| `drag_enabled` | `true`, `false` | `true` | hub, `--drag` |
| `native_wobble` | `true`, `false` | `true` | the file only; used by the native engine |
| `border_shimmer` | `true`, `false` | `false`; it redraws the screen all the time | hub |
| `blur_enabled` | `true`, `false` | `true` | hub, `--blur` |
| `themes` | by theme id, an object with the keys above | none | saved by every change, removed by **Theme default** |

`engine` stays as it is across theme switches unless the theme sets one; the other keys are reset to the theme's look, or to the look saved under `themes.<id>`.

## `overlay.json`

The desktop clock ([`overlay.md`](overlay.md)). Set by the hub's Clock section, `kaiki overlay clock` and `kaiki overlay toggle clock`.

| Key | Values | Default | Set by |
|---|---|---|---|
| `clock` | the four keys below | | |
| `enabled` | `true`, `false` | `true` | hub, `--enabled`, `toggle clock`; one switch for all themes |
| `style` | `stacked`, `outline`, `editorial`, `cyber`, `analog`, `japanese` | `stacked`; the theme's `clock.style` | hub, `--style` |
| `position` | `top-left`, `top-center`, `top-right`, `center`, `bottom-left`, `bottom-right` | `top-right`; the theme's `clock.position` | hub, `--position` |
| `size` | `S`, `M`, `L` | `M`; the theme's `clock.size` | hub, `--size` |
| `themes` | by theme id, an object with `style`, `position` and `size` | none | saved when the look changes, removed by **Theme default** |

Without the file the clock wears the active theme's look. `explain` shows these as `overlay.clock.<key>`.

## `fonts.json`

Font choices per theme ([`theme.md`](theme.md)). Set by the hub's Fonts section and `kaiki theme fonts set`. There are no global keys: a font is the theme's until you override it for that theme.

| Key | Values | Default | Set by |
|---|---|---|---|
| `themes` | by theme id, an object with the keys below | none | |
| `ui` | an installed font family | the theme's `fonts.ui`, else `JetBrainsMono Nerd Font` | hub, `--ui` |
| `mono` | an installed monospace family | the theme's `fonts.mono`, else `JetBrainsMono Nerd Font` | hub, `--mono` |
| `cjk` | an installed CJK family | the theme's `fonts.cjk`, else `Noto Sans CJK JP` | hub, `--cjk` |
| `size` | `6` to `32`; for apps, not the Quickshell panels | the theme's `fonts.size`, else `10` | hub, `--size` |
| `fallback` | a list of families tried after `ui` | the theme's `fonts.fallback`, else none | the file only |
| `packages` | read in a theme file only (the Arch packages that carry its fonts); ignored here | | |

## `ui.json`

The look per theme ([`theme.md`](theme.md#per-theme-look-uijson)): corners, borders, glow, the notification card shape, cursor and launcher. Set by the hub's Desktop section (the card shape: by its Notifications section) and `kaiki theme ui set`; a change to the active theme reaches Hyprland, hyprlock, rofi, GTK and the panels at once. There are no global keys, and the file holds only what differs from the theme.

| Key | Values | Default | Set by |
|---|---|---|---|
| `themes` | by theme id, an object with the keys below | none | removed by `kaiki theme ui reset`; the hub's **Theme default** buttons reset the fields of their own group |
| `radius` | `0` to `48`: the corner radius, in px | the theme's `ui.radius`, else `12` | hub, `--radius` |
| `border_width` | `0` to `8`, in px | the theme's `ui.border_width`, else `1` | hub, `--border-width` |
| `glow_intensity` | `0` to `1` | the theme's `ui.glow_intensity`, else `0.16` (`0` for a light theme) | hub, `--glow` |
| `layout` | `glass`, `ledger`, `shrine`: the shape of a notification card in the `stacks` layout ([`notifications.md`](notifications.md#layout)); talismans ignore it | the theme's `ui.layout`, else `glass` (`ledger` for a light theme) | hub, `--layout` |
| `cursor` | an installed cursor theme | the theme's `cursor`, else `Bibata-Modern-Classic` | hub, `--cursor` |
| `cursor_size` | `16` to `128` | the theme's `cursor_size`, else `24` | hub, `--cursor-size` |
| `launcher` | `rofi`, `eyes`: what the bar button and `SUPER + A` open ([`launcher.md`](launcher.md)) | the theme's `ui.launcher`, else `rofi` | hub, `--launcher` |

`explain` shows these as `ui.<key>`. A file that does not parse, or holds a value out of range, is not in effect at all: every theme wears its own look until it is fixed, and nothing overwrites it.

## `desktop.json`

Settings of the desktop that belong to no theme ([`desktop.md`](desktop.md)). Set by the hub's Desktop section and `kaiki desktop set`. The file holds only what differs from the defaults, and the style whenever you chose one.

| Key | Values | Default | Set by |
|---|---|---|---|
| `style` | `kaiki`, `plain`: the look of the whole shell ([`desktop.md`](desktop.md#style)) | the style of the notification `layout` you chose, else `kaiki` | hub, `--style` |
| `idle` | an object with `lock`, `dpms` and `suspend` | | |
| `idle.lock` | `30` to `86400` seconds, or `0` for never: idle time before the session locks | `300` | hub, `--idle-lock` |
| `idle.dpms` | as `idle.lock`: before the screens switch off | `330` | hub, `--idle-dpms` |
| `idle.suspend` | as `idle.lock`: before the machine suspends | `900` | hub, `--idle-suspend` |
| `osd` | an object with `volume_step`, `brightness_step`, `timeout_ms` and `show` | | |
| `osd.volume_step` | `1` to `50`: percent per press of a volume key | `5` | hub, `--osd-volume-step` |
| `osd.brightness_step` | `1` to `50`: percent per press of a brightness key | `10` | hub, `--osd-brightness-step` |
| `osd.timeout_ms` | `300` to `10000`: how long the on-screen display stays, in ms | `1500` | hub, `--osd-timeout` |
| `osd.show` | `true` or `false`: whether a volume or brightness key shows the level on screen | `true` | hub, `--osd-show` |

`explain` shows these as `desktop.<key>`. While a fullscreen window is in view none of them runs out (a window rule in the generated Hyprland file). The idle times reach hypridle through `hypr/hypridle.conf`, which KaikiDE renders from them. While a `hypridle.conf` or a `templates/hypridle.conf.tmpl` of your own decides the times, `explain` lists no `desktop.idle.*` row: the value in this file is then not the one in force.

## `sounds.json`

Event sounds ([`sound.md`](sound.md)). Set by `kaiki sound` and the settings hub; kaikid follows the file.

| Key | Values | Default | Set by |
|---|---|---|---|
| `enabled` | `true`, `false`: the master switch | `true` | hub, `kaiki sound on`, `off` |
| `theme` | an installed freedesktop sound theme | `kaiki-shrine` | hub, `kaiki sound theme <name>` |
| `volume` | `0` to `100` | `60` | hub, `kaiki sound volume <n>` |
| `events` | by event id, an object with `enabled` and `file` | none | |
| `events.<id>.enabled` | `true`, `false` | per event, listed by `kaiki sound status` | hub, `kaiki sound event <id> on`, `off` |
| `events.<id>.file` | an absolute or `~/` path ending in `.oga`, `.ogg`, `.wav` or `.flac` | the sound theme's file | `kaiki sound event <id> file <path>` |

A value equal to the default reads as `default` in `explain` even when the file spells it out, because the file is written whole.

## `local.json`

Settings of this machine only: config packs never export or overwrite the file, and KaikiDE keeps every key it does not know when it writes there.

| Key | Values | Default | Set by |
|---|---|---|---|
| `sounds.events.<id>.file` | as `events.<id>.file` in `sounds.json`; wins over it | none | `kaiki sound event <id> file <path> --local` |

## `theme.json`

| Key | Values | Default | Set by |
|---|---|---|---|
| `default_theme` | a theme id: the theme a machine starts with before any switch | the first theme in the list (`kage`) | the file only; a config pack may carry it |

The active theme is state (`~/.local/state/kaiki/state.json`), not a setting; `kaiki theme switch` changes it.

## `notifications.json`

Notifications ([`notifications.md`](notifications.md)). Set by the hub's Notifications section and `kaiki notify`; kaikid and the shell follow the file.

| Key | Values | Default | Set by |
|---|---|---|---|
| `layout` | `talismans`, `stacks`; without the key it follows the `style` in `desktop.json` | `talismans` with the style `kaiki`, `stacks` with `plain` | hub, `kaiki notify layout`, `kaiki notify settings --layout` |
| `history` | `true`, `false`: keep the history on disk | `true` | hub, `--history` |
| `popup` | an object with `low_ms`, `normal_ms`, `max` and `fullscreen` | | |
| `popup.low_ms` | `1000` to `60000`: how long a low popup stays, in ms | `4000` | hub, `--popup-low` |
| `popup.normal_ms` | `1000` to `60000`: how long a normal popup stays, in ms | `7000` | hub, `--popup-normal` |
| `popup.max` | `1` to `6`: how many popups show at once | `4` | hub, `--popup-max` |
| `popup.fullscreen` | `true` or `false`: show popups over a fullscreen window | `false` | hub, `--popup-fullscreen` |
| `rules` | by app, an object with `mute`, `popup` and `sound` | none | `kaiki notify rule`, the hub's Rules tab |
| `rules.<app>.mute` | `true`, `false` | `false` | `kaiki notify rule <app> mute`, `unmute` |
| `rules.<app>.popup` | `true`, `false` | `true` | `kaiki notify rule <app> popup on`, `off` |
| `rules.<app>.sound` | a sound name, an absolute path, or `silent` | the urgency's sound | `kaiki notify rule <app> sound <name>` |

`explain` shows the settings as `notify.<key>`, not the rules. A value equal to the default reads as `default` even when the file spells it out. Do Not Disturb is state (`~/.local/state/kaiki/dnd.json`), not a setting.

## `calendar.json`

| Key | Values | Default | Set by |
|---|---|---|---|
| `source` | `local`, `obsidian` | `local` | the calendar panel's "Vault:" row, `kaiki calendar set-vault` ([`calendar.md`](calendar.md)) |
| `reminder_lead_min` | `0` to `120`: how many minutes before an event its early reminder comes; `0` switches it off | `10` | hub, `kaiki calendar settings --reminder-lead` |

## `lang.json`

| Key | Values | Default | Set by |
|---|---|---|---|
| `order` | a list of language ids as `kaiki lang list` shows them, such as `xkb:ru` or `im:mozc` | Hyprland's layouts, then the input method's engines | `kaiki lang order` ([`lang.md`](lang.md)) |

## `launcher.json`

What the eye launcher shows ([`launcher.md`](launcher.md)). Edited by hand, and read each time the launcher opens; the ids are those of `kaiki launcher list`.

| Key | Values | Default | Set by |
|---|---|---|---|
| `first` | a list of application ids, in the order they take the first places; the first one is the centre | `[]`: by kind, then by name | the file |
| `hidden` | a list of application ids that are not shown | `[]` | the file |
| `marks` | an application id with the name of a mark, or with eleven rows of eleven `.` and `#` | a mark of the application's own, else of its category | the file |
| `lines` | the lines under the eyes: a list of `{weight, lines}` | the built-in ones | the file |
| `weight` | how often a branch of `lines` is drawn, beside the others | `1` | the file |

A file that does not parse, or names a mark there is not, is not in effect at all; the launcher then opens with its defaults and says so.

## `features.json`

| Key | Values | Default | Set by |
|---|---|---|---|
| `disabled` | a list of built-in parts: `calendar`, `clipboard`, `apps-hub`, `notifications` | `[]` | `kaiki feature on\|off <part>` |

Only what is off is listed, so a part that is new in a later version starts on. Names and keys KaikiDE does not know are kept. kaikid follows the file; while it does not parse, the last choice that could be read stays in force (kept in `~/.local/state/kaiki/features.json`), over a restart too, and `kaiki feature list` says why.

## `plugins.json` and `plugin-settings/`

`plugins.json` lists the plugins that are off (`kaiki plugin enable|disable <name>`), and `plugin-settings/<name>.json` holds what you changed in the settings of one plugin (`kaiki plugin set|reset <name>`). The settings hub writes both, under **Parts**. See [`plugins.md`](plugins.md#settings).

## `targets.json`

Which apps a theme switch writes to ([`theme.md`](theme.md#optional-app-targets)). Edited by hand, but for `font_apps` and the switches `learnharness` and `telegram-restart`, which the settings hub sets too; [`examples/targets.json`](examples/targets.json) is a complete file.

| Key | Values | Default |
|---|---|---|
| `builtin` | by target name, `true` or `false` | every target on, but `obsidian`, `telegram`, `telegram-restart`, `chromium` and `learnharness` |
| `targets` | a list of your own targets, each with the keys below | none |
| `name` | the target's name in the switch report | required |
| `template` | a file in `~/.config/kaiki/templates/` | required |
| `output` | where the result goes, under `$HOME` or `$XDG_CONFIG_HOME` | required |
| `if_bin` | apply only when this program is installed | always |
| `if_path` | apply only when this path exists | always |
| `reload_cmd` | a command to run after writing, as a list of arguments; stopped after 30 seconds | none |
| `font_apps` | a list of programs that get the theme's fonts ([`theme.md`](theme.md#fonts-in-other-apps)), each with the keys below | none |
| `program` | the file name of the program's real executable, in its exact case | required |
| `ui`, `mono` | names of further fonts the program asks for, to be replaced by the theme's text or monospace font | the common ones only |

## `pkg_user.lst`

Arch package names, one per line; `#` starts a comment. `scripts/install.sh` installs them after the base set (with no list given it reads this file), and a config pack merges its own list into this file ([`deploy.md`](deploy.md)).

## `pkg_aur.lst`

AUR package names, with the same line rules. A version 2 config pack merges its `packages/pkg_aur.lst` into this file, and `scripts/install.sh` installs the names with `paru` or `yay` next to `pkg_user.lst` (`--skip-aur` leaves them out). KaikiDE itself never installs a package.

## `themes/<id>.json`

Your own themes ([`theme.md`](theme.md)). `label`, `colors.bg0` and `colors.accent1` are enough; everything else is derived or has a default. A file with the id of a built-in theme replaces it. Created by hand or by `kaiki theme import`.

| Key | Values | Default |
|---|---|---|
| `id` | ignored: the file name is the id | |
| `extends` | the id of a theme to inherit from | none |
| `order` | a number; themes are listed in this order | `100` |
| `short`, `label` | names for the bar and the lists | from the id |
| `variant` | `dark`, `light` | from `colors.bg0` |
| `icon_glyph` | one Nerd Font glyph | `󰏘` |
| `default_wallpaper` | the file in `~/.local/share/kaiki/wallpapers/<id>/` the theme starts with | the first by name |
| `cursor`, `cursor_size` | an installed cursor theme and its size | `Bibata-Modern-Classic`, `24` |
| `icon_themes` | icon themes, the first installed one wins | `Papirus-Dark` or `Papirus-Light`, then `Adwaita` |
| `colors` | `#rrggbb` by name: `bg0`, `bg1`, `bg2`, `border_in`, `fg0`, `fg1`, `muted`, `accent1`, `accent2`, `accent1_fg`, `ok`, `warn`, `err`, `info`, `purple` | all but `bg0` and `accent1` are derived |
| `ansi` | 16 terminal colors | derived |
| `clock` | `style`, `position`, `size` as in `overlay.json`, and `font` | `editorial`, `top-center`, `M` |
| `ui` | `radius` (0 to 48), `border_width` (0 to 8), `glow_intensity` (0 to 1), `layout` (`glass`, `ledger`, `shrine`), `launcher` (`rofi`, `eyes`) | `12`, `1`, `0.16`, `glass` and `rofi`; `0` and `ledger` for a light theme |
| `anim` | `engine`, `window_style`, `intensity`, `speed`, `drag_enabled`, `border_shimmer`, `blur_enabled` as in `anim.json` | none: `anim.json`'s defaults |
| `fonts` | `ui`, `mono`, `cjk`, `size`, `fallback`, `packages` as in `fonts.json` | see `fonts.json` |
| `fastfetch` | `logo` (a `.png` name), `width` (columns, at most 120), `tint` | no logo, `22`, `false` |
| `oddities` | `true` or `false`: the shell may be a little wrong, such as an eye of the launcher that watches you | `false`, or the choice of the theme it `extends` |
| `reading` | colors for long texts, each optional: `text`, `new`, `learning`, `note`, `due` ([theme.md](theme.md#structure-and-key-invariants)) | left out; the reading program derives them |

## Templates

A file in `~/.config/kaiki/templates/` with the name of a built-in template replaces it (`kaiki config edit --override <name>` makes that copy); the names and the fields a template can use are in [`theme.md`](theme.md). A template named in `targets.json` lives there too.

## Files in the apps' own directories

| File | What it is |
|---|---|
| `hypr/hyprland.lua` | the Hyprland config; installed once, then yours |
| `hypr/user.lua` | your Hyprland overrides, loaded after everything KaikiDE sets |
| `hypr/keybinds/*.lua` | the keybinds, one file per group ([`menu.md`](menu.md)) |
| `hypr/user.d/*.lua` | the Hyprland file of each installed pack ([`deploy.md`](deploy.md)); applying the pack again replaces it |
| `waybar/config.jsonc`, `waybar/style.css` | the bar; colors come from the generated `waybar/theme.css` |
| `hypr/hypridle.conf` | idle lock, screen off and suspend; rendered from `desktop.json` by `kaiki deploy apply` and by every change of the idle times while it keeps its first line ([`desktop.md`](desktop.md)) |

## Not configurable

These are fixed in the code. They are listed so that nobody searches for a key that does not exist.

- **Notification history:** 200 entries and 7 days; a critical popup stays until dismissed.
- **System check** (failed units, `.pacnew` files) for the hub's System tab: once a minute.
- **Panel sizes:** Settings 900×620, Calendar 840×520, Keybinds 1040×736, Clipboard 680×460, Theme 480×440.
- **Blur and shadow:** blur size 6, 3 passes, vibrancy 0.22, noise 0.015, contrast 0.95; shadow range 18. `blur_enabled` in `anim.json` is the only switch. They are Hyprland options, so `~/.config/hypr/user.lua`, which loads later, can set its own.
- **Sound limits:** the same event at most once in 80 ms, at most 4 sounds at once, a sound is cut after 15 s.
- **Pomodoro and reminders:** kaikid checks reminders every 20 s.
- **`kaiki ui` mode:** `auto` unless `--mode` is given; there is no setting for it.
