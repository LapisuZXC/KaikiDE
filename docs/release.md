# Releases and packaging

KaikiDE is released as a source tarball on GitHub. It is installed from a checkout with `scripts/install.sh`, which builds `packaging/PKGBUILD` locally. KaikiDE is not published to the AUR.

## The source tarball

`packaging/PKGBUILD` always builds from `KaikiDE-<pkgver>.tar.gz`, made by [`scripts/source-tarball.sh`](../scripts/source-tarball.sh). The tarball holds every file git tracks or would track (ignored files are left out) and is reproducible: fixed file order, owner and mtime, gzip without a timestamp.

- **From a checkout** (`scripts/install.sh`, the clean-Arch test): the script tars the working tree, uncommitted edits included, into `packaging/`, and `makepkg` runs with `SRCDEST=packaging/`. The in-tree `PKGBUILD` has `sha256sums=('SKIP')` because this tarball changes with every edit.
- **From a release:** the `source` URL points at the release asset, and `SHA256SUMS` on the release holds its checksum.

`check()` runs `go test ./...`, so a package never builds from a tree whose tests fail.

## Cutting a release

1. Set `pkgver` in `packaging/PKGBUILD` (and reset `pkgrel=1`).
2. Rename `## Unreleased` in `CHANGELOG.md` to the version; the release notes are that section.
3. Merge to `main`, then push a tag `v<pkgver>`.

The [`release`](../.github/workflows/release.yml) workflow then:

1. runs `make check smoke`;
2. fails if the tag does not match `pkgver`;
3. builds the tarball and `SHA256SUMS`;
4. builds the package from that tarball, with its real checksum, in a clean `archlinux:base-devel` container;
5. publishes the release with the tarball and `SHA256SUMS`.

## README screenshots

`scripts/showcase/showcase.sh` records the media in an isolated, nested session, so nothing of the running desktop gets into a frame. It deploys KaikiDE into a throwaway `HOME`, starts its own Hyprland as a fullscreen window on an empty workspace (`--workspace N`) with its own runtime dir, D-Bus session, kaikid, Quickshell, SwayNC and Waybar, and runs in its own user, PID and mount namespaces so kaiki's reload signals stay inside. Only the built-in themes and wallpapers exist there, and the only notifications are the ones the script sends. Run `make build` first; output goes to `~/.cache/kaiki/showcase/` (`--out DIR`).

- `shots`: three 1280×720 screenshots per built-in theme: windows (Neovim, `kaiki help`, fastfetch without the `user@host` line), the configuration hub with the notification center, and the theme selector.
- `gif`: OBS recordings of theme switches and of a tour of the panels (WebSocket server on, a screen capture scene; password from `--password-file` or `$OBS_WS_PASSWORD`). `make showcase-test` tests its OBS client.
- `page`: a demo page (`page/index.html`) with WebP copies of everything in the output dir.
- `hold`: starts the session and waits, writing its environment to `session.env`, for debugging the scene.

The README uses `kage`, `yomi-hub` and `shiro-themes`; convert them before committing, for example `magick kage.png -strip -quality 88 docs/media/kage.webp`.
