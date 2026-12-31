# KaikiDE (`怪奇`)

A desktop environment for **Arch Linux + Hyprland 0.57+ (Lua config)**, inspired by [HyDE](https://github.com/HyDE-Project/HyDE): a complete, themed session built from Waybar, rofi, kitty, Neovim, hyprlock and its own Quickshell panels and notification hub.

![Yomi, the dusk violet theme with its default wallpaper: fastfetch with the theme's logo, kaiki help, and Neovim](docs/media/yomi.webp)

| Kage · settings hub and notifications | Shiro · theme selector |
|---|---|
| ![Kage, the dark monochrome theme: the settings hub next to the notification center](docs/media/kage-hub.webp) | ![Shiro theme, light: the theme selector](docs/media/shiro-themes.webp) |

**In motion.** One switch changes the colors, the wallpaper, the bar and the way windows move, here from Kage to Yomi, Shiro and back:

![Switching from Kage to Yomi, Shiro and back: windows turn to smoke, open like an eye, and fold like paper](docs/media/themes.webp)

| Yomi · the `gaze` animation | Yomi · settings, themes, notifications and apps |
|---|---|
| ![Yomi: a window opens as a great eye, and small eyes follow it as it moves and closes](docs/media/gaze.webp) | ![Yomi: the settings hub, the theme selector switching to Shiro and back, the notification center and the apps hub, one after another](docs/media/hubs.webp) |

<sub>Bundled art and its licenses: [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). Yomi's wallpaper comes from [`kaiki-theme-base`](https://github.com/LapisuZXC/kaiki-theme-base).</sub>

## Why KaikiDE

- **Physics animations out of the box.** Each theme picks its [`hyprimate`](https://github.com/JustinBacher/hyprimate) style; if a Hyprland update breaks the plugin, native animations take over.
- **Safe to try.** Only packages and the login screen change outside your home directory. Starter configs are written only where you have none, a config KaikiDE has to replace is kept next to it as `<file>.kaiki-backup`, your shell rc files change only if you agree, and `kaiki deploy rollback` puts back the files the install wrote. The bootloader, initramfs and `pacman.conf` are never edited; the login screen is undone by one command ([`kaiki login disable`](docs/login.md)), and one you already have is left alone.
- **One set of panels, not a pile of scripts:** themes, wallpapers, animations, fonts, keybinds and clipboard history. One theme switch recolors the whole desktop and [your apps](docs/theme.md), and a theme or a whole setup travels as one archive.

## Themes

| ID | Aesthetic |
|---|---|
| `kage` | Ink black surfaces, stark neutral white accent |
| `yomi` | Twilight violet dusk, pale lavender & rose accents |
| `shiro` | Sumi-e warm washi paper, slate charcoal & cinnabar (light) |

`kage` is built in. The installer brings the other two from [kaiki-theme-base](https://github.com/LapisuZXC/kaiki-theme-base).

More themes: `kaiki theme import https://github.com/LapisuZXC/kaiki-theme-extra` (fan themes). Add-on packs, such as Japanese input with screen OCR or a Neovim config: `kaiki pack list https://github.com/LapisuZXC/kaiki-extra`.

## Install

You need an installed Arch Linux, a regular user with `sudo`, and network access.

```sh
git clone https://github.com/LapisuZXC/KaikiDE.git
cd KaikiDE
./scripts/install.sh --dry-run   # preview every step, change nothing
./scripts/install.sh             # install; optional steps are asked first
```

`sudo` is used only for `pacman` and the login screen; everything else stays in your home directory. The installer asks before turning on the graphical login screen (`--skip-login` keeps the text login, and it then offers to start Hyprland on TTY1 login), setting up your shell, building `hyprimate` (about 130 MB, several minutes) and installing Wine for Windows programs (up to 360 MB; `--skip-wine` leaves it out). With `--yes` it asks nothing, turns the login screen on and leaves your shell files alone unless you add `--with-shell` and `--with-autostart`. Details: [`docs/deploy.md`](docs/deploy.md).

Then reboot and log in on the login screen (session "Hyprland (uwsm-managed)"). With the text login, log in on TTY1 and run `uwsm start hyprland-uwsm.desktop` unless you chose autostart. `SUPER + /` lists every keybind (edit them in `~/.config/hypr/keybinds/`), and `kaiki help` every command.

## Update

```sh
cd KaikiDE
./scripts/update.sh --check   # anything new?
./scripts/update.sh           # pull, reinstall, regenerate the theme
```

Your configs and install-time choices are kept.

## Repair

After a system update the panels can crash or the animations change: Quickshell and hyprimate are tied to the exact version of Qt and Hyprland. KaikiDE notices this and sends a notification with a **Repair** button. When the panels do not start at all, use the terminal:

```sh
./scripts/repair.sh --check    # what is broken?
./scripts/repair.sh            # rebuild or restart it
```

## Uninstall

```sh
kaiki login disable                 # back to the text login
kaiki deploy rollback --all         # undo every install, update and pack; files you changed are kept and listed
systemctl --user disable kaikid.service kaiki-shell.service hypridle.service
sudo pacman -R kaiki-de
rm -rf ~/.config/kaiki ~/.local/state/kaiki ~/.local/share/kaiki ~/.cache/kaiki
```

Theme files written into app configs stay behind; [`docs/deploy.md`](docs/deploy.md#uninstall-and-what-stays-behind) lists them.

Documentation lives in [`docs/README.md`](docs/README.md); how to contribute is in [`CONTRIBUTING.md`](CONTRIBUTING.md). Released under the [MIT License](LICENSE).
