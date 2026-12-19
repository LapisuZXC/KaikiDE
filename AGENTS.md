# Agent guide: KaikiDE (`怪奇`)

KaikiDE is a desktop environment for **Arch Linux + Wayland + Hyprland 0.57+ (Lua config)**, inspired by HyDE. It has a CGO-free Go core (`kaiki`, `kaikid`) and a Quickshell QML shell (`shell/`). What it values and promises: [ADR-0008](docs/adr/0008-de-inspired-by-hyde.md).

**Read [`CONTRIBUTING.md`](CONTRIBUTING.md) in full before any work.** Its rules apply to agents exactly as to people. If `AGENTS.local.md` exists in the main checkout, read it too. It is gitignored, so inside a worktree look for it at `$(git rev-parse --path-format=absolute --git-common-dir)/../AGENTS.local.md`.

## Rules agents get wrong most often

1. **Never touch the real desktop.**
   - Do not run `sudo` or package installs.
   - Do not run any command that writes to the real `$HOME`, such as `kaiki deploy apply`, `kaiki pack apply`, `make install` or `scripts/install.sh`.
   - Use `--dry-run`, or set `HOME` to an empty temporary directory.
2. **Nothing personal in git.** Do not commit absolute home paths, usernames, monitor names, vault locations or personal wallpapers.
3. **The gate is `make check smoke`.**
   - Run it before declaring a change done.
   - Also run the touched subcommand for real, with `--dry-run` if it mutates anything.
   - Report the real output.
4. **Respect the boundaries.** Fix `.go-arch-lint.yml` and `.golangci.yml` findings by changing the code, not the config. Keep `CGO_ENABLED=0`, and add no `util`, `common` or `helpers` packages.
5. **Write the test first** for any logic or bug fix, through the external `<pkg>_test` package.
6. **Use English everywhere** in the repository, and write comments that explain *why*.
7. **Keep docs in step.** When behavior, a module or a boundary changes, update `docs/` in the same change, and add a line under `## Unreleased` in `CHANGELOG.md` for anything a user would notice.
8. **Record where every bundled asset comes from:** its source URL and author, and its license when it has one. Never add art whose author forbids redistribution; art with unclear terms goes in a separate theme bundle, not this repository.
9. **Never edit `main` directly.** Use `<type>/<short-description>` branches and Conventional Commits. `main` is protected on GitHub: push the branch and open a pull request; it lands only through that pull request once CI (`check`, `arch-clean`) is green. Never merge one unless the user says so.
