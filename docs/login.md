# Login screen (`internal/login`, `packaging/sddm/`)

`kaiki login enable` replaces the text login on TTY1 with a graphical one, [SDDM](https://github.com/sddm/sddm), in the look of the active theme. `scripts/install.sh` turns it on: it asks first, `--yes` agrees, `--skip-login` keeps the text login, and a login screen the system already has is left alone. An update never turns it on. By hand:

```sh
kaiki login enable --dry-run   # every command that needs sudo, and what it is for
kaiki login enable             # shows the plan, asks, runs it
kaiki login status
kaiki login disable            # undoes it
```

The change takes effect at the next boot. SDDM's greeter runs on X11, so `sddm` brings `xorg-server` with it; the Hyprland session itself stays on Wayland.

## What it changes

| Path | Change |
|---|---|
| `/var/lib/kaiki/login/` | created, owned by you: the theme's colors, a copy of the wallpaper, and a record of what `enable` did |
| `/etc/sddm.conf.d/kaiki.conf` | created: selects the `kaiki` theme and the X11 greeter |
| `sddm.service` | enabled for the next boot, never started |

- **The bootloader, initramfs and kernel command line are not involved.** SDDM starts after them.
- **A password is always required.** KaikiDE never writes an `[Autologin]` section; `status` tells you when your own SDDM config has one.
- **`enable` refuses** when another display manager is enabled, or when SDDM, its theme or the `hyprland-uwsm` session is missing. It changes nothing then.
- **`disable`** removes the two paths and disables SDDM only if `enable` enabled it. The package stays.

## Following the theme

The greeter runs as the user `sddm` and cannot read your home directory. The `login` theme target therefore writes `theme.conf` (from `sddm-login.conf.tmpl`, which you can override like any template) and the wallpaper to `/var/lib/kaiki/login/` on every theme, wallpaper, font or look change, without `sudo`. The packaged `theme.conf.user` is a symlink to that file; SDDM reads it over the `theme.conf` next to it, which holds Kage's values.

With several users the screen shows the theme of whoever ran `enable` last. `"login": false` under `builtin` in `targets.json` freezes it.

WebP wallpapers need `qt6-imageformats`; without it the background is a flat color.

## Keyboard

Tab moves between the password, the session, the layout and the power buttons; Left and Right step a choice, Enter activates. The greeter takes its keyboard layouts from the system, not from Hyprland: set them with `localectl set-x11-keymap`, for example `localectl set-x11-keymap us,ru`, if your password needs one.

## If it does not work

- **The theme fails to load:** SDDM shows its built-in one, and you can log in as usual.
- **No login screen at all:** press Ctrl+Alt+F3 for a text login (SDDM itself may sit on TTY1 or TTY2), then run `kaiki login disable` and reboot.
- **Hyprland starts without the session you chose:** a TTY1 autostart block from an older KaikiDE is in `~/.bash_profile`; `kaiki deploy apply --with-autostart` updates it.
