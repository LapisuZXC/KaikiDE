# ADR-0011: Neovim Is KaikiDE's Editor

- **Status:** Accepted
- **Date:** 2026-12-23
- **Decided by:** the maintainer
- **Related:** [ADR-0005](0005-config-ownership-generated.md), [ADR-0007](0007-hyde-deploy-packs-lock-and-quickshell-overlays.md), [ADR-0008](0008-de-inspired-by-hyde.md)

## Context

KaikiDE's settings are files, and the desktop opens them for the user: the Files section of the settings hub and `kaiki config edit` ask kaikid to start an editor on a listed file ([`config.md`](../config.md)). kaikid took the editor from `$VISUAL` or `$EDITOR` in its own environment, the systemd user session's, and fell back to `xdg-open` when neither was set.

A fresh session sets neither. `xdg-open` then picks a program by file type, not an editor: on the maintainer's machine `Enter` on a `.conf` file in the hub opened it in LibreOffice. A desktop whose settings are text files had no answer to "which program edits text", so the second value of ADR-0008, defaults that work on a fresh install, did not hold for its own settings.

Neovim was already half a part of the desktop: every theme switch writes its palette and colorscheme (the `neovim` theme target), and the README shows it. It was an optional dependency, and nothing named it as the editor.

## Decision

**Neovim is a component of KaikiDE and its default editor.**

1. **`neovim` is a hard dependency** of the package (`packaging/PKGBUILD`), like kitty: the program the desktop starts by default is always installed.
2. **`EDITOR=nvim` and `VISUAL=nvim` are the session's default.** `kaiki deploy apply` writes them to `~/.config/environment.d/50-kaiki-editor.conf`, which systemd reads for the user manager: kaikid and a session started through uwsm see them. The file follows the rule of the other generated files (ADR-0005): it is KaikiDE's while it keeps its marker line, the user's once that line is deleted, snapshotted before the write and removed by `kaiki deploy rollback`.
3. **The opt-in bash block names the editor too** (`--with-shell`), for terminals of a Hyprland that was started without uwsm and so never saw `environment.d`. It exports both variables only when neither is set.
4. **Without any value, KaikiDE itself opens files in Neovim.** The order for `kaiki config edit` and `v1/config.open` is `$VISUAL`, `$EDITOR`, `nvim`, and `xdg-open` only when there is no editor or no kitty to run it in.
5. **The user's choice always wins.** A value the user sets is never replaced: the file is not written when another file of the user's `environment.d` already sets `EDITOR` or `VISUAL`, and a file the user took over is left alone by apply and rollback alike. The ways to set one are listed in [`deploy.md`](../deploy.md).
6. **The core stops there.** It makes Neovim the editor and themes it. A full Neovim configuration (plugins, LSP) stays an add-on pack (`kaiki pack apply`, the `nvim` pack of `kaiki-theme-extra`), and packs still may not write `environment.d`: only the core sets session environment.

The default Hyprland config sets no `hl.env("EDITOR", …)`: `environment.d` and the bash block already cover the session and the shell, the starter `hyprland.lua` is installed once and never updated, and `hl.env` would replace a value the user exported before starting Hyprland.

## Consequences

- A fresh install opens config files in Neovim, in kitty, from the hub, a keybind or a terminal.
- The package pulls `neovim` for everyone, including users of another editor. It is small, and the theme target for it already ran when it was installed.
- `environment.d` is read at login: the file takes effect at the next login, and so does a user's change to it. Until then the fallback in kaikid already gives Neovim.
- `VISUAL` wins over `EDITOR` in most programs. A user who sets only `EDITOR` somewhere that loads after `environment.d` (a shell rc file) still has `VISUAL=nvim` from the session, so the documented ways to choose another editor set both, or take over the file.
- `kaiki deploy apply` writes one more file outside `~/.config/kaiki`. It is listed by `kaiki config files`, in the dry-run plan and in the snapshot.
- Programs started by a Hyprland that runs without uwsm, other than kaikid and shells with the bash block, do not get the variables. uwsm is the supported way to start the session.

## Alternatives

- **Respect only `$EDITOR`, set nothing.** No opinion and no new file, but the fresh install stays broken: with nothing set there is nothing to respect, and the user must learn about `environment.d` before the hub's Files section works.
- **Leave it to `xdg-open`.** It is the desktop's answer to "open this file", but it answers by MIME type. Config files have many types (`.conf`, `.lua`, `.jsonc`, `.css`), each mapped separately and often to a program that is not an editor, and fixing the mappings means writing the user's `mimeapps.list`.
- **Ask on first run.** The user chooses, but a question before the first file opens is one more step on a fresh install, needs a list of editors KaikiDE would have to know and theme, and still needs a default for a session nobody answered in. A default the user can change is the same choice without the question.
