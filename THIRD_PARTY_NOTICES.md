# Third-Party Notices and Asset Attribution

KaikiDE code and configuration templates are licensed under the [MIT License](LICENSE).
Bundled visual assets under `configs/wallpapers/` and `configs/logos/` carry their respective provenance and licenses (0% AI-generated):

## `yomi` Wallpaper — CC-BY-4.0

- **File:** `configs/wallpapers/yomi/01-system-dark-david-revoy.jpg`
- **Author:** David Revoy (Pepper&Carrot)
- **Source:** https://www.peppercarrot.com/0_sources/0ther/wallpapers/hi-res/2016-12-04_System-dark_by-David-Revoy.jpg
- **License:** Creative Commons Attribution 4.0 International (CC-BY-4.0) — https://creativecommons.org/licenses/by/4.0/
- **Changes:** None (distributed unmodified, SHA-256 `d3b54c58dec2c1e82800428df707b973afe40a56455ef2a709ddded5e3b3a386`).

## `kage` Wallpaper — Public Domain

- **File:** `configs/wallpapers/kage/01-hiroshige-full-moon.jpg`
- **Author:** Utagawa Hiroshige
- **Source:** https://upload.wikimedia.org/wikipedia/commons/b/b2/Hiroshige_Full_moon_over_a_mountain_landscape.jpg
- **License:** Public Domain (`PD-Old-Art`)

## `shiro` Wallpaper — Public Domain

- **File:** `configs/wallpapers/shiro/01-tohaku-pine-trees.jpg`
- **Author:** Hasegawa Tohaku (Tokyo National Museum)
- **Source:** https://commons.wikimedia.org/wiki/File:Hasegawa_Touhaku_-_Pine_Trees_-_Google_Art_Project.jpg
- **License:** Public Domain (`PD-Old-Art`)

## Fastfetch logos — CC-BY-4.0

The `kage` and `shiro` fastfetch logos are derived from sketches by David Revoy (Pepper&Carrot), licensed under Creative Commons Attribution 4.0 International (CC-BY-4.0) — https://creativecommons.org/licenses/by/4.0/.

**Changes:** each sketch was cropped to one character, its pencil lines extracted into an alpha mask (grayscale, level, negate, light dilation so strokes survive a 22-column render) and scaled to 512×512 with ImageMagick. KaikiDE paints the mask in the active theme's accent color when it writes the fastfetch config. SHA-256 sums of the derived files are in `configs/assets/manifest.json`.

| File | Character | Source |
|---|---|---|
| `configs/logos/kage.png` | Carrot (emotion study) | https://www.peppercarrot.com/0_sources/0ther/sketchbook/hi-res/2017-08-10_Carrot-emotion-study_by-David-Revoy.jpg |
| `configs/logos/shiro.png` | Shichimi (quick sketch) | https://www.peppercarrot.com/0_sources/0ther/sketchbook/hi-res/2017-01-14_shichimi-quick-sketch_by-David-Revoy.jpg |

## Sound theme — generated, MIT

`configs/sounds/kaiki-shrine/` (the Shrine sound theme: `index.theme` and `stereo/*.wav`) is rendered by KaikiDE's own `tools/soundgen` from oscillators and filtered noise (`make sounds`). It contains no recorded or third-party audio and is covered by the project's MIT license.

## Original art

`configs/logos/yomi.png`, the Yomi fastfetch logo (a jiangshi with spirit flames), is an original drawing by lapisu made for KaikiDE and is covered by the project's MIT license. KaikiDE paints it in the active theme's accent color, like the other logos.
