# Sound feedback (`internal/sound`, `kaiki sound`, `tools/soundgen`)

Desktop events make a sound, and each event is switched on or off on its own. kaikid decides and plays; the bundled theme is **Shrine** (`kaiki-shrine`): small bronze and wood, with a suzu bell for messages, hyōshigi clappers for arrivals and a mokugyo tick for volume.

```mermaid
flowchart LR
    Sources["notifications · volume keys · theme switch\npomodoro · screenshot bind · shell login · failed units"] --> Svc["internal/sound\nService"]
    Hardware["USB devices (kernel uevents)\ncharger and battery (UPower)"] --> Svc
    CLI["kaiki sound play"] -->|"v1/sound.play"| Svc
    Svc -->|"switches · Do Not Disturb · rate limits"| Lookup["override file\nor sound theme lookup"]
    Lookup --> Player["pw-play, else paplay"]
```

## Events

Event ids are names from the freedesktop [Sound Naming Specification](https://specifications.freedesktop.org/sound-naming/latest/), so any installed sound theme can supply them. Events the specification has no name for get a `kaiki-` prefix; other themes do not have those files and stay silent for them.

| Event | Id | Default | When |
|---|---|---|---|
| Notification, low | `message` | off | A low-urgency notification arrives. |
| Notification, normal | `message-new-instant` | on | A normal notification arrives. |
| Notification, critical | `dialog-warning` | on | A critical notification arrives. Sounds during Do Not Disturb. |
| Notification dismissed | `kaiki-notification-dismiss` | off | Reserved: nothing fires it yet. |
| Error | `dialog-error` | on | kaikid announces a failed systemd unit. |
| Volume step | `audio-volume-change` | on | A volume key (`kaiki osd volume`), at the new level. Not while muted. |
| Brightness step | `kaiki-brightness-change` | off | A brightness key (`kaiki osd brightness`). |
| USB plugged in / removed | `device-added` / `device-removed` | on | A USB device is plugged in or pulled. See [Devices and power](#devices-and-power). |
| Charger on / off | `power-plug` / `power-unplug` | on | The charger is connected or disconnected. Needs UPower. |
| Battery low / critical | `battery-caution` / `battery-low` | on | The battery drains to 25% / to 12%, once per discharge. Needs UPower. `battery-low` sounds during Do Not Disturb. |
| Screenshot | `screen-capture` | on | A screenshot bind saved a picture. |
| Theme switch | `kaiki-theme-switch` | on | `kaiki theme switch` finished (through kaikid). |
| Hub opens / closes | `window-slide-in` / `window-slide-out` | off | Reserved: nothing fires them yet. |
| Pomodoro ends | `alarm-clock-elapsed` | on | A focus or break interval runs out. |
| Login | `desktop-login` | on | The shell connects to kaikid, once per login session. |
| Logout | `desktop-logout` | off | Reserved: nothing fires it yet. |

Why these defaults: an event is on when it has no other reliable signal or is rare enough to stay pleasant, and off when it fires many times an hour and the screen already shows it. "Reserved" events have a sound in the theme and a switch, so a keybind can already use them with `kaiki sound play <id>`.

## When a sound plays

`internal/sound.Service` applies these in order and reports the outcome (`kaiki sound play` prints it):

1. **The master switch** (`kaiki sound off`): `off`.
2. **The event's switch:** `disabled`. A theme can also disable a sound with a `<name>.disabled` file.
3. **Do Not Disturb:** `dnd`. Only `dialog-warning` and `battery-low` sound through it, as critical popups break through it.
4. **The file:** the first that exists of the machine-local override, the override in `sounds.json` and the theme's file. None: `no-file`, logged once.
5. **Rate limits:** one event sounds at most once per 80 ms (`rate-limited`; a held volume key repeats faster), and at most 4 players run at once (`busy`). A request over a limit is dropped, not queued: a late sound is worse than a missing one.

A notification makes **one** sound. The sender's `suppress-sound` hint silences it; otherwise the app's rule sound plays (`silent` for an app that rings on its own) (see [`notifications.md`](notifications.md)); otherwise the event of its urgency. A muted app, an update to a notification already shown (a download's progress) and a second notification from the same app within 500 ms make none. KaikiDE's own notifications that have their own event sound (theme switch, pomodoro, screenshot) send `suppress-sound`, so they are not doubled.

Playback is `pw-play --volume=<0..1> --media-role=Notification -- <file>`, else `paplay --volume=<0..65536> --property=media.role=event -- <file>`. A player that does not end is stopped after 15 s. kaikid waits for its players before it exits, so a sound that has started is heard to its end.

## Devices and power

kaikid listens for these itself; nothing has to be configured, and neither needs root.

**USB devices** come from the kernel's uevent netlink socket (`internal/platform/uevent`), the one `udevadm monitor --kernel` reads, so no udev rule and no polling is involved.

- **What counts:** one event per physical device (`SUBSYSTEM=usb`, `DEVTYPE=usb_device`, `add` or `remove`), not one per function of it. Root hubs do not count, and neither do devices whose sysfs `removable` attribute is `fixed`: a laptop's built-in Bluetooth adapter re-appears on every rfkill toggle. `unknown` counts, because most hubs do not say.
- **Removal:** a removed device's attributes are gone when its event arrives, so kaikid remembers the devices it counted, starting with those plugged in when it started.
- **Only the kernel is believed:** a message another local process sends to the socket is dropped (its sender is not port 0).
- **One sound per plug:** events of the same kind closer than 300 ms are one sound, since a dock is a hub and everything behind it.
- **Quiet periods:** no device sound for 3 s after kaikid starts, and none from the moment the machine is about to sleep until 3 s after it wakes (logind's `PrepareForSleep`), while the bus enumerates everything again. A burst that begins in a quiet period stays silent to its end.

**The charger and the battery** come from UPower on the system bus (`internal/platform/dbus`):

- `OnBattery` turning true is `power-unplug`, turning false is `power-plug`.
- The display device (UPower's sum of the machine's batteries) gives the battery warnings while it discharges: `battery-caution` at 25% and `battery-low` at 12%, the lines the Waybar battery colours by ([`power.md`](power.md)). UPower's own warning level (`low`, `critical`) triggers the same sounds if it comes first, as it does when UPower judges by the time left.
- **Once per discharge:** a warning is not repeated while the estimate wobbles around its line; it is armed again when the battery charges. Falling straight under 12% makes the `battery-low` sound only.
- **Not at the start:** what kaikid finds when it starts is not news. A restart at 20% is silent, and the next sound is `battery-low` at 12%.
- **Only UPower and logind are believed:** a signal is taken only from the process that owns the service's name on the system bus, since any local process may address a look-alike to kaikid.
- **No battery, no UPower:** a desktop makes none of these sounds. Without UPower (the `upower` package is optional) kaikid says so once in its log.

If the netlink socket or the system bus is not available (a sandbox, a container), kaikid logs one line and runs on without those sounds. The same holds when one of them fails later (the system bus restarted): kaikid does not reconnect, and the sounds come back when it is restarted. Every one of these events has its switch like any other: `kaiki sound event device-added off`.

## The theme lookup

`internal/sound.Finder` follows the [Sound Theme Specification](https://specifications.freedesktop.org/sound-theme/latest/):

- Themes are directories `sounds/<theme>/` under `$XDG_DATA_HOME`, then each of `$XDG_DATA_DIRS`; a relative entry is skipped.
- A name is tried in the theme, then in the themes its `index.theme` lists under `Inherits` (depth first), then in `freedesktop`.
- A name that is found nowhere is cut at its last `-` and tried again: `message-new-instant`, `message-new`, `message`.
- In each directory `<name>.disabled` is checked first and ends the lookup: the sound is off. Then `.oga`, `.ogg`, `.wav`.

Two parts of the specification are left out: per-locale directories, and choosing between output profiles (the directories of an `index.theme` are searched in the order it lists them; a theme without one is searched in `stereo/`).

Following the specification means any theme from a package works with `kaiki sound theme <name>`, and `kaiki-shrine` in `/usr/share/sounds` is available to other applications.

## Settings

`~/.config/kaiki/sounds.json` holds what a config pack may carry (`kaiki pack` exports and applies it as `wm/sounds.json`). Its keys are listed in [`config.md`](config.md#soundsjson), and `kaiki config explain sound` says for each setting and event whether the value is the default, yours, or from `local.json`. Absent keys keep their defaults, and `events` holds only what you changed:

```json
{
  "theme": "kaiki-shrine",
  "volume": 60,
  "enabled": true,
  "events": {
    "desktop-logout": { "enabled": true },
    "screen-capture": { "file": "~/sounds/shutter.oga" }
  }
}
```

- **`volume`** (0–100) is the level of event sounds relative to the sink's volume, which stays yours. The theme's files are level-matched, so there is no per-event volume.
- **`events.<id>.file`** replaces the theme's sound: an absolute or `~/` path ending in `.oga`, `.ogg`, `.wav` or `.flac`. A file that has gone missing falls through to the next source and is logged once. It does not switch the event on: `enabled` is separate.

`~/.config/kaiki/local.json` is the machine-local file that packs never export or overwrite. Its `sounds.events.<id>.file` wins over `sounds.json`, so a personal sound stays on this machine:

```json
{ "sounds": { "events": { "device-added": { "file": "~/sounds/my-usb.oga" } } } }
```

kaikid watches both files and follows them at once. A bad value (a volume out of range, a relative path) is reported in kaikid's log and by `kaiki sound status`, and keeps its default while the rest of the file stays in force, so a typo does not switch sounds back on. A file that is not JSON counts as absent. Neither is written over: `kaiki sound` refuses to change a file until it is repaired.

The spec-native way also works, with no KaikiDE involved: a theme `~/.local/share/sounds/mine/` whose `index.theme` has `Inherits=kaiki-shrine` and one `stereo/device-added.oga`, selected with `kaiki sound theme mine`.

## Commands

```sh
kaiki sound [--json] status                              # the switches and the file each event would play
kaiki sound [--dry-run] on|off                           # the master switch
kaiki sound [--dry-run] volume <0-100>
kaiki sound [--dry-run] theme <name>                     # an installed sound theme
kaiki sound [--dry-run] event <id> on|off
kaiki sound [--dry-run] event <id> file <path|none>      # in sounds.json
kaiki sound [--dry-run] event <id> file <path|none> --local   # in local.json
kaiki sound [--dry-run] play <event>                     # ask kaikid for the sound now
```

The settings commands edit the files and need no kaikid. `play` goes to kaikid, which applies the same rules as for the real event; this is what a keybind calls. The screenshot binds do:

```sh
grim ... && { kaiki sound play screen-capture; wl-copy ...; notify-send -h boolean:suppress-sound:true ...; }
```

## RPC (`kaiki.sock`)

- **`v1/sound.status`** returns `{enabled, theme, volume, events: [{id, label, default, breaks_dnd, enabled, file, source, disabled_by_theme}]}`; `source` is `local`, `config`, `theme` or empty.
- **`v1/sound.set`** takes one change, `{enabled?, volume?, theme?, event?, event_enabled?, event_file?, local?}`, writes the file and returns the new status. A bad value is `invalid params`.
- **`v1/sound.play`** takes `{event, once?}` and returns `{outcome}`: `played`, `off`, `disabled`, `dnd`, `rate-limited`, `busy`, `no-file` or `already-played`. With `once`, the event sounds at most once per login session: kaikid leaves a mark in `$XDG_RUNTIME_DIR/kaiki/`, which goes with the session, so a restarted shell or kaikid stays quiet. The shell sends `desktop-login` this way.

The settings hub will get a Sounds section on top of these calls.

## The bundled theme and `tools/soundgen`

`configs/sounds/kaiki-shrine/` is a complete freedesktop sound theme: `index.theme` (it inherits `freedesktop`) and `stereo/<id>.wav`, 20 files of 16-bit 48 kHz stereo, about 3.5 MB. `make install` copies it to `~/.local/share/sounds/kaiki-shrine`, the package to `/usr/share/sounds/kaiki-shrine`.

**Provenance:** every file is generated by KaikiDE's own `tools/soundgen` from oscillators and filtered noise. There is no recorded or third-party audio; the files are covered by the project's MIT license.

`tools/soundgen` is a small offline renderer in pure Go:

- **`synth`:** enveloped sine and band-limited square oscillators with pitch glides, noise through biquad filters with frequency sweeps, struck-bell partials, and a convolution reverb (computed with an FFT). It is a port of the WebAudio graph of the design demo the theme was approved from, down to the demo's seeded random generator, so grain positions and detunings are the approved ones.
- **`shrine`:** the instruments (suzu, hyōshigi, mokugyo, taiko, bowl and temple bells, paper grains, glitch) and one function per event.
- **Mastering:** each sound is matched by the loudest 50 ms of its mono mix (RMS), not by its peak, to its class: frequent events −30 dBFS, ordinary and rare ones −25, alerts −21 (the battery sounds are alerts). No peak goes above −3 dBFS. The file ends where the tail falls under −60 dBFS, with a 10 ms fade.

`make sounds` renders the theme and writes `sources.sha256`, the hash of every theme file. Two checks keep the committed files honest:

- `make check` (`scripts/tests/run.sh`) verifies the files against `sources.sha256` and that every file is listed.
- A Go test renders the theme again and compares the bytes, so a change to the synthesis without `make sounds` fails. Floating-point results can differ in the last bit between CPU architectures, so the byte comparison runs on `amd64` (what CI uses) and is skipped elsewhere.

To change a sound, edit its function in `tools/soundgen/shrine/sounds.go`, run `make sounds`, and listen to the WAV before committing.
