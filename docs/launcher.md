# The launchers (`internal/launcher`, `shell/Launcher.qml`)

KaikiDE has two launchers. The theme names one, and the user can choose the other for it ([ADR-0016](adr/0016-eye-launcher-beside-rofi.md)):

- **rofi**, for a theme that names none: a list, themed by KaikiDE.
- **The eyes:** every application is an eye over the blurred desktop. All of them look at the one you choose.

```sh
kaiki theme ui set --launcher=eyes    # for the active theme; or Settings, Desktop, Launcher
kaiki theme ui reset launcher         # what the theme names
kaiki ui launcher                     # opens the one of the theme, or closes it
kaiki ui --mode=pretty launcher       # the eyes, whatever was chosen
kaiki ui --mode=fast launcher         # rofi, whatever was chosen
```

A theme names its launcher in `"ui": {"launcher": "eyes"}`; Yomi has the eyes. A choice of your own is kept per theme in `ui.json` ([`theme.md`](theme.md#per-theme-look-uijson)) and comes back with the theme.

The launcher button of the bar and `SUPER + A` run `kaiki ui launcher`. When kaikid or the shell is not running, it opens rofi, unless `--mode=pretty` asked for the eyes alone. A `hyprland.lua` and a Waybar config from before 0.7 call rofi themselves and are not changed by an upgrade: put `kaiki ui launcher` there. `kaiki theme ui status` and the settings hub name such files while the eyes are in force. After an upgrade restart kaikid and the shell (`systemctl --user restart kaikid kaiki-shell`): a shell from before the eyes takes the call and opens nothing.

The eyes start applications only. To run a command, open rofi with `kaiki ui --mode=fast launcher`.

## Keys

| Key | Does |
|---|---|
| any letter | searches: names first, then what else the entry says of itself (from three letters on); one or two letters look where words start. Text typed on the other of the English and Russian layouts is understood |
| arrows | the nearest eye in that direction; over the side, the next page |
| `Tab`, `Shift + Tab` (`Ctrl + N`, `Ctrl + P`) | the next and the previous application, over the pages too; in a search, the next best match |
| `Enter` | starts the chosen one |
| `Page Down`, `Page Up`, `Ctrl + →`, `Ctrl + ←` | turn the page |
| `Home`, `End`, `Alt + 1` to `Alt + 9` | the first page, the last, or that one |
| `Esc` | clears the search, then closes |

With the pointer: a click on an eye or its name starts it, the sides of the screen and the dots below turn the page, the wheel does too, and a click on nothing closes. The pointer chooses nothing until it moves.

## Your own order, marks and lines

`~/.config/kaiki/launcher.json`, edited by hand ([`config.md`](config.md#launcherjson)). `kaiki launcher list` prints the ids in their order.

```json
{
  "first": ["firefox", "kitty", "thunar"],
  "hidden": ["avahi-discover", "bssh", "bvnc"],
  "marks": {
    "my-game": "trophy",
    "my-tool": [
      "...........", "..#######..", "..#.....#..", "..#.###.#..", "..#.#.#.#..", "..#.###.#..",
      "..#.....#..", "..#######..", "....###....", "..#######..", "..........."
    ]
  },
  "lines": [
    { "weight": 5, "lines": ["What do you need?", "Do you need something again?"] },
    { "weight": 1, "lines": ["Nobody needs this."] }
  ]
}
```

- **The order never changes by itself**, such as by how often something is used: an eye is found by where it is. Without `first` it goes by kind (browsers, terminals, files, editors, messengers and so on) and then by name.
- **A mark** is a drawing in the same cells the eye is made of. Applications KaikiDE knows have one of their own, others that of their category. `kaiki launcher marks` prints the names.
- **The line** is drawn anew at each opening: a branch by its weight, then its first line three times out of five or one of the others.

## Where things are

- **`internal/launcher`** reads the desktop entries of `$XDG_DATA_HOME` and `$XDG_DATA_DIRS`, follows `NoDisplay`, `Hidden`, `OnlyShowIn`, `NotShowIn` and `TryExec`, and translates names by the locale. It starts an entry by its id through Hyprland, as a keybind does: the program belongs to neither kaikid nor the shell, and a restart of either closes nothing. Entries for a terminal open in kitty.
- **`shell/Launcher.qml`** opens the window, asks kaikid and hands the chosen eye over. `LauncherSeats.qml` knows who sits where, `LauncherMotion.qml` moves the eyes, `LauncherFinder.qml` searches, `LauncherPlaces.qml` has the places, `LauncherKeys.qml` the keys.
- **`shell/shaders/eye.frag`** draws an eye with the ink, the paper and the cells of `gaze` ([`anim.md`](anim.md)), which are the same in every theme. The veil, the names and the search box follow the theme. A change goes into the `.frag` and through `make shaders`.
- **It is two windows,** so that the window animation plays for the launcher as for any other, whatever the style. The effects of hyprimate skip a window with blur, so the blur is in a window of its own, the veil, below the eyes. `animations.lua` has their rules (`internal/anim/launcher_lua.go`): floating, pinned, over the whole screen. It also brings the launcher back when a key for windows, such as `SUPER + V`, takes it out of its place. kaikid renews an `animations.lua` without these rules when it starts.
- **Styles.** `paper` and `cloth` do not take the launcher, and it fades. All others need the plugin with our patch: after an upgrade run `kaiki anim rebuild-hyprimate` ([`anim.md`](anim.md#reproducible-user-space-build)).
- **A panel of KaikiDE that opens closes the launcher:** a hub, the theme switcher, the notifications or the window of a plugin. The launcher closes nothing.
- **The handover** is for windows that open with `gaze`: the eye shuts on its way to the new window, where the great eye opens. It waits a second and a half for a window. With another animation the eye shuts where it is.
- **Motion** follows the intensity of the animations: `reduced` leaves out what the eyes do by themselves, `minimal` does not animate. When everything has come to rest, no frame is drawn.
- **A theme with `"oddities": true`** has one eye that looks at you, and not at what you choose.
