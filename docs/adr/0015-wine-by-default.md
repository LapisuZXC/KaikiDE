# ADR-0015: Wine Is Installed by Default

- **Status:** Accepted
- **Date:** 2026-12-27
- **Decided by:** the maintainer
- **Related:** [ADR-0008](0008-de-inspired-by-hyde.md), [`wine.md`](../wine.md)

## Context

A fresh install should run a Windows program without the user learning about prefixes, Mono and display drivers first. Wine takes about 1.5 GB with its prefix, and not everybody wants it.

## Decision

1. **`install.sh` installs Wine and runs `kaiki wine setup`,** after a question that names the size and the risk. `--yes` counts as a yes, as it does for `hyprimate`: only packages change outside the home directory, and no file of the user's is edited. `--skip-wine` declines.
2. **Wine is an optional dependency of the package.** A required one could not be removed without removing KaikiDE.
3. **`update.sh` never adds it,** so an update does not bring 1.5 GB to somebody who declined.
4. **A `~/.wine` that KaikiDE did not create is never changed.**
5. **The Wayland driver comes first.** Over XWayland, Hyprland 0.57 tiles programs that open fullscreen. X11 stays second.
6. **Never a kernel.** Arch's `wine` depends on `NTSYNC-MODULE`, which `linux`, `linux-lts`, `linux-zen` and `linux-hardened` provide. When pacman would install a kernel for it, the installer skips Wine and says why.
7. **Left out:** DXVK, which no official repository has, and Steam and Proton, which need `multilib`; KaikiDE never edits `pacman.conf`.

## Consequences

- Arch ships Wine's development releases, so an update can break a single program. KaikiDE promises a working Wine, not that any given program runs.
- Wine is not a sandbox. The installer and the docs say so.
- When Hyprland honors the initial fullscreen state, decision 5 can be looked at again; `tools/winprobe` checks it.

## Rejected alternatives

- **A required dependency:** see decision 2.
- **Only a hint in the docs:** then Windows programs do not work on a fresh install, which is the point.
- **Bottles or Lutris:** managers with an interface of their own, where one ready prefix is enough.
