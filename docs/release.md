# Releases and packaging

KaikiDE is released as a source tarball on GitHub. It is installed from a checkout with `scripts/install.sh`, which builds `packaging/PKGBUILD` locally. KaikiDE is not published to the AUR. An installed KaikiDE is updated from the same checkout with `scripts/update.sh` (see the README), which pulls `--ff-only` and reruns `install.sh` with the install-time choices kept.

## The source tarball

`packaging/PKGBUILD` always builds from `KaikiDE-<pkgver>.tar.gz`, made by [`scripts/source-tarball.sh`](../scripts/source-tarball.sh). The tarball holds every file git tracks or would track (ignored files are left out) and is reproducible: fixed file order, owner and mtime, gzip without a timestamp.

- **From a checkout** (`scripts/install.sh`, the clean-Arch test): the script tars the working tree, uncommitted edits included, into `packaging/`, and `makepkg` runs with `SRCDEST=packaging/`. The in-tree `PKGBUILD` has `sha256sums=('SKIP')` because this tarball changes with every edit.
- **From a release:** the `source` URL points at the release asset, and `SHA256SUMS` on the release holds its checksum.

`check()` runs `go test ./...`, so a package never builds from a tree whose tests fail.

## Versions

A release is a tag `v<pkgver>` on `main`; `pkgver` in `packaging/PKGBUILD` is the version of the last or next release. Every other build carries its commit, from [`scripts/version.sh`](../scripts/version.sh):

| Build | Version |
|---|---|
| exactly the tag `v0.1.0`, no local edits | `0.1.0` |
| 5 commits after `v0.1.0`, at commit `bdc695d` | `0.1.0.r5.gbdc695d` |
| the same with uncommitted edits | `0.1.0.r5.gbdc695d.dirty` |
| before the first tag | `0.0.0.r<commits>.g<hash>` |

- `make build` (and so `make install`) links it into `kaiki version` and `kaikid version`.
- `scripts/install.sh` builds the package with it: it copies `PKGBUILD` with that `pkgver` into a scratch directory and names the tarball after it (`KAIKI_PKGVER`), so `packaging/` is left untouched. pacman orders these versions: `0.1.0` < `0.1.0.r5.g…` < `0.2.0`.
- `kaiki diag health` shows it on its first line, for bug reports.
- Without git (a release tarball) the script prints `pkgver`.

## The changelog

`CHANGELOG.md` is written by hand. A change a user would notice adds a line under `## Unreleased` in the same pull request (see `CONTRIBUTING.md`). `make check` runs `scripts/check-changelog.sh`: the top section must be `## Unreleased` or `## <pkgver>`, and there is at most one `## Unreleased`.

## Cutting a release

1. Set `pkgver` in `packaging/PKGBUILD` (and reset `pkgrel=1`).
2. Rename `## Unreleased` in `CHANGELOG.md` to the version; the release notes are that section.
3. Merge to `main`, then push a tag `v<pkgver>`.
4. Right after the tag, add an empty `## Unreleased` at the top of `CHANGELOG.md` for the next version.

The [`release`](../.github/workflows/release.yml) workflow then:

1. runs `make check smoke`;
2. fails if the tag does not match `pkgver`, or if the top `CHANGELOG.md` section is not a non-empty `## <pkgver>` (`scripts/check-changelog.sh --release`);
3. builds the tarball and `SHA256SUMS`;
4. builds the package from that tarball, with its real checksum, in a clean `archlinux:base-devel` container;
5. publishes the release with the tarball and `SHA256SUMS`.

## README screenshots

`scripts/showcase/showcase.sh` records the media in an isolated, nested session, so nothing of the running desktop gets into a frame. It deploys KaikiDE into a throwaway `HOME`, starts its own Hyprland as a fullscreen window on an empty workspace (`--workspace N`) with its own runtime dir, D-Bus session, kaikid, Quickshell (with its notification hub) and Waybar, and runs in its own user, PID and mount namespaces so kaiki's reload signals stay inside. Only the built-in theme and those of `kaiki-theme-base`, imported from GitHub, exist there, and the only notifications are the ones the script sends. Run `make build` first; output goes to `~/.cache/kaiki/showcase/` (`--out DIR`).

- `shots`: three 1280×720 screenshots for each of `kage`, `yomi` and `shiro`: windows (Neovim, `kaiki help`, fastfetch without the `user@host` line), the settings hub with the notification center, and the theme selector.
- `gif`: OBS recordings of theme switches and of a tour of the panels (WebSocket server on, a screen capture scene; password from `--password-file` or `$OBS_WS_PASSWORD`). `make showcase-test` tests its OBS client.
- `page`: a demo page (`page/index.html`) with WebP copies of everything in the output dir.
- `hold`: starts the session and waits, writing its environment to `session.env`, for debugging the scene.

The README uses `yomi`, `kage-hub` and `shiro-themes`; convert them before committing, for example `magick yomi.png -strip -quality 88 docs/media/yomi.webp`.
