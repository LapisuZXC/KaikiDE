# Plugins: bar cells, settings, panels and services from config packs (`internal/plugin`)

**A plugin is not sandboxed.** A bar button starts a program with your rights each time you click it, and a live cell runs one as long as the bar is up and a service one all session long, exactly like a line in your own Waybar config. KaikiDE does not confine that program; what it does is show you every command before a pack installs it, refuse manifests that could show one thing and run another, and let you switch a plugin off.

A plugin lets an add-on pack put a button on the bar without replacing your `waybar/config.jsonc`. It is a folder with a manifest, and with the files of its window if it has one:

```text
~/.config/kaiki/plugins/<name>/plugin.json
```

```json
{
  "api": 1,
  "name": "Japanese OCR",
  "description": "Screen OCR to clipboard",
  "bar": [
    {"id": "ocr", "icon": "󰊄", "tooltip": "OCR a region", "run": ["kaiki-ocr", "--region"]}
  ]
}
```

A plugin adds bar buttons, live bar cells, settings and a panel. It brings no code into the shell: its panel is a process of its own, and a manifest with `hub_tab` is refused.

```mermaid
flowchart LR
    Pack["pack: plugins/<name>/plugin.json"] -->|"kaiki pack apply\nplan lists every command, [y/N]"| Dir["~/.config/kaiki/plugins/<name>/"]
    Dir --> Store["internal/plugin\nvalidate · plugins.json (disabled)"]
    Store -->|"SyncBar"| Gen["~/.config/kaiki/generated/\nwaybar-plugins.jsonc"]
    Gen -->|"include"| Waybar
    Waybar -->|"click: kaiki plugin run <name> <id>"| Run["kaiki: look up run in the manifest,\nstart it as an argument list"]
    Store -->|"v1/plugins.list"| Daemon["kaikid"]
```

## The manifest

| Field | Required | Rules |
| --- | --- | --- |
| `api` | yes | `1`, or `2` for `stream`, `settings`, `panel` and `service`. A higher number is listed as `cannot be loaded: needs api N` and skipped. **`api: 2` is experimental:** it may change in a minor release until two real plugins use it. |
| `name` | yes | Shown to people; up to 64 bytes, one line, no padding. |
| `description` | no | Up to 200 bytes, one line, no padding. |
| `bar` | no | Up to 8 buttons. |
| `bar[].id` | yes | Lowercase letters, digits and `-`, up to 32, unique in the plugin. |
| `bar[].icon` | yes | 1 to 8 characters without spaces; Nerd Font glyphs are fine. |
| `bar[].tooltip` | no | Up to 120 bytes, one line, no padding; the plugin's `name` when empty. |
| `bar[].run` | yes, unless there is a `stream` | The program and its arguments as a list of 1 to 16 strings, each up to 256 bytes. The program is a bare name (looked up in `PATH`) or a clean absolute path. |
| `bar[].stream` | no, `api: 2` | A program that keeps running and prints what the cell shows; the same rules as `run`. |
| `settings` | no, `api: 2` | Up to 16 rows, see [Settings](#settings). |
| `panel` | no, `api: 2` | `{"file": "Panel.qml", "width": 640, "height": 440}`, see [Panel](#panel). `width` (200 to 1600) and `height` (200 to 1200) may be left out. |
| `service` | no, `api: 2` | `{"run": ["sync-notes", "--watch"], "memory": 128}`, see [Service](#service). `run` has the rules of `bar[].run`; `memory` is 16 to 1024 MiB, 128 when left out. |

The folder name follows the rule `--pack` uses: `^[a-z0-9][a-z0-9-]*$`.

The checks are strict because the text reaches three places: the plan you agree to, a Waybar format string, and the program that runs.

- **Nothing invisible.** Control characters, format characters such as a right-to-left override or a zero-width space, and characters that draw nothing (Hangul fillers, the combining grapheme joiner, the blank Braille pattern) are refused in every field: they could make the plan show something other than what it says.
- **No padding.** `name`, `description` and `tooltip` may not start or end with a space or hold two in a row: a run of spaces could push the rest onto a terminal row of its own, where it would read as one more line of the plan.
- **Nothing Waybar reads.** `{`, `}`, `<`, `>` and `&` are refused in `icon` and `tooltip`: Waybar formats those strings and renders them as Pango markup. A `name` may hold them (`R&D`); where it stands in for a missing tooltip it is written escaped.
- **Nothing unknown.** A key this KaikiDE does not know makes the plugin invalid, so a plugin never loads as part of what its author wrote.
- **`run` is a list, never a string.** No shell reads it, so `;`, `$HOME`, `~` and spaces inside one item are that item's text. A plugin that wants a pipe says so in plain sight: `["sh", "-c", "grim - | wl-copy"]`.

An invalid plugin is listed with its error and nothing is loaded from it.

## Installing: a pack's `plugins` module

A version 2 pack ([`deploy.md`](deploy.md), "Pack format") carries plugins in `plugins/<name>/plugin.json`. `kaiki pack apply` validates each one with the same code that later runs it, and its plan shows every command:

```text
Would install plugin jp-ocr "Japanese OCR": Screen OCR to clipboard
  adds bar button ocr "OCR a region" [󰊄], running: kaiki-ocr --region
A bar button runs its program as you, with no sandbox, each time you click it. Switch a plugin off with: kaiki plugin disable <name>
Apply this pack? A snapshot is taken first; undo with kaiki deploy rollback. [y/N]
```

- **The command is printed so that it cannot be misread.** An argument that is not plain ASCII letters, digits and `_@%+=:,./-` is quoted, so `sh -c "a b"` never looks like `sh -c a b`, and anything outside ASCII is written as an escape (`"k\u0430iki-ocr"`), so a look-alike letter in a program name shows.
- **Consent is the pack's question.** A plugin is installed switched on. Outside a terminal the pack is refused unless you pass `--yes`, as for every pack.
- **A plugin folder holds `plugin.json` and, for a plugin with a panel, its `.qml` and `.js` files:** up to 16, each up to 256 KiB, none in a subfolder, all named in the plan. Anything else, or a QML file without a panel, makes the pack invalid: it would be installed without the plan saying what it is for. So do a symlink anywhere under `plugins/`, a folder name that is not a plugin name, a manifest over 64 KiB and more than 16 plugins in one pack.
- **One invalid plugin makes the whole pack invalid.** Nothing of the pack is applied, so you never agree to a plan that left part out.
- **Re-applying** replaces the manifest (`It replaces the installed plugin …`), and shows the commands again. A plugin you switched off stays off; a pack never writes `plugins.json`.
- **Never through a symlink.** If `~/.config/kaiki/plugins`, the plugin's folder or a file the pack puts there is a symlink on your machine, the pack stops.
- **Undo.** The snapshot covers the manifest and the bar file, so `kaiki deploy rollback` removes the plugin and its buttons.
- `kaiki pack list` shows a pack's plugins (`[plugins: jp-ocr]`), and `kaiki pack export` writes yours back into `plugins/`; such an export is a version 2 pack.

## Live cells

```json
{"id": "last", "icon": "読", "tooltip": "Read a region", "run": ["kaiki-ocr", "--region"], "stream": ["kaiki-ocr", "--follow"]}
```

The bar runs `kaiki plugin stream <plugin> <id>`, which runs the program and reads one JSON object per line, one line per change:

```json
{"text": "日本", "tooltip": "日本 · Japan", "class": "new"}
```

- **What is shown.** The icon, then `text` (up to 60 characters, the rest is cut). `tooltip` may have several lines, up to 1000 characters; without one the cell keeps the manifest's. `class` is a CSS class of lowercase letters, digits and `-`. Other keys are ignored. Markup is shown as text, and characters that draw nothing are dropped. A line that is not such an object, or is longer than 64 KiB, is skipped and reported once in the bar's log.
- **Not faster than ten changes a second.** Of a burst the last line is shown.
- **It runs as long as the bar.** The program and everything it started end with the bar, when the plugin is switched off or removed: `SIGTERM`, and two seconds later `SIGKILL`. What a program that ended by itself left running is killed at once.
- **A program that ends is started again,** after one second, then two, up to a minute. After a failure the old text goes and the cell has the class `stopped`; after exit code 0 the text stays, so a script that prints once and exits is run about once a minute.
- **A changed manifest or setting** starts the program again at once, with the new values. While the manifest cannot be read the cell has the class `stopped`, and the program is back once the file is whole.

## Settings

```json
"settings": [
  {"key": "language", "type": "choice", "title": "Language", "default": "jpn",
   "options": [{"value": "jpn", "title": "Japanese"}, {"value": "eng", "title": "English"}]},
  {"key": "vertical", "type": "switch", "title": "Vertical text", "note": "manga and novels", "default": false},
  {"key": "history", "type": "number", "title": "Words kept", "min": 10, "max": 200, "step": 10, "default": 50},
  {"key": "deck", "type": "text", "title": "Anki deck", "default": "Mining"}
]
```

They are data: the settings hub draws a row for each, on the plugin's page under **Parts**. `key` is a letter, then lowercase letters, digits and `_`, up to 32. `title` and `default` are required, `note` and, for a number, `step` and `unit` are not. A choice has 2 to 12 options, a number is whole, a text is one line of up to 256 characters. The plan of `kaiki pack apply` shows the default of each and the values of a choice, because the programs read them.

**The programs get the values in `KAIKI_PLUGIN_SETTINGS`,** one JSON object with every key, defaults filled in:

```sh
language=$(jq -r .language <<<"$KAIKI_PLUGIN_SETTINGS")
```

`run` and `stream` programs both have it. A program started another way, from a keybind of its own, asks `kaiki plugin --json settings <name>`; a keybind that runs `kaiki plugin run <name> <id>` needs neither and goes away while the plugin is off.

What you change is kept in `~/.config/kaiki/plugin-settings/<name>.json`, only what differs from the default. A value the manifest no longer takes counts as the default and stays in the file. A file that cannot be read counts as empty; `kaiki plugin reset <name>` or **Defaults** removes it. The file is not part of the pack: it stays when the pack is removed, and is there again if you install it once more.

## Panel

`kaiki ui plugin:<name>` opens the plugin's window, and closes it when it is open. Put it on a key in the pack's `user.d` file, or on the click of a bar button: `"run": ["kaiki", "ui", "plugin:screen-ocr"]`. The settings hub has a button for it on the plugin's page.

```qml
import QtQuick

Item {
    required property var kaiki

    Text {
        text: "Deck: " + kaiki.settings.deck
        color: kaiki.fg0
        font.family: kaiki.fontUI
    }
}
```

The file's root is an `Item`. KaikiDE draws the card, the title and the close button around it and stretches it to the size left. It gets one property, `kaiki`:

| Name | What it is |
|---|---|
| `bg0`, `bg1`, `bg2`, `borderIn`, `fg0`, `fg1`, `noteColor`, `accent1`, `accent1Fg`, `accent2`, `ok`, `warn`, `err` | The theme's colors; they change with it. `noteColor` is for small text, `accent1Fg` for text on `accent1`. |
| `fontUI`, `fontMono`, `fontCJK` | Font families of the theme. |
| `corner(max)`, `ms(base)` | The theme's corner radius up to `max`; a duration under the user's animation settings. |
| `settings` | The plugin's settings with their values; they change at once when the user changes them. |
| `pluginDir` | The plugin's folder. |
| `call(method, params, cb)`, `connected` | A call to kaikid ([`protocol.md`](protocol.md)), `cb(result, error)`, and whether it is there. |
| `shortcutKey(event)` | The key of a letter in any keyboard layout, as `Qt.Key_J`. |
| `close()` | Closes the window. |

- **A process of its own.** A crash or an endless loop stops this window only. The second `kaiki ui plugin:<name>` ends one that does not answer, after two seconds the hard way.
- **Drawn without the graphics card,** which keeps it at about 60 MB of its own memory instead of 190. `ShaderEffect` and `MultiEffect` draw nothing.
- **It closes with its plugin:** when that is switched off or removed. What the panel started with `Process` ends with the window; a program started with `Quickshell.execDetached` goes on.
- **`Esc` closes it.** An item that wants the key, such as a text field, accepts `Keys.onShortcutOverride` first.
- **A file that does not load** shows its error in the window. `console.log` goes to the terminal `kaiki ui` runs in.
- **To write one,** edit the file in `~/.config/kaiki/plugins/<name>/` and open the panel again.

## Service

A program that works in the background, without a window or a cell: it runs while the plugin is on and the graphical session lasts.

```json
"service": {"run": ["sync-notes", "--watch"], "memory": 128}
```

kaikid starts it as a unit of your own systemd, `kaiki-plugin-<name>.service`. The unit is made at run time, so there is no unit file to clean up.

- **Its log** is `journalctl --user -u kaiki-plugin-<name>`, its state `systemctl --user status kaiki-plugin-<name>`.
- **A program that fails is started again** after a second, then with longer pauses up to 30 seconds. Five starts within five minutes are the limit: the unit is then failed and shows on the System tab of the notification hub. It gets another try when the plugin's manifest or settings change, when you switch the plugin off and on, and when kaikid starts, so also at the next login.
- **A program that ends with exit code 0** has done its work and is not started again in this session.
- **The memory limit** covers the program and all it starts, without swap. Over it the kernel ends the program, which counts as a failure. There may be 128 processes and threads.
- **Its settings** are in `KAIKI_PLUGIN_SETTINGS`, as for the other programs. A changed setting or manifest starts it again with the new values, and so does an update of its pack: the scripts may be new.
- **It ends** with `SIGTERM`, and five seconds later the hard way, when the plugin or its pack is switched off or removed, and at logout. The end at logout needs a session started by uwsm, as `kaiki` sets it up; under a bare Hyprland the program goes on until your last login ends, and the next session starts it anew. The commands do that themselves, also when kaikid is not running. All that the program started ends with it.
- **A restart of kaikid** leaves it alone. While a manifest cannot be read, as halfway through a save, what runs goes on.
- **To send it a message,** use a file or a socket of your own: a plugin adds no methods to `kaiki.sock`.

## The bar

kaiki writes `~/.config/kaiki/generated/waybar-plugins.jsonc`: the group `group/kaiki-plugins` and one `custom/<plugin>_<id>` module per button of every enabled plugin. The module holds the icon, the tooltip and

```json
"on-click": "kaiki plugin run jp-ocr ocr"
```

Waybar runs `on-click` through a shell, so that line is built from the two validated names only. Nothing else a plugin wrote reaches it; `kaiki plugin run` reads the manifest again, checks it and that the plugin is enabled, and starts `run` as an argument list. 

**The program is started and let go.** `kaiki plugin run` gives it a session of its own, starts it in your home directory with the bar's environment, and returns `0` as soon as it runs, without waiting for it (`1` when it cannot be started). Waybar sends `SIGTERM` to everything a click started when it reloads its config or exits, and kaiki reloads the bar after every plugin change; without a session of its own, a window or a recorder that a button opened would close then. The program's output goes where the bar's does.

The starter `waybar/config.jsonc` includes the file and places the group:

```jsonc
"include": ["~/.config/kaiki/generated/waybar-plugins.jsonc"],
"modules-right": ["group/kaiki-plugins", …]
```

**With your own Waybar config, add those two lines.** `kaiki plugin list` and the plan of `kaiki pack apply` say when they are missing. If `XDG_CONFIG_HOME` is not `~/.config`, write that path in the include. The file always exists, with an empty group when no plugin has a button (`kaiki deploy apply` and kaikid at start write it), and Waybar only warns about an include it cannot find. The starter `style.css` draws the group as one island (`#kaiki-plugins`) and hides it while it is empty; one button is `#custom-<plugin>_<id>`.

A button is static: an icon and one click. For text that changes, see [Live cells](#live-cells).

When the file changes (a pack applied or rolled back, a plugin switched), kaiki sends `SIGUSR2` to the Waybar of the same session, which reloads its config.

## Commands

```sh
kaiki plugin [--json] list
kaiki plugin enable|disable [--dry-run] <name>
kaiki plugin [--json] settings <name>
kaiki plugin set [--dry-run] <name> <setting>=<value>...
kaiki plugin reset [--dry-run] <name> [<setting>...]
kaiki plugin run <name> <button>      # what a bar button calls
kaiki plugin stream <name> <button>   # what the bar runs for a live cell
```

- **`list`** shows every folder with its state (`enabled`, `disabled`, `invalid`), each button with its command, and a note when the bar does not include the buttons. It reads the disk and needs neither kaikid nor the shell.
- **`disable`** takes the plugin's cells off the bar, closes its panel, ends its service, frees the keys that run `kaiki plugin run <name> …` or `kaiki ui plugin:<name>` and makes the first refuse and the second do nothing; `enable` brings it back. The set of disabled plugins is `~/.config/kaiki/plugins.json` (`{"disabled": ["jp-ocr"]}`). A `plugins.json` that is not exactly that object (it does not parse, is `null`, or has another key, say a misspelt `disable`) is reported and left alone, and until it is fixed no plugin command runs: treating it as empty would switch disabled plugins on.
- **`kaiki pack disable`** puts the plugins of a pack into that set, and `kaiki pack enable` takes out those it put there, so a plugin you had switched off yourself stays off.
- After editing a `plugin.json` by hand, run `kaiki plugin enable <name>` to rewrite the bar file. A changed `run` needs nothing: it is read at each click.
- To remove a plugin, delete its folder, or roll back the pack that brought it.

`v1/plugins.list` on `kaiki.sock` returns the same list as `kaiki plugin --json list`: `{ plugins: [{ name, title, description, state, dir, manifest, error, bar: [{ id, icon, tooltip, run, stream }], settings, panel, service, values, changed, settings_error, programs }], bar }` ([`protocol.md`](protocol.md#plugins)), where `bar` is `ready`, `not-included` or `no-config`.

## Versioning

`api` is one integer. A manifest with a newer number is skipped, by name. Relaxing a rule keeps the number; a removed or changed field raises it. A pack's `pack_version` is the pack's own release; a plugin has no version of its own.

## What is and is not protected

| Threat | What happens |
| --- | --- |
| A pack installs a button that runs something you did not see | Every `run`, `stream` and `service` is in the plan before `[y/N]`; without a terminal nothing is installed unless `--yes`. |
| Text that hides or disguises the command (escape sequences, right-to-left override, look-alike letters, an argument with spaces) | Refused by validation, or printed quoted and escaped. |
| Pack text injected into a shell line or a Waybar format | The shell line is `kaiki plugin run` or `stream` plus two names of `[a-z0-9-]`; `run` never passes through a shell; `{}<>&` are refused in what Waybar formats; the file is written with a JSON encoder. |
| A pack reaches outside its plugin folder (`..`, symlinks, extra files) | Names are one path segment; any symlink and any file but `plugin.json` and the panel's own make the pack invalid; a symlink at the destination stops the apply. |
| Another pack module overwrites an installed plugin | No other module writes under `~/.config/kaiki/plugins`; the `config` module refuses `kaiki`. |
| A live cell prints markup, control characters, long or endless lines | Escaped, dropped, cut; at most ten changes a second reach the bar. |
| A panel hangs or crashes | It is a separate process: shell and bar go on, and `kaiki ui plugin:<name>` ends it. It is not a sandbox: a panel can do what you can. |
| A service crashes in a loop or eats memory | It is stopped after five starts in five minutes, and ended at its memory limit. It is not a sandbox either. |
| A plugin misbehaves | `kaiki plugin disable <name>` works without kaikid and the shell; `kaiki deploy rollback` removes it. |
| The program a button runs is malicious | **Not prevented.** It runs as you. Read the plan. |
| Someone who can already write your files edits `plugin.json` | **Not prevented.** That is the trust level of `hypr/user.lua` and of your Waybar config. |
