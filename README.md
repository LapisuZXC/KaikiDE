# KaikiDE (`怪奇`)

A desktop environment for **Arch Linux + Hyprland 0.57 (Lua config)**, inspired by [HyDE](https://github.com/HyDE-Project/HyDE). It installs a complete, themed session built from established tools (Waybar, rofi, SwayNC, kitty, hyprlock) and manages it with a CGO-free Go core (`kaiki`, `kaikid`) and a Quickshell QML shell.

![Kage, the dark monochrome theme: kaiki help, fastfetch with the theme's logo, and Neovim](docs/media/kage.webp)

| Yomi · configuration hub and notifications | Shiro · theme selector |
|---|---|
| ![Yomi theme with its default wallpaper from kaiki-theme-base: the configuration hub next to the notification center](docs/media/yomi-hub.webp) | ![Shiro theme, light: the theme selector](docs/media/shiro-themes.webp) |

<sub>Wallpapers and fastfetch logos are bundled art with their own licenses: see [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).</sub>

## Why KaikiDE

If you like HyDE, three things set KaikiDE apart:

- **Physics animations out of the box.** The installer builds the [`hyprimate`](https://github.com/JustinBacher/hyprimate) plugin, and each theme picks the animation style. When a Hyprland update breaks the plugin's ABI, the session falls back to native animations instead of failing.
- **Safe to try.** Nothing outside your home directory changes except packages. Your existing configs are never overwritten, your shell rc files change only if you agree, and `kaiki deploy rollback` restores the snapshot taken before the install. No bootloader, display manager or `pacman.conf` edits.
- **One daemon, own panels.** Theme switching, wallpapers, animations, fonts, the keybind reference and clipboard history are Quickshell panels fed by `kaikid`, not a collection of scripts.

What the project values, in order: **looks**, **usability**, **customizability**, without trading safety or responsiveness ([ADR-0008](docs/adr/0008-de-inspired-by-hyde.md)).

## Highlights

- **Three original themes (`kage`, `yomi`, `shiro`):** WCAG-checked dark and light palettes, CC0/CC-BY wallpapers with no AI art, per-theme fonts, cursors, desktop clock styles and animation presets.
- **Live theming of 18 targets at once:** Hyprland, hyprlock, Waybar, SwayNC, rofi, kitty, tmux, Neovim, Starship, GTK 3/4, Qt5/Qt6/KDE, Fontconfig, Obsidian, Firefox (via `pywalfox`), Chromium, Telegram, Zathura/swayimg/mpv and wallpapers. Add your own apps in `~/.config/kaiki/targets.yaml` and override any template in `~/.config/kaiki/templates/`.
- **Panels and a keyboard fallback:** `kaiki ui <panel>` opens the Quickshell panel and falls back to a terminal UI when Quickshell is not running.
- **Shareable themes and config packs:** `kaiki theme export/import` moves a theme with its wallpapers, fonts and cursors as one archive; `kaiki pack export/apply` moves your whole setup (themes, Hyprland overrides, app templates) to another machine.

## Built-in Themes

| ID | Label | Variant | Aesthetic |
|---|---|---|---|
| `kage` | Kage · Obsidian Monochrome | `dark` | Ink black surfaces, stark neutral white accent |
| `yomi` | Yomi · Noctara Dusk | `dark` | Twilight violet dusk, pale lavender & rose accents |
| `shiro` | Shiro · Ink Wash | `light` | Sumi-e warm washi paper, slate charcoal & cinnabar |

More art lives in theme repositories, apart from KaikiDE because it comes from third parties:

- [`kaiki-theme-base`](https://github.com/LapisuZXC/kaiki-theme-base) adds Yomi's default wallpaper; the installer imports it.
- [`kaiki-theme-extra`](https://github.com/LapisuZXC/kaiki-theme-extra) holds fan themes (Hatsune Miku, Kasane Teto, Red Priest). Import it yourself with `kaiki theme import https://github.com/LapisuZXC/kaiki-theme-extra`, or pass `--theme-repo=` that URL to the installer.

## Quick Install (Arch Linux)

```sh
git clone https://github.com/LapisuZXC/KaikiDE.git
cd KaikiDE
./scripts/install.sh             # builds packaging/PKGBUILD + deploys base configs (with snapshot rollback)
./scripts/install.sh --dry-run   # preview package & deploy steps without modifying files
```

At the end the installer offers to build the `hyprimate` physics animation plugin in user space. The build downloads about 130 MB and takes several minutes. Skip it with `--skip-hyprimate`; native Hyprland animations are used until you run `kaiki anim build-hyprimate`.

### What the install changes

- **Packages:** `kaiki-de` and its dependencies via `pacman`. This is the only step that uses `sudo`.
- **Configs:** starter configs (Hyprland, Waybar, kitty, tmux, keybind modules) are written only where you have no file yet. Generated theme files go to `~/.config/kaiki/generated/`. A snapshot is taken first, and `kaiki deploy apply` shows the plan and asks before writing.
- **Shell, only if you agree:**
  - `--with-shell` clones `~/.oh-my-bash` and adds a fenced block to `~/.bashrc`.
  - `--with-autostart` adds a TTY1 Hyprland autostart block to `~/.bash_profile`.
  - Without autostart, start the session with `uwsm start hyprland-uwsm.desktop` or from your display manager.
- **User services:** `kaikid`, `kaiki-shell` and `hypridle` are enabled with `systemctl --user`.
- **Theme repositories:** `kaiki-theme-base` is imported from GitHub (`--skip-theme-repos` to skip). Its wallpaper goes to `~/.local/share/kaiki/wallpapers/yomi/`.
- **Optional:** the `hyprimate` build in `~/.local/share/kaiki/hyprimate/`.

### Update

```sh
cd KaikiDE
./scripts/update.sh --check      # is there anything new? (exit 10 when there is)
./scripts/update.sh              # pull, rebuild the package, redeploy, regenerate the theme
```

The update pulls the branch you cloned with `--ff-only` and refuses when the checkout has uncommitted changes or local commits. It then runs `install.sh` with your install-time choices kept (the shell, autostart and hyprimate steps are skipped) and regenerates the active theme. Like the install, deploy writes starter configs only where you have none, so configs you already have are not replaced.

### Uninstall

```sh
kaiki deploy rollback               # restore the files of the latest deploy snapshot (repeat for older ones)
systemctl --user disable kaikid.service kaiki-shell.service hypridle.service
sudo pacman -R kaiki-de
rm -rf ~/.config/kaiki ~/.local/share/kaiki ~/.cache/kaiki   # theme state, snapshots, hyprimate build
```

### Default keybinds

`SUPER + /` opens the full reference, generated from the live binds. The essentials:

| Keys | Action |
|---|---|
| `SUPER + Return` / `D` / `E` | Terminal (kitty) / app launcher (rofi) / file manager (Thunar) |
| `SUPER + Q` / `V` / `F` | Close / float / fullscreen the window (`SHIFT + F` maximizes) |
| `SUPER + arrows` | Focus; with `CTRL` move, with `CTRL + SHIFT` swap, with `ALT` resize |
| `SUPER + 1…0` | Workspace 1–10; with `SHIFT` move the window there |
| `SUPER + S` | Scratchpad; `SUPER + SHIFT + S` sends the window there |
| `Print` or `SUPER + P` | Screenshot of an area (`SHIFT` for the full screen), saved to `~/Pictures/Screenshots` and copied |
| `SUPER + SHIFT + T` / `W` | Theme switcher / wallpaper and settings hub |
| `SUPER + SHIFT + V` / `C` | Clipboard history / calendar and Pomodoro |
| `SUPER + L` / `M` / `N` | Lock / power menu / notifications |

Keybinds live in one Lua module per group in `~/.config/hypr/keybinds/`; edit them there.

### Everyday Commands

```sh
kaiki help                        # every command with one line each
kaiki theme switch [kage|yomi|shiro|next|prev]
kaiki theme wallpaper [next|prev]
kaiki theme export <id> [out.kaiki-theme.tar.gz]
kaiki theme import <archive|dir|git-url> [--force] [--as=<new-id>]
kaiki pack export <dir|out.kaiki-pack.tar.gz> [--only=themes,wm,apps,packages]
kaiki pack apply [--dry-run] [--only=...] <dir|archive.kaiki-pack.tar.gz>
kaiki deploy status
kaiki deploy rollback
kaiki diag health
```

## Development & Verification

```sh
make build       # CGO_ENABLED=0 build of bin/kaiki and bin/kaikid
make test        # go test -race ./...
make lint        # golangci-lint
make arch-lint   # module boundary check (.go-arch-lint.yml)
make check smoke # full pre-commit check + live binary/IPC smoke test
./tests/docker/arch-clean/run.sh  # clean Arch container build & deploy verification
```

Documentation lives in [`docs/README.md`](docs/README.md); how to contribute is in [`CONTRIBUTING.md`](CONTRIBUTING.md) (agents also read [`AGENTS.md`](AGENTS.md)). Released under the [MIT License](LICENSE).
