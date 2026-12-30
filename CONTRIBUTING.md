# Contributing to KaikiDE

Thanks for your interest! KaikiDE is a desktop environment for Arch Linux and Hyprland, inspired by HyDE. Before you start, read what it values and promises: [ADR-0008](docs/adr/0008-de-inspired-by-hyde.md). A change is welcome as long as it keeps those values and guarantees.

## What KaikiDE values

When values conflict, the higher one wins:

1. **Looks.** Every visible surface follows the active theme: palette, fonts, radius and motion. Do not hard-code colors or fonts.
2. **Usability.** Every action is reachable from the keyboard, and every keybind has a description. Defaults work on a fresh install. Layouts fit a `1280×720` logical screen.
3. **Customizability.** Settings live in documented files under `~/.config` and survive updates. The settings UI writes those same files.

Two guarantees are never traded away:

- **Safe and reversible.**
  - No `sudo` for user configuration.
  - Defaults are installed only where no file exists.
  - A snapshot is taken before any existing file is written.
  - Every command that deploys, applies or removes something, or that changes notes or a settings file under `~/.config/kaiki`, supports `--dry-run`. `kaiki theme fonts`, `theme ui`, `theme wallpaper` and `assets import` do not have it yet. A momentary action, seen at once and taken back by the opposite one (the Pomodoro timer, caffeine, showing or hiding the clock, Wi-Fi, dismissing a notification), needs none.
  - Shell rc files and session autostart change only when the user asks for that step; `--yes` is not such a request.
  - The bootloader, initramfs, kernel command line and `pacman.conf` are never edited.
  - A feature that changes the system outside the home directory is its own command: it shows its plan first, no installer runs it, and one command undoes it. The login screen is the one exception: the installer turns it on ([ADR-0008](docs/adr/0008-de-inspired-by-hyde.md)).
  - KaikiDE never sets up a session that opens without a password.
- **Responsive.** Interactive surfaces open without visible delay. Memory and CPU stay under measured ceilings.

## Getting started

You need Go (the version is in `go.mod`), `make` and `git`. To run the desktop itself you need Arch Linux with Hyprland 0.57 or newer (Lua config).

```sh
make tools        # install the pinned golangci-lint, go-arch-lint and govulncheck
make check smoke  # vet, lint, architecture lint, QML lint, tests with -race, and a smoke test of the real binaries
make help         # all targets
```

`make check smoke` must pass before you open a pull request; CI runs the same command. Changes to installation or `deploy` should also pass the clean-Arch container check: `./tests/docker/arch-clean/run.sh`.

`make qml-lint`, a part of `make check`, runs `qmllint` over the shell and the login theme. It fails on findings that `tools/qmlcheck/baseline.txt` does not list, such as a mistyped name.
- It needs `qt6-declarative` and `quickshell`. Without them it says `SKIPPED`; the `arch-clean` check in CI always runs it.
- The baseline holds what was there before the check and should only get shorter. After fixing a finding, run `make qml-baseline` and commit the result.
- A new version of Qt can bring new findings. Fix them, or add them with `make qml-baseline` in a pull request of their own.

**Do not test against your own home directory.** For anything that writes configuration, use `--dry-run`, or set `HOME` to an empty temporary directory.

## How the code is organized

- **Overview.** [`docs/architecture.md`](docs/architecture.md) explains the structure; [`docs/README.md`](docs/README.md) maps the modules.
- **Two Go binaries, both built with `CGO_ENABLED=0`:**
  - `kaikid`, the daemon. It owns the domain logic and serves `$XDG_RUNTIME_DIR/kaiki.sock`.
  - `kaiki`, the command-line tool and keyboard TUI.
- **QML shell (`shell/`).** Graphical panels in Quickshell. They only display state and send commands over `kaiki.sock`; business logic stays in Go.
- **Module boundaries.**
  - Domain modules in `internal/<module>/` do not import `internal/app`, which wires them together. One imports another only where `.go-arch-lint.yml` lists it, for example `deploy` the `plugin` validator; a new edge needs a reason.
  - The allowed imports are enforced by `.go-arch-lint.yml`; banned imports are listed under `depguard` in `.golangci.yml`.
- **No grab-bag packages.** Do not add `common`, `util` or `helpers` packages.
- **No needless interfaces.** Add one only when there are two real implementations, or when it wraps external I/O (sockets, processes, D-Bus, Wayland) so it can be faked in tests.

## Code style

- **English everywhere:** code, comments, docs, UI text, logs, errors and commits.
- **Comments explain *why*, not *what*.**
- **Complexity limits come from `.golangci.yml`.** Refactor rather than raise them. A `//nolint` needs the linter name and a reason.
- **Inject dependencies.** Pass time, filesystem paths, `io.Writer`s, processes and sockets as arguments or `Deps`; no hidden global state.
- **Keep files short.** Aim for under about 300 lines, and split files by meaning.

## Tests

- **Write the test first.** A bug fix starts with a failing test.
- **Test from the outside.** Test observable behavior through the external `<pkg>_test` package.
- **No `time.Sleep` for synchronization.** Wait on channels or conditions, or use injected clocks.
- **Compare against literals.** Assertions use literal values, not production constants.
- **Theme lifecycle.** Changes to themes, targets, fonts, cursors or per-theme stores must keep the `import → apply → delete` zero-artifact tests green, and extend them for new artifacts.
- **Critical logic** (WCAG math, atomic apply and rollback, the `hyprimate` ABI check, the `kaiki.sock` contract) gets table-driven tests that cover edge cases.
- **Integration tests** sit next to the code they test, in `*_integration_test.go` behind the `integration` build tag, and their names start with `TestIntegration` (`make test-integration` runs exactly those). Each brings its own bus or socket and never touches the running desktop. CI runs neither them nor `make govulncheck`: run them yourself after a change to D-Bus, notifications or the dependencies.

## Common contributions

- **A theme.** Add a JSON file under `configs/themes/`. Palettes must pass `kaiki theme validate`. See [`docs/theme.md`](docs/theme.md).
- **Theme support for another app.** Prefer a user-level `~/.config/kaiki/targets.json` entry, or a template in `configs/templates/`. Only write a Go target when the app needs live reload or merging into a shared file. See [`docs/theme.md`](docs/theme.md).
- **A default keybind.** Add it to the matching module in `configs/defaults/hypr/keybinds/`, with a `[Group] description`. See [`docs/menu.md`](docs/menu.md).
- **A panel.** Add a QML file under `shell/`, and add an RPC to `kaikid` if it needs data. Protocol changes need golden tests in `internal/protocol`. See [`docs/protocol.md`](docs/protocol.md).

## Assets and licenses

- **Wallpapers, logos, icons and emblems** need a known origin. Record each in `configs/assets/manifest.json` and `THIRD_PARTY_NOTICES.md` with its source URL and author, and its license when it has one. AI-generated art is fine when it is marked as such.
- **Respect the author's terms.** Do not add art whose author forbids redistribution, or that someone asked to take down. Art with unclear terms (fan art, wallpapers from aggregator sites) belongs in a separate theme repository that users import with `kaiki theme import <git-url>`, not in this repository; a wallpaper pack there can add wallpapers to a built-in theme (see `docs/theme.md`). README screenshots and the demo page show a clean install, so they include the art of the theme repositories `install.sh` imports; that art itself is never committed here.
- **Nothing personal:** no home paths, usernames or monitor names.
- **Dependencies and fonts** must be compatible with the MIT license. Bundled art keeps its own terms, recorded in `THIRD_PARTY_NOTICES.md`.

## Docs

- **Update `docs/` with the change.** When you change behavior, a module or a boundary, update `docs/` in the same pull request.
- **`docs/` explains *how* and *why*.** It does not retell the code.
- **Architectural decisions get an ADR** in `docs/adr/`.

## Branches, commits and pull requests

- **Branches.** Work on a branch named `<type>/<short-description>`, for example `fix/keybinds-order`.
- **`main` is protected.** Changes reach it only through a pull request: no direct pushes, no force pushes. A pull request is merged once CI is green: `check` (vet, lint, arch-lint, tests, smoke) and `arch-clean` (a package build and deploy in a clean Arch container).
- **Commits.** Use [Conventional Commits](https://www.conventionalcommits.org/) in the imperative mood, for example `feat(theme): apply targets in parallel`.
- **Discuss big changes first.** For a new feature or an architectural change, open an issue before writing code.
- **Show what you changed.** For visible changes, include a screenshot or a short recording in the pull request.
- **Add a CHANGELOG line.** Every change a user would notice gets a line under `## Unreleased` in `CHANGELOG.md`, in the matching `###` group, in the same pull request. Refactors, tests and CI need none. `make check` fails when the top section is neither `## Unreleased` nor the current `pkgver`.

## Versions

- **A version is a tag on `main`,** `v<major>.<minor>.<patch>`; `main` between tags is the next version in progress. How to cut one: [`docs/release.md`](docs/release.md).
- **Numbers.** While KaikiDE is `0.x`, a fix bumps the last number (`0.1.1`) and a feature or a breaking change bumps the middle one (`0.2.0`).
- **Builds from a checkout carry their commit.** `scripts/version.sh` gives `0.1.0` on the tag, `0.1.0.r5.gbdc695d` five commits later and `.dirty` with uncommitted edits; `make build`, `install.sh` and `kaiki version` use it, so two builds with different code never share a version.

## Reporting bugs and security issues

- **Bugs.** Use the issue templates. Include the output of `kaiki diag health`; its first line names the `kaiki` version.
- **Security issues.** Do not open a public issue; follow [`SECURITY.md`](SECURITY.md).

By contributing you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).
