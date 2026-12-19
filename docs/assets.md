# Assets module (`internal/assets`)

`internal/assets` owns the user's local wallpaper collection, image validation, and deduplicated local import (including drag-and-drop from the Quickshell UI).

```mermaid
flowchart LR
    CLI["kaiki assets [--json]\n(internal/app)"] --> Assets["internal/assets\nService"]
    Assets -->|"PNG/JPEG/WebP checks"| ImgMeta["platform/imgmeta"]
    Assets -->|"atomic write"| Ren["renameio/v2"]
```

## Structure and invariants

1. **Repo manifests vs. user collection:** Repository manifests (`ManifestEntry`) record the source URL, author and, when there is one, the license of each bundled asset (see "Assets and licenses" in `CONTRIBUTING.md`). User-imported wallpapers live in `$XDG_DATA_HOME/kaiki/wallpapers/<theme>/` (default `~/.local/share/kaiki/wallpapers/<theme>/`), and `kaiki assets import` accepts any valid local image the user chooses.
2. **Validation and import (`ImportWallpaper`):**
   - Checks the extension (`.png`, `.jpg`, `.jpeg`, `.webp`), size (`<= 40 MiB`), resolution (`>= 1920x1080` by default), and color mode via `platform/imgmeta` (strictly `RGB` or `RGBA`; grayscale/paletted images are rejected).
   - Sanitizes the file name and deduplicates already imported files by SHA-256 (importing the same file twice is idempotent).
   - Writes the file atomically via `github.com/google/renameio/v2`.
3. **Catalog listing (`ListWallpapers`):** Scans both the user's theme directory (`source: "local"`) and an optional fallback directory (`source: "fallback"`).

## Commands

```sh
kaiki assets [--json] list <theme-id>
kaiki assets [--json] import [--min-width=1920] [--min-height=1080] <theme-id> <file-path>
```
