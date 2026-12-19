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

`scripts/showcase/showcase.sh shots` records `docs/media/<theme>.webp` sources on a live KaikiDE session. It switches through the built-in themes with their built-in wallpapers on an empty workspace (`--workspace N`), opens neutral windows (Neovim, `kaiki help`, fastfetch without the `user@host` line), takes one screenshot per theme into `~/.cache/kaiki/showcase/`, and restores the theme, wallpaper, Do Not Disturb and workspace on exit. Convert to WebP before committing, for example `magick kage.png -strip -quality 88 docs/media/kage.webp`.

The `gif` mode records a theme switch through OBS (WebSocket server on, a screen capture scene; password from `--password-file` or `$OBS_WS_PASSWORD`). `make showcase-test` tests its OBS client.
