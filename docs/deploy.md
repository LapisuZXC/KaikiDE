# Declarative deployment and Arch packaging (`internal/deploy`, `packaging/`)

`internal/deploy` owns non-destructive profile application (`base`), snapshot backups and rollback, and non-destructive bash (`oh-my-bash`), zsh and fish + Starship wiring on Arch Linux. Package-level dependencies and systemd user units are managed cleanly through `packaging/PKGBUILD` and bootstrapped with `./scripts/install.sh`.

```mermaid
flowchart LR
    Install["./scripts/install.sh\n[pkg_user.lst]"] -->|"makepkg -si"| Pkg["packaging/PKGBUILD\n/usr/bin/{kaiki,kaikid}\n/etc/xdg/quickshell/kaiki\n/usr/lib/systemd/user"]
    Install -->|"kaiki deploy apply"| Deploy["internal/deploy\nService"]
    Install -->|"kaiki anim build-hyprimate\n(asked, skippable)"| Hyprimate["~/.local/share/kaiki/hyprimate\n(docs/anim.md)"]
    CLI["kaiki deploy [--json]\n(internal/app)"] --> Deploy
    Deploy --> Snap["~/.local/share/kaiki/deploy/backups\n(manifest + files)"]
    Deploy --> Shell["~/.oh-my-bash + fenced ~/.bashrc,\nfenced ~/.zshrc, kaiki.fish"]
    Deploy --> Gen["~/.config/kaiki/generated/\n(hypr-kaiki.lua, profile.json)\n+ missing starter defaults"]
    Deploy --> Env["~/.config/environment.d/\n50-kaiki-editor.conf"]
    Pack["kaiki pack <export|apply|list>\n(pack.json / .kaiki-pack.tar.gz / git URL, packs/NAME)"] --> Deploy
    Deploy -->|"plugins/ module"| Plugins["~/.config/kaiki/plugins\n(docs/plugins.md)"]
    Pack -->|"git clone --depth=1"| Git["platform/gitrepo"]
```

## Structure and key invariants

1. **Profiles (`base`; see [ADR-0005](adr/0005-config-ownership-generated.md)):** `base` covers the desktop core, shell setup, theme/animation generation, and systemd user unit enablement. `extras` is deprecated: its one file, `~/.config/kaiki/extras.json`, flagged the removed watermark and was never read. Since 0.3 the name is accepted only so that old install scripts keep working: it adds a `skipped` line to the report and does nothing else. Unknown or personal hobby profiles are rejected with `ErrUnknownProfile`.
2. **HyDE starter defaults (`configs/defaults/`):** `kaiki deploy apply` embeds starter configs for `hypr/hyprland.lua` (sourcing `hypr-kaiki.lua`, an optional `user.lua` and then every `user.d/*.lua`, the per-pack files of "Pack format"), `waybar/config.jsonc`, `waybar/style.css`, `kitty/kitty.conf`, and `tmux/tmux.conf` via `configs.Defaults`. Each file is installed **only when absent** — pre-existing user configs are skipped untouched, and newly created defaults are snapshotted so `rollback` removes them cleanly. Keybinds ship as one Lua module per group in `hypr/keybinds/` (`apps`, `kaiki`, `system`, `windows`, `workspaces`, `screenshots`, `media`), loaded by the default `hyprland.lua` from an ordered list that a broken module cannot abort (it raises a Hyprland notification instead). The modules are installed only together with that `hyprland.lua`: a user's own `hyprland.lua` would never load them, so they are skipped with it.
3. **Modular DE packs (`pack.json` + `kaiki pack export/apply`):** supports both unpacked directories and `.tar.gz`/`.tgz` archives with tar-slip/symlink/size validation and pre-apply snapshot rollback (`kaiki deploy rollback`). A pack carries settings only: state (`~/.local/state/kaiki`, such as the active theme) and the cache stay on the machine. The machine-local file `local.json` is **never exported** and **never applied**, whether the pack has a manifest or not:
   - **`themes` (default `additive`; `fonts.json` and `theme.json` `replace`):** `themes/*.json`, `themes/fonts.json`, `themes/theme.json` (`default_theme`), `themes/wallpapers/<theme>/`, `themes/emblems/`, `themes/logos/`, `themes/fonts/` (triggers `fc-cache -f`), and referenced `themes/cursors/<name>/`.
   - **`wm` (default `replace`):** `wm/hypr/user.lua`, `wm/waybar/{config.jsonc,style.css}`, `wm/anim.json`, `wm/overlay.json`, `wm/desktop.json`, `wm/launcher.json`, `wm/ui.json` (the per-theme look; a cursor theme it selects travels with the `themes` module as `themes/cursors/<name>/`), `wm/notifications.json`, `wm/sounds.json`, `wm/hypridle.conf`; in a version 2 pack also `wm/hypr/user.d/<name>.lua`, a Hyprland file of the pack's own that is added next to the others.
   - **`apps` (default `replace`):** `apps/templates/*.tmpl`, `apps/targets.json`. The plan lists every theme target of that file; see "Consent" below.
   - **`packages` (default `additive`):** `packages/pkg_user.lst` merged line-by-line without duplicates (or replaced when `"strategy": "replace"` is set in `pack.json`); in a version 2 pack also `packages/pkg_aur.lst`, merged the same way into `~/.config/kaiki/pkg_aur.lst`.
   - **`config` (version 2 only):** `config/<dir>/**` to `~/.config/<dir>/**`, a whole directory or nothing; see "App config directories" below.
   - **`plugins` (version 2 only):** `plugins/<name>/plugin.json` to `~/.config/kaiki/plugins/<name>/plugin.json`: bar buttons. The plan lists every command a button would run; see "Plugins" below and [`plugins.md`](plugins.md).
   - **Packs from 0.1** are refused: since 0.3 a pack that carries `pack.yaml`, `local.yaml` or `targets.yaml` stops with an error naming the file, rather than applying without its manifest or settings. Convert those files to JSON (`pack.json`, `local.json`, `targets.json`) or export the pack again. Export writes JSON only.
   - **`kaiki deploy pack` is gone** (0.3): it wrote a pack without showing a plan or asking. It exits 2 and names `kaiki pack apply <path>`, which applies the same packs, a directory without `pack.json` included, after the question below.
   - **Consent:** like `deploy apply`, `kaiki pack apply` without `--yes` prints the dry-run plan and asks `[y/N]`, and outside a terminal it refuses with exit 2. A pack can replace `hypr/user.lua` or add a file to `hypr/user.d/`, which Hyprland runs, can bring an app's config, can install a plugin whose bar buttons run programs (each program is named in the plan), and can bring theme targets in `apps/targets.json`, each of which writes a file of its choice in your home directory and may run a command at every theme switch, so nothing from a pack is written unasked.
   - **Your files are kept:** before a pack replaces a file outside KaikiDE's own directories that KaikiDE did not write (say a `hypr/user.lua` you wrote), the file is copied to `<file>.kaiki-backup` (then `.1`, `.2`, …; the first copy is never overwritten), and the plan and the report list each copy (`Would keep` / `Kept your previous … as …`). This is the same guard theme targets use (`internal/platform/writeguard`, [`theme.md`](theme.md)) with the same ledger (`~/.local/state/kaiki/written.json`), so re-applying a pack over its own output makes no new copy. It comes on top of the snapshot: `kaiki deploy rollback` restores the file and leaves the copy in place.
   - **Switched built-in targets are named:** the pack's `targets.json` replaces yours, so the plan compares its `builtin` switches with your present ones, a switch the pack leaves out included: `Would switch on the built-in theme target "obsidian"` / `which writes .obsidian/snippets/kaiki.css and edits .obsidian/appearance.json in every Obsidian vault, at every theme switch` (`builtin_targets` in `--json`). For the opt-in targets it says what they write to.
   - **Theme targets are spelled out:** for each target in the pack's `targets.json` the plan prints the file it writes, with `~` expanded, and the command it runs, quoted like a plugin's: `Would add theme target "foot", writing "/home/you/.config/foot/theme.ini"` / `and running: pkill -USR1 foot` (`targets` in `--json`). They are not limited to the directories the `config` module may write, so read them. A `targets.json` that does not parse makes the pack invalid, because the plan could not show what is in it. `internal/targets` reads the file for the plan and for the theme switch alike.
   - **File names are printed, so they are checked:** a control character (an ANSI escape, a carriage return, a newline) in the name of any file or folder of a pack, in every module and in an archive, makes the whole pack invalid before a plan is printed. A name must not be able to hide a line of the plan you agree to.
   - **What the plan calls each file:** `[replace]` for a file that holds something else and will be overwritten, whatever the strategy of its module, and for every file of a `replace` module; `[additive]` for one that adds to what you have. An `additive` module keeps your files the pack has no counterpart for, but a theme, wallpaper or font of the same name is overwritten, and the plan says so. The snapshot taken before the apply holds the old file, and `kaiki deploy rollback` brings it back.
   - **Packages are listed, never installed:** the plan and the report list the pack's `packages/pkg_user.lst` (comments and blank lines dropped, as `install.sh` reads it) with the command to install them, `sudo pacman -S --needed …`. A version 2 pack names its AUR packages in `packages/pkg_aur.lst`, and they get a line of their own, `AUR (with your helper): paru -S --needed …`: one AUR name on the `pacman` line makes the whole command fail with `target not found`. Both lists are recorded: `pkg_user.lst` is merged into `~/.config/kaiki/pkg_user.lst` and `pkg_aur.lst` into `~/.config/kaiki/pkg_aur.lst` (its own file, so an export still keeps the AUR names off the `pacman` line), and a rollback takes the lines back. After the apply the report also names `./scripts/install.sh --only-packages`, which installs what the two files list (see "Extra packages" below). A name in both lists makes the pack invalid. `kaiki` itself never runs `pacman`, `sudo` or an AUR helper. A line that is not an Arch package name (`[a-z0-9@._+-]`, not starting with `-` or `.`) makes the pack invalid, because the names are printed as a command to copy.
   - **Add-on packs from git:** add-ons that are not part of the core, such as a Neovim config or a Japanese input pack, live together in one shared repository ([`kaiki-extra`](https://github.com/LapisuZXC/kaiki-extra)), one pack per folder: `packs/<name>/`, each a normal pack with its own `pack.json`. `kaiki pack list <git-url>` prints the packs with their descriptions, and `kaiki pack apply --pack=<name> <git-url>` applies one; the plan and the report name the pack and the URL (`Dry-run pack <name> from <url>`, and `pack` next to `pack_path` in `--json`). A repository that is a single pack, with `pack.json` at its root, still applies without `--pack`. Either way the URL (`https://`, `ssh://`, `git@`, `file://`; plain `http://` is refused) is cloned shallowly with prompts off and no submodules, that one clone is planned and applied, and it is deleted. The same `internal/platform/gitrepo` clones theme repositories for `kaiki theme import <git-url>` ([`theme.md`](theme.md)), which skips `packs/`. See "Pack format" below.
   - **Choosing a pack (`--pack`):** the name is one folder of `packs/` and must match `^[a-z0-9][a-z0-9-]*$`; anything else (a path, `..`, a dot, an upper-case letter) is refused before the clone. In the report `pack` is that folder, the name `--pack` takes, and `pack_name` is the display name from the pack's `pack.json`; the two may differ. Only a real folder with a `pack.json` counts as a pack: a stray folder never applies as a manifest-less pack, and a `packs/<name>` that is a symlink is refused wherever it points (out of the clone, at a neighbour, at the repository itself). An unknown name, or a source with packs in `packs/` and no `pack.json` at its root applied without `--pack`, stops with exit 2 and lists the packs that can be applied. The selected folder becomes the pack root for every symlink check, `pack.json` included, so a pack cannot take files from its neighbours or from the rest of the repository. `--pack` and `list` also take a local directory or an archive of such a repository (an archive may hold `packs/` alone at its top level), for testing and offline use.
   - **`kaiki pack list`** without a source lists the installed packs ("Installed packs and who owns a file" below). With one it never stops at one bad pack, because the packs of a shared repository have different authors: a pack this KaikiDE cannot apply (a newer `version`, an invalid manifest, a symlinked folder or `pack.json`) is listed as `cannot be applied: …` (`error` in `--json`) next to the ones that work, and a folder of `packs/` whose name `--pack` would not accept is noted on stderr. On a source that is a single pack it says so.
   - **Generated files:** `kaiki deploy apply` also writes `~/.config/kaiki/generated/waybar-plugins.jsonc`, the bar buttons of installed plugins (an empty group when there are none), which the starter Waybar config includes ([`plugins.md`](plugins.md)).
4. **Snapshots and rollback:** before writing any file during `kaiki deploy apply` or `kaiki pack apply`, `internal/deploy` saves existing target files and existence metadata into `~/.local/share/kaiki/deploy/backups/<id>/manifest.json`, together with the directories the run is about to create. `kaiki deploy rollback` restores original bytes/permissions, removes newly created files, and removes those directories when they are empty again, so undoing a pack leaves no empty `~/.config/nvim` behind. In `~/.bashrc`, `.zshrc` and `~/.bash_profile` that you changed since the run, only KaikiDE's block goes back to what it was, and your lines stay; one with a damaged block is left alone and reported. For a file a pack owns, the manifest records the hash before the run, together with the pack, and holds the pack's receipt as well. A plain `rollback` undoes one run, the latest or `--snapshot=id`; `rollback --all` undoes all of them ("Uninstall and what stays behind"). After a run the manifest also records the SHA-256 of each other file the run wrote (`written_sha256`), which is how `--all` tells KaikiDE's output from a file you changed. User-authored `~/.config/hypr/hypridle.conf` files without the `# Auto-generated by kaiki deploy` marker are skipped and never clobbered or removed on rollback, also when you took the file over after the apply that is undone. The generated file says so in its header: delete the first line to keep your edits, or put your own `hypridle.conf.tmpl` in `~/.config/kaiki/templates/`; `kaiki config files` shows which of the two the file is now.
5. **Pre-existing `~/.oh-my-bash` preservation:** `ensureOMB` clones upstream `oh-my-bash` only when `~/.oh-my-bash/oh-my-bash.sh` is missing and marks `omb_cloned: true` in the snapshot manifest. Rollback deletes `~/.oh-my-bash` only if Kaiki cloned it — never when the user already had `oh-my-bash`. A cloned one that holds files of yours stays too (in `custom/`, or changed upstream files).
6. **Opt-in fenced `~/.bashrc` and `~/.bash_profile` blocks:** shell rc files change only on request: `--with-shell` for bash (oh-my-bash clone + `~/.bashrc` block; zsh and fish are under "The shells") and `--with-autostart` (`~/.bash_profile` block). Without them the report lists both as `skipped (opt-in)`, and blocks injected by an earlier run are left as they are. The fence code (`fence.go`) injects or updates `# >>> kaiki shell >>> ... # <<< kaiki shell <<<` in `~/.bashrc` without touching existing `OSH_THEME`, aliases, or toolchains (checking `[[ -z "${OSH:-}" ]]` / `[[ -z "${STARSHIP_SHELL:-}" ]]` at runtime). The same block exports `EDITOR=nvim` and `VISUAL=nvim` when neither is set and `nvim` is installed (see "The editor"). It also runs `fastfetch` once in each new kitty window when fastfetch is installed; it remembers the window in `KAIKI_FASTFETCH_SHOWN` (`$KITTY_PID:$KITTY_WINDOW_ID`), so nested shells and tmux in that window stay quiet, and a `kaiki deploy apply --with-shell` run updates the block in an existing `~/.bashrc`, and `# >>> kaiki uwsm >>> ... # <<< kaiki uwsm <<<` in `~/.bash_profile` to auto-start Hyprland on TTY1 login via `uwsm check may-start && exec systemd-cat -t uwsm_start uwsm start hyprland-uwsm.desktop`. bash reads only the first of `~/.bash_profile`, `~/.bash_login` and `~/.profile`, so when there is no `~/.bash_profile` the plan says the file is new, and the new file sources the one it hides (or `~/.bashrc` when there is neither); rollback removes it. When a file has one marker of a block without the other (a hand edit or a dotfiles merge took a line), where the block ends is a guess, so `apply` stops before it writes anything and names the file and the line.
7. **The editor ([ADR-0011](adr/0011-neovim-is-the-editor.md)):** Neovim is KaikiDE's editor, and `base` says so to the session. See "The editor" below.
8. **Consent before writing:** without `--yes`, `deploy apply` in a terminal prints the dry-run plan and asks `[y/N]`; outside a terminal (checked with `TCGETS`, so `/dev/null` does not count) it refuses with exit 2. `--yes` confirms the plan only; it never turns on the shell or autostart steps.
9. **UWSM session & `hyprlock`/`hypridle` (`ADR-0007`):** user units in `packaging/systemd/` bind to `graphical-session.target` for **`uwsm`** (`uwsm start hyprland-uwsm.desktop`), `apply` enables `kaikid.service`, `kaiki-shell.service`, and `hypridle.service` (when present) and restarts them inside a graphical session (from a TTY or over ssh it only refreshes units that already run), renders `hypridle.conf` from the idle times in `desktop.json` unless the file is the user's own ([`desktop.md`](desktop.md#idle-times-and-hypridleconf)), and `hypr-kaiki.lua` keeps a guarded `hl.on("hyprland.start", ...)` fallback (`UWSM_FINALIZE_VARNAMES` unset) for non-UWSM launches, which also restarts a `kaikid.service` left over from an earlier session, since kaikid reads the compositor from its environment once, alongside `misc.allow_session_lock_restore = true`.
10. **Questions in `install.sh`:** before deploy, the installer asks about the login screen (`--with-login`/`--skip-login`), the setup of your login shell (`--with-shell`/`--skip-shell`) and, when the login screen was declined, TTY1 autostart (`--with-autostart`/`--skip-autostart`; bash only). It does not ask about the login screen when the system already has one. After deploy it runs `kaiki login enable --yes`, and a failure there leaves the text login and never fails the install. Then it asks whether to build `hyprimate` (about 130 MB download, 720 MB on disk, several minutes of compilation) and whether to install Wine (up to 360 MB download, about 1.5 GB on disk with `~/.wine`; [`wine.md`](wine.md)). `--yes` answers for packages, the login screen, `hyprimate` and Wine only: it leaves the files of your shell alone, says so, and sets them up only next to `--with-shell` and `--with-autostart`. `--yes` and `--with-hyprimate` build without asking; `--skip-hyprimate` skips. The build runs in user space, so a skipped or failed build never fails the install: native Hyprland animations stay active and `kaiki anim build-hyprimate` retries later. After deploy it also imports the theme repositories in `THEME_REPOS` (by default [`kaiki-theme-base`](https://github.com/LapisuZXC/kaiki-theme-base), the themes Yomi and Shiro; see `docs/theme.md`): `--skip-theme-repos` skips them and `--theme-repo=URL` adds one, such as `kaiki-theme-extra` with the fan themes. The import needs the network; a failed one never fails the install.
11. **Arch packaging (`packaging/PKGBUILD`):** builds CGO-free `kaiki` and `kaikid` from a source tarball (`KaikiDE-<pkgver>.tar.gz`, see [`release.md`](release.md)), installs Quickshell QML under `/etc/xdg/quickshell/kaiki/` and user units under `/usr/lib/systemd/user/`, and pulls required official Arch runtime dependencies including mandatory `base` fonts (`ttf-jetbrains-mono-nerd`, `noto-fonts`, `noto-fonts-emoji`, `ttf-nerd-fonts-symbols`, `noto-fonts-cjk`). Rule: every program the starter configs start or bind (`awww`, `hyprlock`, `hypridle`, `uwsm`, `thunar`, `grim`, `slurp`, `wireplumber`, `brightnessctl`, `libnotify`, `papirus-icon-theme`, `htop`) is a hard dependency, and so are `neovim`, the editor, and `firefox`, the browser, so a fresh install never references a missing program. Optional packages only add theme targets or tools; a click on the CPU, memory or temperature cell opens Mission Center when that optional package is installed and `htop` when it is not. `bibata-cursor-theme` stays optional because it is AUR-only; without it the session uses the default cursor.

## The shells

`kaiki deploy apply --with-shell` sets up your login shell (`$SHELL`); `--with-shell=bash,zsh,fish` names others. A login shell KaikiDE does not know counts as bash. KaikiDE installs no shell and does not change your login shell: the report names the `pacman` or `chsh` command.

| Shell | File | What it gets |
|---|---|---|
| bash | `~/.bashrc`, a fenced block | oh-my-bash, Starship, the editor, the fastfetch greeting |
| zsh | `.zshrc` in `$ZDOTDIR` or your home, a fenced block | Starship, the editor, the greeting, completion when nothing set it up, and `zsh-autosuggestions` and `zsh-syntax-highlighting` when their Arch packages are installed |
| fish | `~/.config/fish/conf.d/kaiki.fish`, a file of its own | Starship, the editor, the greeting. `config.fish` is not touched |

- **No framework for zsh and fish:** Starship draws the prompt, and fish needs none.
- **A new `.zshrc`** starts with a saved history and emacs keys, above the block, where you can change them: zsh saves no history by itself and takes vi keys when the editor is `nvim`. Your own `.zshrc` gets the block only.
- **`ZDOTDIR` set in `~/.zshenv` but not exported:** KaikiDE cannot know the directory, so it skips zsh and says so.
- **fish reads `conf.d` before `config.fish`,** so the editor is set at the first prompt, and only when `config.fish` named none.
- **Delete the first line of `kaiki.fish`** to make the file yours.
- **TTY1 autostart stays bash only.** With another login shell `--with-autostart` is skipped; use the login screen.

## The editor

Neovim is KaikiDE's editor ([ADR-0011](adr/0011-neovim-is-the-editor.md)): the package depends on `neovim`, and `kaiki deploy apply` makes it the session's default in three places, none of which replaces a value of yours.

| Where | What | Who sees it |
|---|---|---|
| `~/.config/environment.d/50-kaiki-editor.conf` | `EDITOR=nvim`, `VISUAL=nvim` | the systemd user session: kaikid, and everything in a session started through uwsm. Read at login. |
| the `~/.bashrc` block (`--with-shell` only) | exports both, only when neither is set and `nvim` is installed | interactive bash, also under a Hyprland started without uwsm |
| the `.zshrc` block and `kaiki.fish` (`--with-shell` only) | the same | interactive zsh and fish |
| `kaiki config edit`, the hub's Files section | `$VISUAL`, else `$EDITOR`, else `nvim`; `xdg-open` only with no editor or no kitty | the file being opened ([`config.md`](config.md)) |

The file starts with `# Auto-generated by kaiki deploy`. While it holds that line it is KaikiDE's: `deploy apply` rewrites it (the report line is `editor-env`), the snapshot covers it and `kaiki deploy rollback` removes or restores it. A file without the line, or a symlink in its place, is yours: the step is reported as `skipped (user-managed file preserved)` and neither apply nor rollback touches it. `kaiki config files` shows which of the two it is. This also holds when you take the file over after an apply: a later `kaiki deploy rollback` reports it as `skipped` and neither removes nor rewrites it.

The file is also not written when another `*.conf` in `~/.config/environment.d` already sets `EDITOR` or `VISUAL`; the step is then `skipped (your <file> already sets the editor)`. systemd merges those files in name order, so next to an earlier file ours would win, and next to a later one that sets only `EDITOR` our `VISUAL` would. Files in `/etc/environment.d` are not looked at.

To use another editor, do one of these and log in again:

- delete the first line of `50-kaiki-editor.conf` and change the values;
- or add a file that sorts after it, such as `~/.config/environment.d/60-editor.conf`.

Set **both** `EDITOR` and `VISUAL`: most programs, KaikiDE included, read `VISUAL` first, so an `EDITOR` of yours next to the default `VISUAL=nvim` would not be used. The same holds for a shell rc file, which also does not reach kaikid.

The default Hyprland config sets no `hl.env("EDITOR", …)`, and a config pack cannot write `environment.d` ("App config directories" below): only the core sets session environment.

## Update

`scripts/update.sh` updates an install from the checkout it was installed from:

1. It refuses when the checkout has uncommitted changes or local commits, or is not on a branch that tracks a remote.
2. It fetches, lists the new commits and asks (`--yes` skips the question); `--check` only reports (exit 10 when there is an update or an unfinished one) and `--dry-run` shows the plan.
3. It merges `--ff-only`, then runs the pulled `install.sh` with the install-time choices kept: `--skip-shell --skip-autostart --skip-login --skip-hyprimate --skip-wine`, and `--skip-theme-repos` if the last `install.sh` had it (it leaves the mark `~/.local/state/kaiki/skip-theme-repos`; an install without the flag removes it). Deploy still writes starter configs only where they are missing.
4. It regenerates the active theme (`kaiki theme switch`) and prints any `Kept your previous …` lines, then the old and new version.

A run that stops after the pull (a failed build, no network, a declined question) is picked up by the next one: `update.sh` installs again when the `kaiki-de` package is older than the checkout, or when the mark it leaves in the git directory until `install.sh` succeeds (`kaiki-update-pending`) is still there. Without the package (a `make install` copy) only the mark counts.

The script runs as one function called on its last line, because the pull may rewrite the script while bash is reading it. It warns when another `kaiki` (a `make install` copy in `~/.local/bin`) comes before `/usr/bin/kaiki` in `PATH`.

## Repair

`scripts/repair.sh` finds and repairs what a system update breaks. It reports every check, asks, repairs, and checks again; `--check` only reports (exit 10 when something is broken) and `--dry-run` shows the plan. It is a script, not a `kaiki` command, because it must work when the rest does not, and because it installs a package.

| Check | What is wrong | Repair |
|---|---|---|
| `quickshell` | It was built against another Qt than the installed one (`qs --private-check-compat`), or a library it needs is gone | Rebuild and install it, restart `kaiki-shell` |
| `services` | `kaikid` or `kaiki-shell` is enabled but down in a graphical session | Reset and restart it |
| `hyprimate` | It was built once, and no longer fits the installed Hyprland. This is seen right after the update, before the next login would show it | `kaiki anim rebuild-hyprimate` |

How Quickshell is rebuilt:

- **The same version from the Arch recipe,** as release `1.1` after `1`, so pacman replaces it as soon as Arch ships its own rebuild. A package from the AUR is rebuilt with `paru` or `yay`.
- **Never a partial upgrade.** When the repositories already have a newer package, the script says so and leaves `sudo pacman -Syu` to you.
- **The source is always verified** against the checksum in the recipe. The site that makes the archive changed its format once, so when the download does not match, the script makes the archive from the git tag, and `makepkg` checks that one against the same sum.
- **It is built in `/var/tmp`** with as many jobs as fit in the free memory; `/tmp` is memory on Arch.

kaikid runs the same check after every update and offers a **Repair** button: [`notifications.md`](notifications.md#the-repair-button). For it `--list` prints the faults tab-separated, and without a terminal the password is asked for with `pkexec` instead of `sudo`. The build tools a rebuild needs stay installed, marked as dependencies, so the next one asks only once.

A new repair is three functions, `check_<name>`, `plan_<name>` and `fix_<name>`, and its name in `REPAIRS`.

## Uninstall and what stays behind

Every `deploy apply`, which `scripts/update.sh` runs too, and every `pack apply` takes a snapshot, and a plain `kaiki deploy rollback` undoes only the latest one. To uninstall, undo them all:

```sh
kaiki deploy rollback --all --dry-run   # what would be removed, restored and kept
kaiki deploy rollback --all             # shows the same plan and asks; --yes skips the question
```

It goes back to before the first apply:

- **Files KaikiDE created** (starter configs, generated files, what packs added) are removed, and files a pack replaced get your version back.
- **`~/.bashrc`, `.zshrc` and `~/.bash_profile`** lose KaikiDE's block and keep every other line, also those you added after the install. A `~/.bash_profile` or `.zshrc` that KaikiDE created is removed, and so is `~/.config/fish/conf.d/kaiki.fish`. A damaged block stops the command before anything is undone and names the file and line.
- **`~/.oh-my-bash`** is removed when deploy cloned it and it holds no files of yours.
- **Files you changed since** stay as they are and are listed as `kept`. When a pack replaced a file you had edited, your edit is put back. A starter config or a pack's settings file from an install made before KaikiDE recorded hashes is also kept unless it is recognizably KaikiDE's.

The snapshots are deleted at the end. A plain `rollback` works differently: it puts back whole files as they were at its snapshot, so edits you made to them after that run are lost, except in a file a pack owns ("Installed packs and who owns a file") and in a `hypridle.conf` or `50-kaiki-editor.conf` you took over; `--dry-run` lists the files first.

Do this before you delete `~/.local/share/kaiki`: the snapshots are in it. If you use the login screen, run `kaiki login disable` before you remove the package. Then disable the user units, remove the package and delete `~/.config/kaiki`, `~/.local/state/kaiki`, `~/.local/share/kaiki` and `~/.cache/kaiki` (README, "Uninstall"). What is left is the `.kaiki-backup` copies and what theme targets wrote into app configs, because a theme switch is not a deploy and has no snapshot:

- theme files of the apps: `~/.config/hypr/theme.lua`, `waybar/theme.css`, `kitty/theme.conf`, `rofi/theme.rasi`, `swaync/theme.css`, `nvim/colors/kaiki.lua`, `starship.toml`, `fastfetch/config.jsonc`, `hyprlock.conf`, the GTK, Qt/KDE, zathura, swayimg and mpv configs;
- `~/.wine`, with the Windows programs you installed and their data; delete it yourself when you need none of them;
- `~/.config/fontconfig/conf.d/99-kaiki-theme.conf`, which keeps remapping fonts until it is deleted;
- `~/.local/share/themes/kaiki-*`, `~/.local/share/color-schemes/Kaiki*` and `~/.local/share/fonts/kaiki/`;
- for every config you had before, its original as `<file>.kaiki-backup` next to it (`docs/theme.md`, "User configs are kept"); rename it back to restore it.

`sudo pacman -R kaiki-de` keeps the dependencies; `sudo pacman -Rns kaiki-de` also removes those nothing else needs.

## Graphical login screen

`kaiki deploy` never modifies `/etc`. `kaiki login enable`, which `install.sh` runs, sets up an SDDM login screen in your theme and `kaiki login disable` undoes it: [`login.md`](login.md). Any other display manager works too; it lists the session as "Hyprland (uwsm-managed)".

## Commands

```sh
./scripts/install.sh [--yes] [--dry-run] [--profile=base] [--with-shell[=bash,zsh,fish]|--skip-shell] [--with-autostart|--skip-autostart] [--with-login|--skip-login] [--with-hyprimate|--skip-hyprimate] [--with-wine|--skip-wine] [--skip-theme-repos] [--theme-repo=URL] [--skip-pkg] [--skip-aur] [--only-packages|--skip-user-packages] [pkg_user.lst]
./scripts/update.sh [--check] [--dry-run] [--yes] [--rebuild]
./scripts/repair.sh [--check] [--dry-run] [--list] [--yes] [quickshell|services|hyprimate...]
kaiki deploy [--json] status
kaiki deploy [--json] apply [--profile=base] [--dry-run] [--yes] [--with-shell[=bash,zsh,fish]] [--with-autostart] [--skip-omb] [--skip-systemd]
kaiki pack [--json] export [--only=themes,wm,apps,packages,plugins] [--name=NAME] [--desc=DESC] <dir|out.tar.gz>
kaiki pack [--json] remove|enable|disable [--dry-run] [--yes] <name>
kaiki pack [--json] apply [--dry-run] [--yes] [--only=themes,wm,apps,packages,config,plugins] [--pack=NAME] [--replace-config=DIR[,DIR]] [--replace-edited=all|FILE[,FILE]] [--take-over] <dir|archive.tar.gz|git-url>
kaiki plugin [--json] list | settings <name>
kaiki plugin enable|disable [--dry-run] <name>   # and set, reset, run, stream: see plugins.md
kaiki pack [--json] list [<dir|archive.tar.gz|git-url>]   # without a source: the installed packs
kaiki deploy [--json] rollback [--snapshot=id | --all [--yes]] [--dry-run]
./tests/docker/arch-clean/run.sh
KAIKI_DOCKER_HYPRIMATE=1 ./tests/docker/arch-clean/run.sh   # also builds hyprimate (slow; CI runs it once a week, not per pull request)
KAIKI_DOCKER_WINE=1 ./tests/docker/arch-clean/run.sh        # also installs Wine (large; not run in CI)
```

## Extra packages

`scripts/install.sh` installs the packages KaikiDE needs through its own package, and then your extra ones:

- **Which lists.** With no list on the command line it reads `~/.config/kaiki/pkg_user.lst` and `~/.config/kaiki/pkg_aur.lst` when they exist (`$XDG_CONFIG_HOME` is honoured) and says so. They hold the names you wrote there and the ones config packs recorded. A list given as an argument is installed instead of them.
- **Repo or AUR.** A name `pacman -Si` or `pacman -Sg` (a group, like `fcitx5-im`) knows goes to `sudo pacman -S --needed`, whichever file it is in; the rest go to `paru` or `yay` (`paru-bin` is offered when neither is installed). `--skip-aur` leaves those out.
- **Only names.** A line that is not a package name is skipped with a message, so nothing in a list can reach `pacman` as an option.
- **Extras never block the install.** When `pacman` or the AUR helper fails on these lists (a name gone from the AUR, no network), `install.sh` says so and goes on to deploy; with `--only-packages` the failure is the exit status.
- **Updates leave them alone.** `scripts/update.sh` passes `--skip-user-packages`: an update rebuilds KaikiDE and does not install the lists.
- **After a pack.** `./scripts/install.sh --only-packages` installs the lists and stops: no build, no deploy. With `--dry-run` it prints the commands.

## Installed packs and who owns a file

`kaiki pack apply` leaves a receipt, `~/.local/state/kaiki/packs/<name>.json` ([ADR-0013](adr/0013-packs-have-receipts.md)), and `kaiki pack list` prints them: name, version, status, number of files, source.

```text
Installed packs:
  kaiki-jp    0.1.2  installed  3 files   jp from https://github.com/LapisuZXC/kaiki-extra
  kaiki-nvim  0.1.0  pending    14 files  nvim from https://github.com/LapisuZXC/kaiki-extra
```

- **What it holds.** Version, source (without the user part of an `http(s)` URL, where tokens go), `status`, `enabled` ("Switching a pack off and on"), the `config/<dir>` directories the pack stayed out of, the directories its files needed, per file the path, the module, the SHA-256 as written and `prior`: the copy of what the pack replaced, kept in `packs/<name>/prior/`; for a file taken over, the record of its earlier owner; the lines it added to the package lists; and your files in a `config/<dir>` it was let into.
- **The name** is `name` in `pack.json` when it is made of lowercase letters, digits and `-`. Otherwise the folder, archive or repository name stands in for it, cleaned the same way, and the plan says so. Two packs recorded under one name count as one pack; when the source differs from the last one, the plan says so.
- **What a pack owns:** every file it writes whole, in every module, one that was there before and identical included. **What it does not own:** `pkg_user.lst` and `pkg_aur.lst`, also with `"strategy": "replace"`, because they hold your names and those of other packs; the generated `waybar-plugins.jsonc`; and everything in a `config/<dir>` it skipped, files identical to the pack's included, since the directory is one unit.
- **One owner per file.** A pack that would write a file another one owns is refused before anything is written, in `--dry-run` too, and the message names the file and its owner. `--take-over` moves those files to the new pack; the old owner's version becomes their `prior`, and `pack list` names the packs that took files behind the old owner's count, which can reach 0.
- **Applying again** keeps the first `prior`, never the pack's own earlier file. See [Upgrading a pack](#upgrading-a-pack) for files you edited and files the new version no longer has.
- **`pending`** means an apply did not finish (a failed write, a crash). Apply the pack again to finish it, or undo it with `kaiki deploy rollback`.
- **A pack from before receipts** gets one when you apply it again. A file identical to the pack's is recorded as the pack's, with your copy as `prior` when nothing shows that the pack wrote it. For one that differs, the snapshots and the write ledger tell the pack's own older output from what stood there before it, and only the latter becomes `prior`; the older output of another pack counts as what stood there. An old snapshot names only the folder the pack was applied from. A run counts as the same pack when that folder has the same name, or the pack's name with `-main`, `-master` or a version behind it, or when the runs share a `user.d` file or most of their files (at least two). Failing all of these, an older version of the pack is taken for another pack's file and becomes `prior`.
- **A receipt that cannot be read** (damaged, or from a newer KaikiDE) is listed as `unreadable` and never changed or deleted. That pack does not apply until you move the file away; others do, with a note that its files could not be checked.
- **Rollback** brings the receipt back as it was before the run, or removes it. It compares every file the pack owns with what the pack wrote. What KaikiDE itself rewrote since is no edit and goes back: theme targets, and `anim.json` and `overlay.json`, which follow every theme switch (the write ledger records these rewrites unless the file held an edit of yours). One you changed since, in an editor, in the settings hub or with a `kaiki` command, or replaced with a link, stays and is reported as `skipped`, with the path of the version from before the pack when there was one. A `hypridle.conf` follows its own rule (invariant 4). A run whose pack files a later run changed too cannot be undone first; the error names the snapshot to undo before it, or the later snapshot that cannot be read. A later run that only listed a file and left it as it was does not count.
- **Runs from before receipts** get the same check for edits, except in the package lists. One thing cannot be told there: a settings file such as `anim.json` that a theme switch rewrote counts as edited and stays, because KaikiDE 0.4 did not record that it had written it.
- **Hyprland** reloads its config once after an apply, a switch, a removal or a rollback that changed a `.lua` file of it, so new binds work and undone ones go at once. Without a session, or without a `hyprland.lua`, nothing is reloaded.

### Upgrading a pack

To upgrade a pack, apply its new version: `kaiki pack apply` compares it with the receipt. `--dry-run` shows what it would do.

| A file of the pack | What happens |
|---|---|
| Not edited | Gets the new version, with no backup |
| Edited by you, same in both versions | Stays, without a word; `--json` lists it under `edited` |
| Edited by you, and changed by the pack | Yours stays. The new version goes to `~/.local/state/kaiki/packs/<name>/new/`, never beside your file, and the report gives its path once |
| Missing | Written again |
| No longer in the new version | Goes by the rules of a [removal](#removing-a-pack), as do its package names, plugins and empty directories |

- **To take the pack's version** of files you edited, apply again with `--replace-edited=<file>` (comma-separated for several) or `--replace-edited=all`. Your versions go to `~/.local/state/kaiki/packs/<name>/saved/`.
- **Every module works like this,** those with the strategy `replace` too: a strategy says how a pack goes into what it finds the first time. Your file from before the pack is still replaced then, with a `.kaiki-backup`.
- **What KaikiDE rewrites itself,** as a theme switch does, is no edit. A `hypridle.conf` that KaikiDE generated is none either.
- **`~/.config/<dir>` is one unit.** When the pack has a new version of it and you edited or added files there, the whole directory stays as it is, and the new version goes to `new/config/<dir>`. `--replace-config=<dir>` takes it: files of the pack you edited go to `saved/`, files you added stay, and one in the way of a new file is kept as `<file>.kaiki-backup`.
- **A disabled pack** stays disabled. If a new Hyprland file of its would find a file of yours at that path, nothing is applied and the message names it.
- **A comma in a file name** is written `\,` in `--replace-edited`; the report prints the option ready to paste.
- **A file you save while a run is under way** is not overwritten or deleted: the run stops there and says so, and running it again takes your version into account.
- **`--only` drops nothing** in the modules it leaves out. If an earlier apply was cut short in one of them, the pack stays `pending` until an apply finishes that one too.
- **Once you take the pack's version, or edit your file to match it,** the copy in `new/` goes. One you have changed yourself is never overwritten or deleted.
- **A pack from before receipts** has no record of edits or dropped files: the first apply works as it did, and later ones as described here.
- **Undo** and **cut short:** a rollback brings back the earlier version whole, and an apply that did not finish is finished by running it again. Neither mistakes the pack's older files for your edits. A half-written directory under `~/.config` is finished even if you added files there; only one at the path of a new file of the pack stops it.
- **What a killed write leaves,** a `.<file>.kaiki-tmp-<16 hex digits>` beside the file, is deleted by a later apply or removal once it is a minute old, and only if it holds the pack's content, or the beginning of what is written now. A file of yours with such a name stays, and so do the leftovers of KaikiDE 0.4, which nothing tells from yours.

### Switching a pack off and on

`kaiki pack disable <name>` takes the code of a pack that runs by itself out of use, and `kaiki pack enable <name>` puts it back. Both take `--dry-run`, ask before they change anything unless `--yes` is given, and take a snapshot. The Parts section of the settings hub (`kaiki ui settings parts`) does the same, and removes packs, after showing the same plan.

| Part of the pack | Disabled |
|---|---|
| `hypr/user.d/<n>.lua` | Renamed to `<n>.lua.off`, which Hyprland's loader does not take |
| Plugins | Added to the disabled set of `kaiki plugin` ([`plugins.md`](plugins.md)); one you had switched off yourself stays off when the pack is enabled |
| `hypr/user.lua`, `waybar/`, `hypridle.conf`, `targets.json`, the settings files | **Stay in force.** Each is a single file that Hyprland, the bar or KaikiDE needs, so there would be nothing in its place. The plan names every one the pack owns and what it does |
| App config, themes, wallpapers, fonts, templates, package names | Stay as they are |

- **Your edits stay.** A file is renamed with whatever is in it, before and after the switch; you may edit `<n>.lua.off` too. A link is moved as a link.
- **Nothing is overwritten.** If a file stands where one has to go, the command names it and stops before it changes anything. A file you deleted is not missed.
- **What is on the disk counts, not the record.** If you or a dotfiles tool renamed a file between `x.lua` and `x.lua.off`, or a rollback stopped halfway, `disable` and `enable` put it where it belongs, an apply writes the new version where the file stands, and `pack list` names files that are in use although the pack is disabled, or off although it is enabled.
- **Everything else works on a disabled pack.** `pack list` shows it as `disabled`. Applying a new version keeps it disabled, new files included. `pack remove` takes it away, and what it had replaced comes back in its place, unless you have put a new file there: that one stays, and the report names the copy of the older one. Its files are still its own, so another pack needs `--take-over` for them; a disabled pack cannot take files over itself.
- **Enabling** warns about keys bound twice, as an apply does.
- **Undo.** `kaiki deploy rollback` switches the pack back, with the edits made since. It stops if a new file is in the way.
- **Cut short,** the pack is listed as `disabling` or `enabling`. Run the command again to finish it, or the opposite one to go back. Until then the pack can be neither applied nor removed.
- **The session** follows as after an apply. Programs the pack started and environment variables it set last until the next login.

### Removing a pack

`kaiki pack remove <name>` takes an installed pack away, by the name `kaiki pack list` shows. `--dry-run` prints the plan; without `--yes` the plan is shown and the command asks. It reports what stays as well as what goes.

| A file of the pack | What happens |
|---|---|
| Unchanged since the pack wrote it | Deleted, or replaced by the version from before the pack |
| Edited, in `hypr/user.d/` or a plugin | Moved to `~/.local/state/kaiki/packs/<name>/saved/`, so that nothing loads it; an earlier saved copy is never overwritten |
| Edited, anywhere else | Stays; the report names it and the copy of what was there before the pack |
| Unreadable: no permission, a directory or a link in its place | Stays; the rest of the pack goes, and a rollback leaves that path alone too |
| Missing | Nothing, or the version from before the pack comes back |
| The user's before the pack, identical to the pack's | Stays |

- **"Edited"** means what it means for a rollback: a theme switch is no edit.
- **`~/.config/<dir>` is one unit.** An edited file, or one the pack did not bring, keeps the whole directory. Files of yours that were there when `--replace-config` let the pack in do not count: the pack's files go, and what they replaced comes back.
- **Package lists.** The lines the pack added are taken out, except those another installed pack brings too. Names that were in the list before stay. The report lists the packages nothing else needs, without those KaikiDE itself uses, and a `pacman` command that only shows what removing them would do; KaikiDE uninstalls nothing. A pack last applied before KaikiDE recorded its names leaves the lists alone; apply it once more first.
- **After a take-over** a file goes back to the pack it was taken from, or, when that one is gone, to what was there before both. If you had edited a file in `hypr/user.d/` or a plugin before another pack took it over, your version goes to the `saved/` directory of the pack you edited when that pack is removed, so no code of a removed pack comes back later.
- **Undo.** The removal takes a snapshot, and `kaiki deploy rollback` brings the pack back whole. A copy in `saved/` goes only when your edit is back in its place; if you have put another file there since, both stay and the report names the copy. An older run that wrote the same files cannot be undone before that.
- **Cut short,** the pack is listed as `removing`. Run `kaiki pack remove` again to finish: it continues with the same snapshot when nothing changed in between. A failed run names the snapshot to undo, or says that nothing was changed. Until then neither the pack nor another one that writes the same files can be applied.
- **One at a time.** `pack apply`, `pack enable`, `pack disable`, `pack remove`, `deploy apply` and `deploy rollback` wait for each other, up to 30 seconds, and then give up without changing anything. The question whether to go on keeps nobody waiting: if the plan is another one by the time you answer, the command stops and says so. `--dry-run` waits for nothing and needs no write access.
- **The session.** Hyprland reloads its config, the bar and the font cache follow, and an open keybind board reads the binds again. Programs the pack started and environment variables it set last until the next login.
- **What it does not clean up:** files that theme switches wrote for the pack's own theme targets (the report names them), and `.kaiki-backup` copies.

## Pack format

A pack is a directory, a `.tar.gz` archive, a git repository or a `packs/<name>/` folder of a shared repository, laid out like this; every part is optional (a pack in `packs/` must have its `pack.json`):

```text
pack.json                 # metadata and per-module switches
themes/                   # *.json, fonts.json, theme.json, wallpapers/<theme>/, emblems/, logos/, fonts/, cursors/
wm/                       # hypr/user.lua, waybar/{config.jsonc,style.css}, anim.json, overlay.json, ui.json, desktop.json, launcher.json, notifications.json, sounds.json, hypridle.conf
wm/hypr/user.d/<name>.lua # version 2: the pack's own Hyprland file
apps/                     # templates/*.tmpl, targets.json
packages/pkg_user.lst     # one Arch package per line; # starts a comment
packages/pkg_aur.lst      # version 2: AUR packages, same line rules
config/<dir>/**           # version 2: an app's config, to ~/.config/<dir>/**
plugins/<name>/plugin.json # version 2: a plugin (bar buttons), to ~/.config/kaiki/plugins/<name>/
```

`pack.json`:

```json
{
  "version": 2,
  "name": "kaiki-nvim",
  "description": "Neovim config for KaikiDE",
  "pack_version": "0.1.0",
  "homepage": "https://github.com/you/kaiki-nvim",
  "notes": ["Run `kaiki theme switch <theme>` once so nvim picks up the KaikiDE colors."],
  "modules": {
    "packages": {"enabled": true, "strategy": "additive"},
    "wm": {"strategy": "replace"}
  }
}
```

| Field | Required | Meaning |
| --- | --- | --- |
| `version` | yes | Version of this format, not of the pack: `1` or `2`. |
| `name` | no | Shown in the plan; up to 64 bytes. It is also the name the pack is recorded under when it is made of lowercase letters, digits and `-`, so give one like that and keep it between versions. |
| `description` | no | Up to 200 bytes. |
| `pack_version` | no | The pack's own release; up to 32 bytes. |
| `homepage` | no | An `http(s)` URL; up to 200 bytes. |
| `notes` | no | Up to 5 short lines for the user, each up to 200 characters; see "Notes from the pack" below. |
| `modules` | no | Per-module `enabled` and `strategy` (`replace` or `additive`); every module is on by default. `config` and `plugins` exist only in version 2, and their `strategy` is not read: for `config` only `--replace-config` replaces, and a plugin of the same name is always replaced. |

The text fields may not contain control characters: a pack can come from any repository, and its text is printed in the plan the user agrees to. `notes` are held to a stricter rule, below. `kaiki pack export --name --desc` writes a `pack.json` with `version`, `name`, `description` and `modules`. It writes `"version": 1` when you have no plugins and no `pkg_aur.lst`: such an export holds only what version 1 carries (it cannot tell which of your `~/.config` directories belong in a pack), so an older KaikiDE can still apply it. With plugins installed it writes them to `plugins/` and `"version": 2`; with names in `~/.config/kaiki/pkg_aur.lst` it writes `packages/pkg_aur.lst` and `"version": 2` as well, leaving out a name that `pkg_user.lst` also holds (a pack with a name in both lists is refused).

### Format versions

| `version` | Adds | Read by |
| --- | --- | --- |
| `1` | everything above that is not marked "version 2" | every KaikiDE |
| `2` | `wm/hypr/user.d/`, the `config` module, `packages/pkg_aur.lst`, the `plugins` module | KaikiDE 0.3 and newer |

- **An older KaikiDE refuses a newer pack by name** (`unsupported pack manifest version 2`), so it never applies half of one. This KaikiDE refuses `3` and up the same way.
- **A version 1 pack means what it always meant.** The version 2 paths are not read from it, as an older KaikiDE would not read them, and the plan says so (`Note: config/ is not applied: only a pack with "version": 2 …`). A pack without `pack.json` is treated the same.

### Notes from the pack (`notes`)

A pack cannot do everything itself: a Neovim config gets its colors only after a theme switch generates them. `notes` in `pack.json` are the pack author's lines for such steps. `kaiki pack apply` prints each one as `Note from the pack: …` at the end of the plan (in `--dry-run`, and before the question) and again after the apply; `--json` carries them as `pack_notes`, apart from `notes`, which are KaikiDE's own. They are only printed: KaikiDE never runs what a note says.

- **Limits.** At most 5 notes, each 1 to 200 characters.
- **One line of visible text.** A note with a control character (a newline, a tab, an ANSI escape), a character that draws nothing or reorders text (zero-width, bidirectional overrides and isolates, a no-break space, a soft hyphen, a variation selector, so write an emoji without one), a space at either end or two spaces in a row makes the pack invalid as a whole. A note is a line of the plan you agree to, so it must not be able to redraw the terminal, hide part of itself or pass for a line KaikiDE printed. It is the check the text fields of `plugin.json` pass ([`plugins.md`](plugins.md)), plus the variation selectors and a few blank symbols, which a plugin icon may hold and a note may not.
- **Any format version.** `notes` needs no `"version": 2`: a KaikiDE from before notes ignores the key (as it ignores any key it does not know), applies the rest of the pack and prints no note. So do not put a step in a note that the pack is broken without; say it in the pack's README too.
- **Export.** `kaiki pack export` writes no `notes`: it builds a pack from your files, and there is no author's note to carry.

### A Hyprland file per pack (`wm/hypr/user.d/`)

`wm/hypr/user.lua` is one file, so every pack that brings it replaces the previous one, and your own. A version 2 pack puts its Hyprland settings (environment, autostart, binds) in `wm/hypr/user.d/<name>.lua` instead, named after the pack; it lands in `~/.config/hypr/user.d/<name>.lua` next to the files of other packs. `user.lua` keeps working and stays yours.

- **Names.** Lowercase letters, digits, `_` and `-`, ending in `.lua` (`^[a-z0-9][a-z0-9_-]*\.lua$`). Any other entry in that folder (a subdirectory, a symlink, `Notes.txt`) makes the pack invalid, because the loader would never run it.
- **Loading.** The default `hyprland.lua` runs every `user.d/*.lua` in name order after `user.lua`, each under `pcall`: a broken file raises a Hyprland notification and the rest still load, as with keybind modules.
- **Keybind conflicts.** Hyprland runs every bind of a key, so a pack that binds a key you already use makes it do two things. The plan compares the keys of the pack's `user.d` files with the binds in your `~/.config/hypr/**/*.lua` (the files the pack itself replaces aside) and prints one line per match, `Warning: SUPER+J is already bound in keybinds/windows.lua: [Windows] Toggle split direction`; `--json` carries them as `bind_conflicts`. It is a warning: the pack still applies, and you change one of the two binds afterwards. The check is static and best-effort: it reads the Lua as text, sees `hl.bind("SUPER + J", …)` and the `k.mod .. " + J"` / `mainMod .. " + J"` forms, compares modifiers in any order and case, and skips keys built in a loop or by a function. It can miss a conflict, and it can name a bind in a file your `hyprland.lua` no longer loads. At most 20 are listed.
- **Your own `hyprland.lua`** does not load them, and neither does a default one installed before this existed (deploy never rewrites it). The plan then says `Note: … does not load hypr/user.d/*.lua`. Add the loader from [`configs/defaults/hypr/hyprland.lua`](../configs/defaults/hypr/hyprland.lua) (the block that starts at `local userD`) to the end of yours.

### App config directories (`config/`)

`config/<dir>/**` goes to `~/.config/<dir>/**`: a Neovim config in `config/nvim/`, fcitx5 starter files in `config/fcitx5/`. Dotfiles are included; a `.git` folder is not.

- **Whole directory or nothing.** If `~/.config/<dir>` already holds a file of your own, the pack stays out of that directory entirely and the plan names it: `Would skip config/nvim: you already have files of your own there (…: init.lua, …)`. The rest of the pack still applies. The files the pack would replace are named first. "Your own" is any file there that is not identical to the pack's, that KaikiDE did not write (the write ledger and generated markers, so a theme target's `nvim/colors/kaiki.lua` and an earlier apply of the same pack do not count) and that is not a `.kaiki-backup` copy. The check covers the whole directory, not only the files the pack would replace: a pack's `init.lua` next to your own plugins is neither config.
- **`--replace-config=<dir>`** (comma-separated for several) lets the pack into such a directory. Each file of yours it replaces is kept as `<file>.kaiki-backup`, the snapshot covers every file, and files the pack does not have stay where they are. The plan shows all of that before you agree. A name the pack does not carry is an error, not a no-op.
- **Never through a symlink.** If `~/.config/<dir>`, a directory below it on the way to a file, or the file itself is a symlink (a dotfiles checkout linked into place), the directory is skipped, with or without `--replace-config`: a pack writes only inside the real `~/.config/<dir>`. The same goes for a file where the pack has a directory, or the reverse.
- **Refused directories.** A pack that has one of these under `config/` is invalid as a whole, and `--replace-config` does not change that; names are compared without regard to case. Your consent covers an app's config, which runs when you start that app. It does not cover what runs, or is trusted, without you doing anything:

  | Why | Directories |
  | --- | --- |
  | KaikiDE and its other pack modules own it | `kaiki`, `hypr`, `waybar`, `quickshell` |
  | It starts programs or changes the whole session | `systemd`, `autostart`, `environment.d`, `uwsm`, `xdg-desktop-portal`, `dbus-1`, `pipewire`, `wireplumber`, `pulse`, `dconf`, `plasma-workspace`, `user-tmpfiles.d` (run at every login, and able to write any file in your home directory), `autostart-scripts`, `xdg-desktop-portal-wlr` |
  | It is read by every shell that starts | `bash`, `zsh`, `fish`, `nushell`, `elvish`, `xonsh`, `powershell`, `direnv`, `blesh`, `mise` |
  | It holds credentials or decides what gets installed and run | `git`, `gh`, `glab`, `glab-cli`, `gcloud`, `gnupg`, `ssh`, `pacman`, `paru`, `yay`, `pikaur`, `nix`, `pip`, `containers`, `docker`, `rclone`, `keepassxc`, `1password`, `op`, `bitwarden`, `go`, `npm`, `uv`, `jj`, `syncthing`, `kdeconnect`, `sops`, `age` |
  | It is a browser profile | `chromium`, `google-chrome`, `BraveSoftware`, `vivaldi`, `microsoft-edge`, `mozilla` |

  The list is a floor, not a judgment that everything else is harmless: an editor or terminal config can run commands when you start that program. Read the plan.
- **What a pack's `config/` may contain.** Directly under `config/`, only real directories named with letters, digits, `.`, `_` and `-`; a loose file there would be a write straight into `~/.config`. Below them, only directories and regular files: any symlink makes the pack invalid, whether it leaves the pack or stays inside it. No file over 16 MiB, no more than 4096 files, no nesting deeper than 32.
- **File modes.** Every file is written `0644` and every new directory `0700`, whatever the mode in the pack. A pack carries no executables.
- **`kaiki pack list`** shows each pack's modules and the directories its `config` module writes (`[wm, packages, config: fcitx5]`), and lists a pack with a refused directory as `cannot be applied`.

### Plugins (`plugins/`)

`plugins/<name>/plugin.json` installs a plugin: buttons on the bar, each running a program when clicked, without replacing your `waybar/config.jsonc`. The manifest, the bar file and the commands are in [`plugins.md`](plugins.md); what the pack side guarantees:

- **The plan shows every command**, quoted so one argument cannot pass for two: `Would install plugin jp-ocr "Japanese OCR" …` / `adds bar button ocr "OCR a region" [󰊄], running: kaiki-ocr --region`. That plan is what the `[y/N]` question is about.
- **Strict contents.** Under `plugins/`, only real folders with plugin names (`^[a-z0-9][a-z0-9-]*$`), each holding `plugin.json` and, for a plugin with a panel, the `.qml` and `.js` files of its window ([`plugins.md`](plugins.md)); no symlink anywhere; at most 16 plugins. One plugin that does not validate makes the whole pack invalid.
- **Installed switched on; your switch is kept.** A plugin you disabled (`kaiki plugin disable`) stays disabled when the pack is applied again.
- **Never through a symlink** on your side, as for `config/`.
- **`kaiki deploy rollback`** removes the plugin and its buttons: the snapshot holds the manifest and the generated bar file.
- **`kaiki pack list`** shows them (`[plugins: jp-ocr]`), and lists a pack with an invalid plugin as `cannot be applied`.

**Not a wallpaper pack.** A theme repository's wallpaper pack (`kaiki theme import`, [`theme.md`](theme.md)) also has a `pack.json`, with `{"theme", "default"}`. The two never pass for each other: a config pack has `version` and never `theme`, so `kaiki pack apply` refuses a `pack.json` with `theme` and points to `kaiki theme import`, and `kaiki theme import` refuses one with `version` or `modules` and points to `kaiki pack apply`.
