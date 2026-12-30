# Click-through overlays (`internal/overlay` and `shell/`)

The desktop overlay (`desktop-clock`) splits cleanly along the `kaiki.sock` seam ([ADR-0007](adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md)):

- **`internal/overlay` (`kaikid` + `kaiki overlay`):** owns validation, theme-derived clock defaults and per-theme overrides (`themes.<id>`) in `~/.config/kaiki/overlay.json` (a setting, so it survives clearing the cache), synced automatically on `kaiki theme switch` and resettable via `{ reset_theme: true }`, publishing `overlay` events over `$XDG_RUNTIME_DIR/kaiki.sock`. The keys are in [`config.md`](config.md#overlayjson); `kaiki config explain overlay` says where each clock value in force comes from.
  - **Per theme:** the clock's look (`style`, `position`, `size`). Changing it saves an override under `themes.<id>` for the active theme.
  - **Global:** whether the clock shows (`clock.enabled`). Changing it never creates a per-theme override, and a clock hidden with `kaiki overlay toggle clock` stays hidden across theme switches. An `enabled` left inside `themes.<id>` by an earlier version is ignored, and dropped the next time `kaikid` saves the file.
  - **The file is reread before every read and write.** `overlay.json` is a file a user edits, so `kaikid` keeps no copy of it. A file that does not parse is reported and left untouched; a file that is deleted is forgotten at once, and the clock returns to the active theme's look with no overrides. A theme switch that cannot sync the clock or the animations because of a broken file still succeeds and says so on stderr (`kaikid`'s journal, or the terminal for `kaiki theme switch` without a daemon).
- **Quickshell Qt6 QML (`shell/DesktopClockOverlay.qml`):** renders a click-through `PanelWindow` / `WlrLayershell` window using system fonts (`JetBrainsMono Nerd Font`, `Noto Sans CJK JP`) and native Qt6 QML typography/Canvas.

## Wayland layer configuration (`shell/`)

- **`DesktopClockOverlay.qml`:** `WlrLayer.Bottom`, `ExclusionMode.Ignore`, `WlrKeyboardFocus.None`, and an empty `mask: Region {}` input mask (**fully click-through**).
- **Six `desktop-clock` styles:** `stacked` (Poster Stack), `outline` (Neon Outline via QML `Canvas`), `editorial` (Editorial), `cyber` (Cyber HUD with a seconds progress bar), `analog` (Analog Dial via QML `Canvas`), `japanese` (Kanji Minimal with `Noto Sans CJK JP`, e.g. `月曜日`). Only `cyber` and `analog` draw seconds and wake every second; the others wake once a minute, on the minute, and once after a sleep.
- **Six anchors & three scales:** `top-left`, `top-center`, `top-right`, `center`, `bottom-left`, `bottom-right`; sizes `S` (`0.78×`), `M` (`1.0×`), `L` (`1.24×`).
- **No watermark.** The "Activate Linux" watermark left the core in 0.5 ([ADR-0008](adr/0008-de-inspired-by-hyde.md) §4). An `activate_linux` block in an existing `overlay.json`, or in a `v1/overlay.set` patch from a shell that is still the old one, is ignored and is gone from the file after the next write. `kaiki overlay activate` and `kaiki overlay toggle activate` exit 2 and point to the CHANGELOG. For the same joke, install the upstream [`activate-linux`](https://github.com/MrGlockenspiel/activate-linux) (AUR) and start it from your own Hyprland file or config pack.

## Commands and RPC

```bash
kaiki overlay [--json] status
kaiki overlay [--json] clock [--dry-run] [--enabled=true|false] [--style=stacked|outline|editorial|cyber|analog|japanese] [--position=top-left|top-center|top-right|center|bottom-left|bottom-right] [--size=S|M|L]
kaiki overlay [--json] toggle clock
```

`kaiki.sock` methods: `v1/overlay.status`, `v1/overlay.set`, `v1/overlay.toggle`; events are published on the `overlay` topic. `v1/overlay.set` takes a patch (`{"clock": {"size": "L"}}`), and `kaiki overlay clock` sends only the flags given; see [`protocol.md`](protocol.md#settings-writes-are-patches).

## Volume and brightness OSD (`internal/osd` and `shell/OsdOverlay.qml`)

The media keys (`configs/defaults/hypr/keybinds/media.lua`) and the Waybar volume cell (scroll and the mute click) call `kaiki osd <volume|brightness> <up|down|mute>`. It runs `wpctl` (±5%, mute toggle on the default sink) or `brightnessctl` (±10%; both steps and the time the display stays are settings, see [`desktop.md`](desktop.md)), reads the new level (`wpctl get-volume`, `brightnessctl -m`), and passes it to the shell's `osd level <kind> <percent> <muted>` ([`v1/shell.call`](protocol.md#shell-calls)). It then asks kaikid for the step's sound (`audio-volume-change`, or `kaiki-brightness-change`, which is off by default; nothing while muted), so the tick is heard at the new level; see [`sound.md`](sound.md). `OsdOverlay.qml` then shows a pill with an icon, a level bar and the percentage for 1.5 s and fades it out; the volume key stops at 100%, and a volume set above that elsewhere shows its real number over a full bar; a muted sink shows the muted icon, a grey bar and `MUTED`. The pill uses the theme's palette, font, radius and border, sits on `WlrLayer.Overlay` above fullscreen windows, takes no input, and unmaps once it has faded.

Why the key applies the change instead of the shell watching for it:

- **No polling.** Brightness has no change event a client can wait on: `brightnessctl` writes `/sys/class/backlight/*/brightness`, which the kernel announces only to `poll()` on `actual_brightness`, not to inotify or `FileView`. The key press is the event, so it carries the level.
- **The shell stays a view.** Parsing `wpctl` and `brightnessctl` output lives in Go with tests (`internal/osd`), as for every other surface; the QML only draws what it is given.
- **The same path for both keys.** Quickshell's PipeWire service could watch the volume alone, but it would also pop the OSD on changes from a mixer, at startup or on a device switch.

The change counts, not the popup: without Quickshell, or with the shell down, the key still changes the level and `kaiki osd` exits 0. `osd.show` off in `desktop.json` leaves the popup out for good. `kaiki osd --dry-run` prints the commands without running them. Brightness has moved to the keys alone: the default Waybar no longer has a `backlight` cell.

```bash
kaiki osd [--dry-run] <volume|brightness> <up|down|mute>   # brightness has no mute
```
