# Third-Party Notices and Asset Attribution

KaikiDE code and configuration templates are licensed under the [MIT License](LICENSE).
Bundled visual assets under `configs/wallpapers/`, `configs/logos/` and `configs/moved/logos/` carry their respective provenance and licenses (0% AI-generated):

## `kage` Wallpaper — Public Domain

- **File:** `configs/wallpapers/kage/01-hiroshige-full-moon.jpg`
- **Author:** Utagawa Hiroshige
- **Source:** https://upload.wikimedia.org/wikipedia/commons/b/b2/Hiroshige_Full_moon_over_a_mountain_landscape.jpg
- **License:** Public Domain (`PD-Old-Art`)

## Fastfetch logos — CC-BY-4.0

The `kage` and `shiro` fastfetch logos are derived from sketches by David Revoy (Pepper&Carrot), licensed under Creative Commons Attribution 4.0 International (CC-BY-4.0) — https://creativecommons.org/licenses/by/4.0/.

**Changes:** each sketch was cropped to one character, its pencil lines extracted into an alpha mask (grayscale, level, negate, light dilation so strokes survive a 22-column render) and scaled to 512×512 with ImageMagick. KaikiDE paints the mask in the active theme's accent color when it writes the fastfetch config. SHA-256 sums of the derived files are in `configs/assets/manifest.json`.

| File | Character | Source |
|---|---|---|
| `configs/logos/kage.png` | Carrot (emotion study) | https://www.peppercarrot.com/0_sources/0ther/sketchbook/hi-res/2017-08-10_Carrot-emotion-study_by-David-Revoy.jpg |
| `configs/moved/logos/shiro.png` | Shichimi (quick sketch) | https://www.peppercarrot.com/0_sources/0ther/sketchbook/hi-res/2017-01-14_shichimi-quick-sketch_by-David-Revoy.jpg |

## Sound theme — generated, MIT

`configs/sounds/kaiki-shrine/` (the Shrine sound theme: `index.theme` and `stereo/*.wav`) is rendered by KaikiDE's own `tools/soundgen` from oscillators and filtered noise (`make sounds`). It contains no recorded or third-party audio and is covered by the project's MIT license.

## Gaze window effects — original, MIT

`internal/anim/gaze/` (manifests, shaders and C sources) is original KaikiDE work under the project's MIT license; no artwork or code of hyprimate is copied. The compiled `*.wasm` files are built with WASI SDK 25.0 against hyprimate's public SDK headers (Apache-2.0) and link math and memory functions of wasi-libc, which come from musl (MIT, Copyright © 2005-2020 Rich Felker, et al.).

## hyprimate patch — Apache-2.0

`internal/anim/patches/hyprimate.patch` changes hyprimate (https://github.com/JustinBacher/hyprimate, commit `183a8bf42e60930ecc4934f02ac0d29c6c47da44`, Apache-2.0) and quotes lines of it. The patch is offered under the same license. `kaiki anim build-hyprimate` downloads hyprimate itself and applies the patch on the user's machine.

## Original art

`configs/moved/logos/yomi.png`, the Yomi fastfetch logo (a jiangshi with spirit flames), is an original drawing by lapisu made for KaikiDE and is covered by the project's MIT license. KaikiDE paints it in the active theme's accent color, like the other logos.
