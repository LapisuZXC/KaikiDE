# Diagnostics (`internal/diag`) and Hyprland transport (`internal/platform/hypripc`)

Session diagnostics built into the CGO-free `kaiki` binary as `kaiki diag`. It needs no Python and does not spawn `hyprctl` per request.

```mermaid
flowchart LR
    CLI["kaiki diag [--json]\n(internal/app)"] --> Diag["internal/diag\nService"]
    Diag -->|"HyprClient (seam)"| Hypr["platform/hypripc\n.socket.sock (Hyprland 0.57 Lua)"]
    Diag -->|"PNG/JPEG/WebP"| ImgMeta["platform/imgmeta"]
    Diag -->|"os.OpenRoot(/proc)"| Proc["/proc/<pid>/{comm,cmdline}"]
    Diag -->|"CommandRunner (seam)"| Tools["grim · xdg-mime · awww\njournalctl · swaync-client (only for reload swaync)"]
    Diag -->|"SignalSender (seam)"| Sig["SIGUSR2 (waybar)"]
```

## Structure and decisions

- **Native Hyprland socket (`platform/hypripc`):** instead of spawning `hyprctl`, the client talks directly to `$XDG_RUNTIME_DIR/hypr/$HYPRLAND_INSTANCE_SIGNATURE/.socket.sock`. The Hyprland 0.57 Lua specifics (`hl.dsp.focus`, `hl.dsp.exec_cmd` with string escaping) live in one place; callers never build Lua commands by hand.
- **Pure Go, no external dependencies:**
  - `sample` decodes PNG/JPEG with the standard library and computes contrast with the WCAG 2.1 formula (sRGB linearization threshold `0.04045`);
  - `asset-check` checks resolution, aspect ratio, and color mode of PNG/JPEG/WebP via the shared `platform/imgmeta`;
  - `health` and `reload waybar` scan `/proc` via `os.OpenRoot` instead of spawning `pgrep`/`pkill`;
  - `logs hypr` reads the tail of `hyprland.log` directly from disk; the others ask `journalctl --user` for what that program or its unit wrote, oldest line first.
- **Guaranteed workspace restore in `shot window`:** when capturing a window on an inactive workspace, the switch and the return are done with `defer` and `context.WithoutCancel(ctx)`, so the original workspace comes back even if `grim` fails or the context is canceled.
- **Seams for testability:** `HyprClient`, `CommandRunner`, `SignalSender`, and `WaitAfterFocus` are injected through `diag.Deps`; `hypripc` is tested against a real temporary Unix socket in `t.TempDir()`.

## Commands

```sh
kaiki diag [--json] health
kaiki diag [--json] validate
kaiki diag [--json] hypr [state|monitors|clients|layers|binds|errors|version]
kaiki diag [--json] sample <image> <x,y> [x2,y2 ...]
kaiki diag [--json] asset-check [--min-width=1920] [--min-height=1080] <dir>
kaiki diag [--json] shot <screen|window|layer> [target] <out.png>
kaiki diag [--json] reload [hypr|waybar|swaync|all]   # all = hypr + waybar; swaync only for those who kept SwayNC
kaiki diag [--json] mimes
kaiki diag [--json] logs <hypr|portal|waybar|swaync|fcitx5|kaikid> [lines]
```

`health` also compares the Hyprland version with the series KaikiDE targets (0.57, where the Lua config arrived, and the series the `hyprimate` pin is verified on): older gets a warning that the config will not load, newer a warning that keys or the `hyprimate` ABI may have moved, and an unreadable version (a git build) says so; `--json` reports it as `hypr_compat` (`ok`, `too-old`, `newer`, `unknown`). The target lives in `internal/diag/compat.go` and moves together with `anim.HyprimateRef`. The weekly `Hyprland compatibility` workflow builds the pinned `hyprimate` against the Hyprland Arch currently ships, through the clean-Arch check with `KAIKI_DOCKER_HYPRIMATE=1`.

Exit codes: `0` — OK; `1` — a problem was found (Hyprland config errors, `LOW_RES`/`WARN_MODE` warnings in `asset-check`, a failed `reload` step or external tool); `2` — invalid CLI arguments.

## Coming later

`toolkit`, `apps`, and `live-test` subcommands arrive as the remaining UI layers land.
