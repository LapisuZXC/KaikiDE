# KaikiDE (`怪奇`)

A Hyprland desktop for Arch Linux where one switch changes the colors, the wallpaper, the bar and the way windows move.

![Switching between three themes: windows turn to smoke, open like an eye, and fold like paper](docs/media/themes.webp)

| Windows that watch you | Settings, themes, notifications and apps |
|---|---|
| ![A window opens as a great eye, and small eyes follow it as it moves and closes](docs/media/gaze.webp) | ![The settings, the theme picker, the notifications and the open apps, one after another](docs/media/hubs.webp) |

<sub>Art and its licenses: [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md); the violet theme's wallpaper comes from [the themes repository](https://github.com/LapisuZXC/kaiki-theme-base). Inspired by [HyDE](https://github.com/HyDE-Project/HyDE); the window effects run on [this Hyprland plugin](https://github.com/JustinBacher/hyprimate).</sub>

## Why KaikiDE

- **Every theme moves differently.** Windows turn to smoke, look back at you or fold like paper. If a system update breaks the effects, plain animations take over.
- **No config files to edit.** Wallpapers, animations, fonts, sounds and notifications are set from one window, and a theme recolors [your apps](docs/theme.md) too.
- **Safe to try.** You can preview the install, your own configs are kept, and it can be [undone](#uninstall).

## Install

You need Arch Linux on x86_64, a regular user with `sudo`, and network access. Hyprland (0.57 or newer) is installed for you.

```sh
git clone https://github.com/LapisuZXC/KaikiDE.git
cd KaikiDE
./scripts/install.sh --dry-run   # preview the steps, change nothing
./scripts/install.sh             # install; asks before every optional step
```

- **What it changes.** `sudo` is used only for packages and the login screen. If a config of yours has to be replaced, the original stays next to it as `<file>.kaiki-backup`.
- **Already on Hyprland?** Your `hyprland.lua` is left alone, so KaikiDE's keybinds and window settings are not added. To get them, rename that file before you install.
- **Optional steps:** the login screen, shell setup, window effects and Windows programs. With `--yes` it asks nothing and does all of them except the shell setup. A login screen you already have is left alone. [Sizes and flags](docs/deploy.md).

Then reboot and pick "Hyprland (uwsm-managed)" on the login screen. If you kept the text login, run `uwsm start hyprland-uwsm.desktop` after logging in.

`SUPER + /` shows every keybind.

## More themes and add-ons

Three themes come with the install: dark monochrome, violet dusk and light paper. There are also [fan themes](https://github.com/LapisuZXC/kaiki-theme-extra) and [add-ons](https://github.com/LapisuZXC/kaiki-extra), such as Japanese input or a Neovim setup.

## Update

In the `KaikiDE` folder:

```sh
./scripts/update.sh --check   # anything new?
./scripts/update.sh           # update; your configs and choices are kept
```

## Repair

A system update can break the panels or the window effects. KaikiDE notices and shows a notification with a **Repair** button. If the panels do not start at all, use the terminal, in the `KaikiDE` folder:

```sh
./scripts/repair.sh --check   # what is broken?
./scripts/repair.sh           # fix it
```

## Uninstall

```sh
kaiki login disable                 # back to the text login
kaiki deploy rollback --all         # undo every install and update; files you changed are kept
systemctl --user disable kaikid.service kaiki-shell.service hypridle.service
sudo pacman -R kaiki-de
rm -rf ~/.config/kaiki ~/.local/state/kaiki ~/.local/share/kaiki ~/.cache/kaiki
```

App settings written by a theme stay. To get yours back, rename the `.kaiki-backup` files; [the full list](docs/deploy.md#uninstall-and-what-stays-behind).

[Documentation](docs/README.md) · [Contributing](CONTRIBUTING.md) · [MIT License](LICENSE)
