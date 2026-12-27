# The repositories around KaikiDE

KaikiDE works alone. The other repositories add to it, and none of them depends on another one.

```mermaid
flowchart LR
    Base["kaiki-theme-base\nwallpaper pack for yomi"] -->|"install.sh: kaiki theme import"| Core["KaikiDE"]
    Fan["kaiki-theme-extra\nfan themes"] -.->|"kaiki theme import"| Core
    Extra["kaiki-extra\npacks and plugins"] -.->|"kaiki pack apply --pack"| Core
```

Solid: part of a clean install. Dotted: only when the user asks for it.

| Repository | Holds | Needs from KaikiDE | Who needs it |
|---|---|---|---|
| [`KaikiDE`](https://github.com/LapisuZXC/KaikiDE) | the core, the shell, the themes `kage`, `shiro` and `yomi` with a free wallpaper each | | all of the others |
| [`kaiki-theme-base`](https://github.com/LapisuZXC/kaiki-theme-base) | `yomi/`: a wallpaper pack | the built-in theme `yomi`; `kaiki theme import` | `scripts/install.sh` imports it (`--skip-theme-repos` leaves it out; a failed import does not stop the install) |
| [`kaiki-theme-extra`](https://github.com/LapisuZXC/kaiki-theme-extra) | the themes `miku`, `kasane-teto`, `red-priest` | `kaiki theme import`; fonts and the Bibata cursor of the base packages | nothing |
| [`kaiki-extra`](https://github.com/LapisuZXC/kaiki-extra) | the packs `jp` and `nvim` | the pack format 2; for `jp` also plugins with `api: 2` | nothing |

## Packages

The core's own are in `internal/deploy/core_packages.go` and `packaging/PKGBUILD`. A pack lists its packages in `packages/pkg_user.lst` (official repositories) and `packages/pkg_aur.lst`; KaikiDE shows them and never installs them by itself. The full list per pack is in the README of [`kaiki-extra`](https://github.com/LapisuZXC/kaiki-extra#dependencies).

| What | Beyond the core's packages |
|---|---|
| `kaiki-theme-base` | none |
| `kaiki-theme-extra` | none: a theme brings its font and cursor along or uses one of the core's |
| `kaiki-extra`: `jp` | `fcitx5-im`, `fcitx5-mozc`, `tesseract`, `tesseract-data-jpn`, `tesseract-data-jpn_vert`, `jq`, `foliate`, `mcomix` (AUR); optional `tesseract-data-eng` |
| `kaiki-extra`: `nvim` | `ripgrep`, `fd`, `lazygit`, `tree-sitter-cli` |

## What a change here can break there

- **Theme schema, or the id of a built-in theme:** both theme repositories ([`theme.md`](theme.md)).
- **Pack format:** `kaiki-extra` ([`deploy.md`](deploy.md#pack-format)).
- **Plugin manifest, or the names a panel gets in `kaiki`:** the `screen-ocr` plugin of the `jp` pack ([`plugins.md`](plugins.md)).
- **Address of `kaiki-theme-base`:** `THEME_REPOS` in `scripts/install.sh`.
