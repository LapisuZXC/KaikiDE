# The `kaiki.sock` contract (`internal/protocol` + `internal/platform/ipc`)

Implements [ADR-0002](adr/0002-ipc-ndjson-jsonrpc.md): a single versioned NDJSON seam between `kaikid`, `kaiki`, streaming Waybar modules, and the Quickshell `pretty` UI ([ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md)).

## Interaction

```mermaid
sequenceDiagram
  participant C as Client (kaiki / Waybar / Quickshell)
  participant S as ipc.Server ($XDG_RUNTIME_DIR/kaiki.sock)
  C->>S: {"jsonrpc":"2.0","id":1,"method":"v1/ping"}\n
  S-->>C: {"jsonrpc":"2.0","id":1,"result":{"version":"...","protocol_version":"1.0"}}\n
  C->>S: {"jsonrpc":"2.0","id":2,"method":"v1/subscribe","params":{"topics":["pomodoro"]}}\n
  S-->>C: {"jsonrpc":"2.0","id":2,"result":{"topics":["pomodoro"]}}\n
  S--)C: {"jsonrpc":"2.0","method":"v1/event","params":{"topic":"pomodoro","type":"tick","data":{...}}}\n
```

## Guarantees and invariants

- **Socket permissions and protection:** `$XDG_RUNTIME_DIR/kaiki.sock` is created with mode `0600`. Before removing an old file, the server checks that it is a Unix socket and tries to `Dial` it (`200ms`): a live instance yields `ErrAlreadyRunning`, a dead stale socket is removed safely, and a regular file or symlink is never touched.
- **OOM protection:** each NDJSON line is capped at `MaxLineBytes` (`1 MiB`). On overflow the server responds with `-32600` (`InvalidRequest`) and closes that connection without affecting other clients.
- **A torn line ends the connection:** when a client stops reading and a response or an event cannot be written whole within 2 s, the server closes that connection, since what follows would be glued to the cut line. The client reconnects and asks again.
- **Non-blocking pub-sub:** each connection has its own writer goroutine and a bounded buffer (32 events). When a slow subscriber's buffer overflows, the event is dropped (`DroppedEvents()`), so a stuck client never blocks `kaikid` or other subscribers.
- **A drop is announced.** Once the slow subscriber has read its queue empty, it gets one event of type `resync`, without `data`, for each topic that lost events: `{"topic":"notify","type":"resync","timestamp":"..."}`. A client that mirrors a topic's state reads it again then (`v1/notify.state` and so on); the lost events themselves are not repeated. Any topic can send it. A client that does not know the type ignores it, as every unknown type.
- **A lost connection ends every open call.** The shell (`KaikiClient.qml`) answers each pending callback with an error, reconnects every 1.5 s and then reads its state again; an open panel that keeps data of its own reloads when `connected` turns true.
- **`packs` / `changed`**, without `data`, says a `kaiki` command or `v1/packs.run` applied, switched, removed or rolled back pack files. It is sent after Hyprland has reloaded its config, so a client that shows binds reads them again. The command calls `v1/packs.changed` (no parameters, an empty result) for it. `v1/subscribe` refuses a request with a topic it does not know, and topics of several requests add up, so a client that may meet an older kaikid subscribes to a new topic in a request of its own.
- **`desktop` / `resumed`**, without `data`, follows a wake-up from sleep. Timers stand still while the machine sleeps, so a client that wakes rarely (the desktop clock) reads the time again.
- **Compatibility control:** JSON schemas (`internal/protocol/schemas/v1/`) and golden fixtures (`internal/protocol/testdata/*.golden.json`) pin the envelope format and `WaybarPayload` for clients in other languages.
- **Manual debugging with `socat`:**
  ```bash
  printf '{"jsonrpc":"2.0","id":1,"method":"v1/ping"}\n' | socat - UNIX-CONNECT:"$XDG_RUNTIME_DIR/kaiki.sock"
  ```

## Settings writes are patches

`v1/anim.set`, `v1/overlay.set`, `v1/theme.fonts_set`, `v1/notify.settings`, `v1/theme.ui_set` and `v1/desktop.set` take a patch: the request names only the fields it changes, and `kaikid` merges them into the file on disk under its own lock. A client never sends back a config it read earlier, so two changes made in a row both land, whichever view of the rest each client had.

```json
{"jsonrpc":"2.0","id":8,"method":"v1/anim.set","params":{"blur_enabled":false,"no_apply":true}}
{"jsonrpc":"2.0","id":9,"method":"v1/overlay.set","params":{"clock":{"size":"L"}}}
{"jsonrpc":"2.0","id":10,"method":"v1/notify.settings","params":{"popup":{"max":2}}}
{"jsonrpc":"2.0","id":12,"method":"v1/theme.ui_set","params":{"radius":8}}
{"jsonrpc":"2.0","id":13,"method":"v1/desktop.set","params":{"osd":{"volume_step":2}}}
```

- **A missing or empty field means "leave it".** `v1/anim.set` takes `engine`, `window_style`, `intensity`, `speed`, `drag_enabled`, `native_wobble`, `border_shimmer`, `blur_enabled`; `v1/overlay.set` takes `clock` (`enabled`, `style`, `position`, `size`); an `activate_linux` block, the watermark removed in 0.3, is accepted and ignored. A request that carries every field still works, so a client written for the earlier full-replace contract keeps working.
- **`v1/notify.settings` reads and writes.** Without params it answers the settings of `notifications.json` in force, with `defaults`, `layouts` and `ranges`. `layout` is always the layout in force; `layout_choice` is what the user chose, `follow` for none, and `defaults.layout` is what following gives. `layout: "follow"` drops the choice, as a reset does, and a change of the style publishes these settings too when the layout moved with it. A patch takes `layout`, `history`, `popup` (`low_ms`, `normal_ms`, `max`) and `reset: true`, which first drops those three keys back to the defaults and keeps the per-app rules. A bad value and a file it cannot follow both answer `validation_failed`. A change is published as `notify` / `settings` with the same payload as the answer, once per change, whoever wrote the file.
- **`themes` is not a parameter.** The per-theme map in `anim.json` and `overlay.json` is kept by the daemon; a `themes` key in a request is ignored.
- **`reset: [...]`** returns single fields to the theme's own value, or to the default when the theme sets none, and keeps the rest: `["speed"]` in `v1/anim.set`, `["clock.style"]` in `v1/overlay.set`, `["ui"]` in `v1/theme.fonts_set`, `["popup.low_ms"]` in `v1/notify.settings` (where `reset: true` still means everything). An unknown field is an error and nothing of the request lands.
- **`theme_id`** in `v1/anim.set`, `v1/overlay.set` and `v1/theme.fonts_set` names the theme to save for; without it, the active one. For another theme only its saved entry changes and nothing is applied. The replies of the first two carry the `theme_id` they saved for.
- **`reset_theme: true`** drops the active theme's override and returns to the theme's defaults; the setting fields of the same request are ignored.
- **`no_apply: true`** (`v1/anim.set`) saves `anim.json` without regenerating `animations.lua` or reloading Hyprland. The `anim` / `updated` event is published either way.
- **A patch that changes nothing writes nothing.** Sending the value already in effect neither creates the file nor reformats it, and saves no per-theme override.
- **A broken file is never overwritten.** If the file does not parse, or parses but holds a value kaiki does not know, the write fails with `validation_failed` (`-32002`) and a message that names the file; the file stays as the user left it.
- **A bad value in the request** is refused before anything is read: `v1/overlay.set` answers `invalid_params` (`-32602`), `v1/anim.set` answers `validation_failed` (`-32002`). The codes differ for historical reasons; treat either as "the request was not applied".
- **The event follows the file, not the apply step.** If `v1/anim.set` saved `anim.json` and applying it then failed, the call returns the error and `anim` / `updated` is still published with the saved config.

- **`v1/theme.font_apps_set`** patches what `targets.json` says about fonts in other apps ([`theme.md`](theme.md#fonts-in-other-apps)): `add` and `remove` take a program's file name, `learnharness` and `telegram_restart` take `true` or `false`. The rest of the file, keys KaikiDE does not know included, is kept; a file that does not parse is refused and left alone. The rules are in force when the call returns, and Telegram is not restarted by it. The reply is that of `v1/theme.font_apps`, which only reads: `apps` (each with its `error` when it has no effect), `open` (programs with a window that could be added, with the classes of their windows), the two switches as `{on, available}`, `path`, and `file_error`.
- **`v1/theme.ui_set`** patches one theme's look in `ui.json` ([`theme.md`](theme.md#per-theme-look-uijson)): `radius`, `border_width`, `glow_intensity`, `layout`, `cursor`, `cursor_size`, `launcher` (`rofi`, `eyes`), for `theme_id` or, without it, the active theme. `reset: ["radius", ...]` returns single fields to the theme's own value and `reset_theme: true` the whole entry. A value equal to the theme's own is not stored. A bad value answers `invalid_params` (`-32602`) and nothing of the request lands; a broken `ui.json` answers `validation_failed` (`-32002`). The reply, like that of `v1/theme.ui_status`, carries the values in effect (`values`), the theme's own (`defaults`), the changed fields (`overridden`), where each value comes from (`sources`), the ranges (`limits`), the layouts, the launchers, the installed cursor themes and `rofi_in`, the files of the user's that open rofi although the eyes are in force; a change to the active theme is followed by a `theme` / `ui_updated` event.
- **`v1/desktop.set`** patches `desktop.json` ([`desktop.md`](desktop.md)): `style` (`kaiki`, `plain`), `idle` (`lock`, `dpms`, `suspend`, seconds, 0 for never) and `osd` (`volume_step`, `brightness_step`, `timeout_ms`); `reset: ["idle.lock", ...]` returns fields to their defaults. It answers with what `v1/desktop.status` reports (`values`, `defaults`, `overridden`, `sources`, `styles`, `limits`, `hypridle`, `file`, `file_error`) and publishes `desktop` / `updated` with the same. `values.style` is the style in force: while none is chosen it comes from the notification layout, `sources.style` then names `notifications.json`, and a change there publishes `desktop` / `updated` as well. A value out of range is `invalid_params`; a broken `desktop.json`, or an idle change while `hypridle.conf` is the user's own file, is `validation_failed`, and nothing of the request is applied.

`v1/calendar.settings` and `v1/pomodoro.preset` follow the same rules for the fields they take, with one addition: a bad `reminder_lead_min` in `calendar.json` does not fail the read, which answers the default with a `problem` beside it ([`calendar.md`](calendar.md#settings)).

The requests above are golden fixtures (`internal/protocol/testdata/request_*_patch.golden.json`), and `internal/app` sends them to a running `kaikid` to pin their effect.

## Changing a listed task

`v1/calendar.day` lists a note's tasks with `line_idx` and `line`, the whole line as it stands in the note. `v1/calendar.toggle` and `v1/calendar.delete` take both back:

```json
{"jsonrpc":"2.0","id":14,"method":"v1/calendar.delete","params":{"day":"2026-12-11","line_idx":7,"line":"- [ ] 14:00-15:30 Review"}}
```

- **The number says where, the text says what.** When the line no longer reads as sent, the answer is `validation_failed` (`-32002`) and the note stays as it is: read the day again and let the user choose anew. Send `line` unchanged; it is not a title.
- **`line` is optional.** A client written for the earlier contract sends only `day` and `line_idx` and keeps working, with the old check alone: the line has to be a task. The same goes for a new client that got its items from an older `kaikid`, without `line`. New clients must send it.
- The replies of `toggle` and `v1/calendar.add` carry the new `line`.

`internal/protocol/testdata/request_calendar_delete.golden.json` pins the request.

## Notification bodies

A notification in `v1/notify.state` and in the `state` and `popup` events has `body`, the sender's text with whatever markup it holds, and `body_html`, the same as rich text that is safe to show ([`notifications.md`](notifications.md#what-a-body-may-hold)). **Never render `body` as markup.** Without `body_html` (it is left out when it would add nothing, and an older `kaikid` does not send it) show `body` as plain text.

**A state always fits one line.** When the history does not fit in 900 KiB, the oldest notifications in it are cut to 4 KiB of JSON each: the end of `body` goes first and is replaced by `…` (`body_html` is made from the cut text), then the reply placeholder, the summary, the icon and image, and last the buttons. No notification is left out, no field changes its type, and the `popup` event always carries the notification whole.

```json
{"jsonrpc":"2.0","id":15,"method":"v1/notify.open","params":{"link":"file:///tmp/shot.png"}}
```

`v1/notify.open` opens a `file://` link of such a body with `xdg-open` and returns `{path}`, what was opened: the file, or its folder when the file is a program. A link that is not to an existing local file answers `invalid_params` (`-32602`). Clients open `http`, `https` and `mailto` links themselves. `internal/protocol/testdata/request_notify_open.golden.json` pins the request.

## Cursor previews

`v1/theme.cursors` takes no parameters and lists the installed cursor themes with PNGs of their cursors, for a picker ([`theme.md`](theme.md#cursor-previews)):

```json
{"cursors":[{"name":"Bibata-Modern-Ice","preview":"/home/u/.cache/kaiki/cursor-previews/Bibata-Modern-Ice/arrow-0123456789abcdef.png","shapes":[{"shape":"arrow","path":"..."},{"shape":"pointer","path":"..."}]},{"name":"Broken","preview":"","shapes":[]}]}
```

- **`shapes`** holds up to four entries, in the order `arrow`, `pointer`, `text`, `wait`; `preview` is the path of the first, or `""` when no cursor of the theme could be read.
- **The paths are absolute files in kaikid's cache.** A client only reads them. A path changes when the cursor file behind it does, so it is safe to cache an image by its path.
- **The call renders what is missing** and removes previews no installed theme accounts for; it is separate from `v1/theme.ui_status`, which is read after every change. The names and their order are those of `cursors` in that status, without the theme in use that is not installed.

The reply is a golden fixture (`internal/protocol/testdata/response_theme_cursors.golden.json`).

## Where a value comes from

The status replies `v1/anim.status`, `v1/overlay.status`, `v1/theme.fonts_list`, `v1/theme.ui_status`, `v1/desktop.status`, `v1/sound.status` and `v1/notify.settings` carry `sources`: for each field, the layer that set the value in force and the file to edit. It is what `kaiki config explain` prints and what the settings hub marks ([`settings-hub.md`](settings-hub.md#where-a-value-comes-from)); the layers and the rules are in [`config.md`](config.md#layers).

```json
{"clock":{"enabled":false,"style":"cyber"},"sources":{"clock.enabled":{"layer":"user","file":"/home/u/.config/kaiki/overlay.json"},"clock.style":{"layer":"user-theme","file":"/home/u/.config/kaiki/overlay.json","theme":"kage"}}}
```

- **Keys are JSON field names**, joined with a dot where the fields nest: `speed` in `v1/anim.status` (the fields of its `config`), `clock.style` in `v1/overlay.status`, `ui` in `v1/theme.fonts_list` (the fields of `active`), `radius` in `v1/theme.ui_status` and `idle.lock` in `v1/desktop.status` (the fields of `values`), `volume`, `events.<id>.enabled` and `events.<id>.file` in `v1/sound.status`, and `layout` and `popup.max` in `v1/notify.settings`.
- **`layer`** is `default`, `theme`, `user`, `user-theme` or `local`. **`file`** is absolute; it is absent for `default` and for a theme built into the binary. **`theme`** names the theme whose file set the value (`theme`, through `extends`) or the theme the override is saved for (`user-theme`). **`shadows_builtin`** marks a user theme file that replaces a built-in theme.
- **The addition is backwards compatible.** `sources` is a new key in replies that already existed; a client that does not know it ignores it. It is absent when the active theme cannot be read. The `updated` events of `anim` and `overlay` still carry the config alone: ask for the status again to get fresh sources.

`internal/protocol/testdata/response_status_sources.golden.json` pins the shape.

## The files a user may edit

`v1/config.files` returns the list `kaiki config files` prints; `v1/config.open` opens one of them in the user's editor. The states and what each file is for are in [`config.md`](config.md#files-you-can-edit).

```json
{"jsonrpc":"2.0","id":10,"method":"v1/config.files"}
{"jsonrpc":"2.0","id":11,"method":"v1/config.open","params":{"id":"hypr/user.lua","line":12}}
```

- **`v1/config.files`** takes no parameters and returns `{groups: [{id, title}], files: [...], opens_with}`. A file is `{id, group, path, label, purpose, kind, state}` (`label` is what the file controls, in a few words) with, when they apply, `section` (the settings hub section that edits the file), `instead` (what to change instead of a generated file), `edit_instead` (the short name of that, for a list row), `error` (why a `broken` file does not parse) and `shadows_builtin`. `kind` is `user`, `generated` or `template`; `state` is `missing`, `yours`, `broken`, `generated`, `built-in` or `overridden`. `opens_with` names the program `v1/config.open` would start, and is empty when there is none.
- **`v1/config.open`** takes `{id, line?}`, an id from that list and the line to put the cursor on, and returns `{id, path, opens_with}` as soon as the program is started. **There is no path parameter, and none is read:** kaikid starts a program on this request, so only the list decides on which file. An id that is not listed, a file that is `missing` and a template that is `built-in` answer `-32001`; nothing is created. With neither an editor that can run in `kitty` nor `xdg-open`, the answer is `-32003`.
- **The program** is `kitty --class kaiki-terminal <editor…> <path>`, where the editor is `$VISUAL` or else `$EDITOR` from kaikid's environment, split on spaces, or else `nvim` ([ADR-0011](adr/0011-neovim-is-the-editor.md)); a value that starts with `-` or names a program that is not installed is not used. Without an editor or without `kitty` it is `xdg-open <path>`. The command is started directly, with the path as one argument; no shell reads any of it.

`internal/protocol/testdata/request_config_open.golden.json` pins the request.

## Installed packs

What `kaiki pack list`, `enable`, `disable` and `remove` do ([`deploy.md`](deploy.md)), for the settings hub.

```json
{"jsonrpc":"2.0","id":12,"method":"v1/packs.plan","params":{"name":"sample-lang","action":"remove"}}
{"jsonrpc":"2.0","id":13,"method":"v1/packs.run","params":{"name":"sample-lang","action":"remove","plan":"9f2c..."}}
```

- **`v1/packs.get`** takes no parameters and returns `{packs: [...]}`, the entries of `kaiki pack --json list`.
- **`v1/packs.plan`** takes `{name, action}`, where `action` is `enable`, `disable` or `remove`, and returns `{name, action, plan, report}`. `report` is what the command prints with `--json --dry-run`, `plan` a hash of it. Nothing changes. A plan that cannot be made is an error that says why.
- **`v1/packs.run`** takes `{name, action, plan}`, does it, brings Hyprland and the bar in line, publishes `packs` / `changed` and returns `{name, action, report}`. It works out the plan again first: if that is not the one `plan` names, it changes nothing and answers `-32004`, so what runs is what the user read.
- **Errors:** `-32001` for a name no record has, `-32002` for a plan that cannot be made now (a file in the way, an unfinished switch or removal), `-32003` when another `kaiki` command held the lock for 30 seconds, `-32004` for another plan. A run that fails halfway answers `-32603` with `{name, action, report}` as the error's `data`: what it did and its snapshot.
- **There is no path parameter, and none is read.** In the answers the home directory is `~`.
- **A run takes its time and is not cut short** when its client goes. It waits for another `kaiki` command that changes packs, and rebuilds the font cache when fonts changed (30 seconds at most; after that a note in the report says how to finish it). Neither holds up any other call: a theme switch or a write of a theme's settings waits only while the files change. Calls on one connection are answered in order, so use one of its own for these two.
- **A theme switched to while a run waited** can be one the run removes. That was not in the plan, so the answer is `-32004`.

## Plugins

```json
{"jsonrpc":"2.0","id":16,"method":"v1/plugins.list"}
{"jsonrpc":"2.0","id":17,"method":"v1/plugins.set","params":{"name":"screen-ocr","values":{"language":"eng","history":null}}}
{"jsonrpc":"2.0","id":18,"method":"v1/plugins.set","params":{"name":"screen-ocr","enabled":false}}
```

- **`v1/plugins.list`** takes no parameters and returns `{plugins: [...], bar}` ([`plugins.md`](plugins.md)). Beside the fields of the manifest a plugin has `state`; `values`, every setting with the value its programs get; `changed`, the settings that are not at their default; `settings_error`, when the user's values cannot be read and the defaults are in force; and `programs`, a printable line for each program it runs. `v1/packs.get` names the plugins a pack brought in `plugins`.
- **`v1/plugins.set`** takes `name` with `enabled`, `values` or both, and returns what `v1/plugins.list` does. `values` is a patch: `null` takes a setting back to its default, and one value that does not fit refuses all of them. It publishes `packs` / `changed`.
- **Errors:** `-32001` for a plugin that is not installed, `-32002` for one that cannot be loaded, `-32602` for a setting or a value it does not have.

## Built-in parts

```json
{"jsonrpc":"2.0","id":14,"method":"v1/features.list"}
{"jsonrpc":"2.0","id":15,"method":"v1/features.set","params":{"id":"calendar","enabled":false}}
```

- **Both return** `{features: [...], problem?}`. A feature is `{id, title, summary, off, stays, commands, panels, tui, sections, bar_cells, enabled}`: what goes and what stays when it is off, and the slots it fills. `problem` says why `features.json` cannot be read; the states are then the ones in force.
- **`v1/features.set`** writes `features.json` and answers once the part has stopped or started. After "off" no call of the part is still running. An unknown id is `-32001`, a file that does not parse `-32002`, and the file is then left alone.
- **The methods of a part that is off** (`v1/calendar.*` and `v1/pomodoro.*` for `calendar`) answer `-32003` and name the part.
- **`features` / `changed`** carries the same object, also after an edit of the file by hand. Subscribe to `features` in a call of its own: a kaikid from before it refuses the whole list of topics. Without these methods every part is on.
- **`pomodoro` / `off` and `on`** carry the bar cell's payload: an empty text with the class `off`, and the timer again.

## The eye launcher

```json
{"jsonrpc":"2.0","id":19,"method":"v1/launcher.list"}
{"jsonrpc":"2.0","id":20,"method":"v1/launcher.launch","params":{"id":"firefox"}}
{"jsonrpc":"2.0","id":21,"method":"v1/launcher.window","params":{"address":"0x5594bd2e5c60"}}
```

- **`v1/launcher.list`** takes no parameters and returns `{apps: [{id, name, words, mark}], lines: [{weight, lines}], problem?}`, the applications in the order of the launcher. `words` is what a search looks through besides the name, one a line, in lower case. `mark` is eleven numbers, a row of eleven cells each, the left cell in the highest bit. `problem` says why `launcher.json` is not in effect.
- **`v1/launcher.launch`** takes the `id` of an application, a hidden one too, and returns `{ok}` once Hyprland has the command. **There is no command parameter, and none is read:** only an installed entry decides what runs. An id no application has, or one whose program is gone, is `-32001`.
- **`v1/launcher.window`** returns `{x, y, width, height, workspace}` of an open window, in the layout of all screens, or `-32001`.
- Without Hyprland the last two answer `-32003`.

## Shell calls

`v1/shell.call` passes a call to one of the shell's `IpcHandler`s, so a key press need not start `qs ipc` (some 30 ms) for it. `kaiki ui` and `kaiki osd` use it.

```json
{"jsonrpc":"2.0","id":12,"method":"v1/shell.call","params":{"target":"kaiki","function":"toggle","args":["keybinds"]}}
```

- **It returns `{delivered}`.** `false` means that no shell is subscribed to the `shell` topic; the CLI then runs `qs ipc call` itself. `true` means that the event was sent, not that the function exists: the shell logs a call it does not know.
- **The shell** subscribes to `shell` and gets an event of type `call` with the same `{target, function, args}`. `ShellCalls.qml` beside each `IpcHandler` runs it. The arguments are text, as on the `qs` command line.
- **Only the shell subscribes to `shell`.** Another subscriber would make `delivered` true without a panel opening.
