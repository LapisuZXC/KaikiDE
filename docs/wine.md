# Windows programs (`internal/wine`)

`kaiki wine` prepares [Wine](https://www.winehq.org/), so that an `.exe` or `.msi` opens with a double click and without setup dialogs.

`install.sh` does this by default; `--skip-wine` declines it, and `update.sh` never adds it ([ADR-0015](adr/0015-wine-by-default.md)). By hand:

```sh
sudo pacman -S --needed wine wine-mono wine-gecko winetricks gamescope
kaiki wine setup --dry-run   # the plan
kaiki wine setup             # creates ~/.wine: some 20 seconds, about 450 MB
kaiki wine status
kaiki wine driver x11        # when a program misbehaves on Wayland; `driver wayland` goes back
kaiki wine reset             # moves ~/.wine aside to start over; deletes nothing
```

**A kernel from outside Arch's repositories:** `wine` depends on `NTSYNC-MODULE`, which Arch's own kernels provide. Without it `pacman` would install the `linux` package beside your kernel, so `install.sh` skips Wine and tells you. Read what `pacman` lists before you run the command above.

**Wine is not a sandbox.** A Windows program can read and change every file you can. Run only programs you trust.

## Whose `~/.wine` it is

- **Only a prefix KaikiDE created is ever changed.** `setup` marks it with `~/.wine/kaiki.json`. The mark lives inside the prefix, so it goes where the prefix goes and never speaks for another one.
- **A `~/.wine` that was there before is left alone.** `setup` says so and succeeds; `driver` and `reset` refuse.
- **An interrupted `setup` can be repeated.** Until its last step the mark says `pending`, and `status` tells you to run it again.
- **`reset` refuses while a Windows program runs.** The old prefix stays next to the new one as `~/.wine.kaiki-<time>`; delete it yourself when you no longer need its programs.

KaikiDE uses `~/.wine` and not a directory of its own, because that is the prefix a double click and a plain `wine` use.

## Size and fonts

- **DPI follows the monitor.** Neither of Wine's display drivers scales a program by itself, so at scale 1.5 it would be a third too small. `kaikid` sets the DPI to 96 × the scale of the focused monitor at login, and `setup` does it right away in a running session. `install.sh` cannot: it often runs on a TTY, where no monitor has a scale yet.
- **Your own DPI stays.** Once the value is not the one KaikiDE set (you changed it in `winecfg` → Graphics), it is left alone. Wine has one DPI for all monitors: with different scales it fits the one that had the focus at login.
- **Japanese has a font.** Wine looks for its fallbacks under their Windows names, such as MS UI Gothic, and draws boxes when they are missing. `setup` points those names, and a few common ones such as Segoe UI and Lucida Console, at Noto Sans CJK. Wine uses that only while the real font is missing, so fonts you install later win.

`kaiki diag health` warns when a setup was not finished or the packages are gone. Not having Wine is no problem.

## Why Wayland comes first

Wine tries X11 first by default. Over XWayland it asks for fullscreen before the window is shown, and Hyprland 0.57 reads such requests only afterwards: a program that opens fullscreen gets tiled, with gaps and a border. With Wine's Wayland driver the same programs fill the screen, and a program that asks for a lower resolution gets it. X11 stays second in the order, and a program with trouble on Wayland may do better with `kaiki wine driver x11`.

While a fullscreen window is in view, popups wait in the hub ([`notifications.md`](notifications.md)) and the screen does not lock. This holds for every program, not only Windows ones.

`tools/winprobe` is the test program behind this. Built for Windows it fills the screen with a frame of known colors; built for Linux it checks a screenshot of that:

```sh
GOOS=windows GOARCH=386 go build -o winprobe.exe ./tools/winprobe
wine winprobe.exe -seconds 10            # -late, -hide-cursor, or -width 1280 -height 720
go run ./tools/winprobe screenshot.png
```

32-bit programs need no `multilib`: Arch builds Wine in its WoW64 mode.
