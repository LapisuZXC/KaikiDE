# Plugins: bar buttons from config packs (`internal/plugin`)

**A plugin is not sandboxed.** A bar button starts a program with your rights each time you click it, exactly like a line in your own Waybar config. KaikiDE does not confine that program; what it does is show you every command before a pack installs it, refuse manifests that could show one thing and run another, and let you switch a plugin off.

A plugin lets an add-on pack put a button on the bar without replacing your `waybar/config.jsonc`. It is a folder with one file:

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

In this release a plugin adds bar buttons only. Tabs in the settings hub (`hub_tab`) are planned; until then a manifest with `hub_tab` is refused, not installed with the tab left out.

```mermaid
flowchart LR
    Pack["pack: plugins/<name>/plugin.json"] -->|"kaiki pack apply\nplan lists every command, [y/N]"| Dir["~/.config/kaiki/plugins/<name>/"]
    Dir --> Store["internal/plugin\nvalidate · plugins.json (disabled)"]
    Store -->|"SyncBar"| Gen["~/.config/kaiki/generated/\nwaybar-plugins.jsonc"]
    Gen -->|"include"| Waybar
    Waybar -->|"click: kaiki plugin run <name> <id>"| Run["kaiki: look up run in the manifest,\nstart it as an argument list"]
    Store -->|"v1/plugins.list"| Daemon["kaikid"]
```

## The manifest (`api: 1`)

| Field | Required | Rules |
| --- | --- | --- |
| `api` | yes | `1`. Another number is listed as `cannot be loaded: needs api N` and skipped. |
| `name` | yes | Shown to people; up to 64 bytes, one line, no padding. |
| `description` | no | Up to 200 bytes, one line, no padding. |
| `bar` | no | Up to 8 buttons. |
| `bar[].id` | yes | Lowercase letters, digits and `-`, up to 32, unique in the plugin. |
| `bar[].icon` | yes | 1 to 8 characters without spaces; Nerd Font glyphs are fine. |
| `bar[].tooltip` | no | Up to 120 bytes, one line, no padding; the plugin's `name` when empty. |
| `bar[].run` | yes | The program and its arguments as a list of 1 to 16 strings, each up to 256 bytes. The program is a bare name (looked up in `PATH`) or a clean absolute path. |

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
- **A plugin folder holds `plugin.json` and nothing else.** A script or a QML file beside it makes the pack invalid: it would be installed without the plan saying what it is for. So do a symlink anywhere under `plugins/`, a folder name that is not a plugin name, a manifest over 64 KiB and more than 16 plugins in one pack.
- **One invalid plugin makes the whole pack invalid.** Nothing of the pack is applied, so you never agree to a plan that left part out.
- **Re-applying** replaces the manifest (`It replaces the installed plugin …`), and shows the commands again. A plugin you switched off stays off; a pack never writes `plugins.json`.
- **Never through a symlink.** If `~/.config/kaiki/plugins`, the plugin's folder or its `plugin.json` is a symlink on your machine, the pack stops.
- **Undo.** The snapshot covers the manifest and the bar file, so `kaiki deploy rollback` removes the plugin and its buttons.
- `kaiki pack list` shows a pack's plugins (`[plugins: jp-ocr]`), and `kaiki pack export` writes yours back into `plugins/`; such an export is a version 2 pack.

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

Buttons are static in `api: 1`: an icon and one click. Text that changes is out of scope.

When the file changes (a pack applied or rolled back, a plugin switched), kaiki sends `SIGUSR2` to the Waybar of the same session, which reloads its config.

## Commands

```sh
kaiki plugin [--json] list
kaiki plugin enable|disable [--dry-run] <name>
kaiki plugin run <name> <button>      # what a bar button calls
```

- **`list`** shows every folder with its state (`enabled`, `disabled`, `invalid`), each button with its command, and a note when the bar does not include the buttons. It reads the disk and needs neither kaikid nor the shell.
- **`disable`** takes the plugin's buttons off the bar and makes `kaiki plugin run` refuse it; `enable` brings it back. The set of disabled plugins is `~/.config/kaiki/plugins.json` (`{"disabled": ["jp-ocr"]}`). A `plugins.json` that is not exactly that object (it does not parse, is `null`, or has another key, say a misspelt `disable`) is reported and left alone, and until it is fixed no plugin command runs: treating it as empty would switch disabled plugins on.
- **`kaiki pack disable`** puts the plugins of a pack into that set, and `kaiki pack enable` takes out those it put there, so a plugin you had switched off yourself stays off.
- After editing a `plugin.json` by hand, run `kaiki plugin enable <name>` to rewrite the bar file. A changed `run` needs nothing: it is read at each click.
- To remove a plugin, delete its folder, or roll back the pack that brought it.

`v1/plugins.list` on `kaiki.sock` returns the same list as `kaiki plugin --json list`: `{ plugins: [{ name, title, description, state, dir, manifest, error, bar: [{ id, icon, tooltip, run }] }], bar }`, where `bar` is `ready`, `not-included` or `no-config`.

## Versioning

`api` is one integer. A manifest with a newer number is skipped, by name. Relaxing a rule keeps the number; a removed or changed field raises it. A pack's `pack_version` is the pack's own release; a plugin has no version of its own.

## What is and is not protected

| Threat | What happens |
| --- | --- |
| A pack installs a button that runs something you did not see | Every `run` is in the plan before `[y/N]`; without a terminal nothing is installed unless `--yes`. |
| Text that hides or disguises the command (escape sequences, right-to-left override, look-alike letters, an argument with spaces) | Refused by validation, or printed quoted and escaped. |
| Pack text injected into a shell line or a Waybar format | The shell line is `kaiki plugin run` plus two names of `[a-z0-9-]`; `run` never passes through a shell; `{}<>&` are refused in what Waybar formats; the file is written with a JSON encoder. |
| A pack reaches outside its plugin folder (`..`, symlinks, extra files) | Names are one path segment; any symlink and any file but `plugin.json` make the pack invalid; a symlink at the destination stops the apply. |
| Another pack module overwrites an installed plugin | No other module writes under `~/.config/kaiki/plugins`; the `config` module refuses `kaiki`. |
| A plugin misbehaves | `kaiki plugin disable <name>` works without kaikid and the shell; `kaiki deploy rollback` removes it. |
| The program a button runs is malicious | **Not prevented.** It runs as you. Read the plan. |
| Someone who can already write your files edits `plugin.json` | **Not prevented.** That is the trust level of `hypr/user.lua` and of your Waybar config. |
