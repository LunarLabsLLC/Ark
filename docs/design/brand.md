# Ark brand

**Rook in Patina** is the owner's choice for Ark, the self-hosted backup and disaster recovery platform from LunarLabs LLC. Write the name **Ark**. The tagline is **Preserve what matters.**

[Kit sheet](../../packages/brand/proof/kit-sheet.png) · [One-page guide](../../packages/brand/Ark-Brand-Guide.pdf) · [Before and after](../../packages/brand/proof/refinement.png) · [Contrast and colour vision](contrast.md)

## Rook

Three battlements sit above an open gate. One cut rises from left to right through the tower. The solid crown suggests protection. The doorway leaves a way back to the data.

<a id="concept-the-keep"></a>

The owner chose [sketch 02](../../packages/brand/sketches/02-rook.svg) and [Patina](../../packages/brand/sketches/colour-sheet.png). This replaces the Keep proposal discussed in earlier reviews. The original comparison sheets in `sketches/` record the selection. Use the artwork in `logo/` for production.

### Construction

The [master](../../packages/brand/tools/art.json) fits an 88-unit square inside a 100-unit box. The crown has three 20-unit blocks, two 14-unit gaps and 1.5-unit corner turns. The cut is about 7.5 units wide at the centre. The gate has a 25-unit semicircular opening above two level feet. The [construction drawing](../../packages/brand/proof/construction.png) shows the grid.

The app tile places the centre of the mark's box five units right and nine units below the centre of its 1024-unit canvas to balance the weight of the crown. Maskable artwork uses a smaller, centred drawing. For motion, use the two paths in [parts.svg](../../packages/brand/logo/mark/parts.svg), `crown` and `gate`. Both pieces share a single fill.

### Clear space

Measure the height **H** of the visible tower, from the battlements to the feet. Leave **H/4** free on every side of the mark or the entire lockup. A 32 px tower needs 8 px on each side. Keep the internal spacing in the supplied lockups.

### Small sizes

| Artwork | Minimum | Use |
| --- | --- | --- |
| [Micro](../../packages/brand/logo/mark/micro.svg) | 16 px | Hand-drawn on a 16 px grid, with three four-pixel blocks, a two-pixel cut at the centre and a four-pixel doorway. Use through 23 px |
| [Compact](../../packages/brand/logo/mark/compact.svg) | 24 px | Separate 32 px drawing for 24–39 px, with a three-pixel cut at the centre at 32 px |
| [Master](../../packages/brand/logo/mark/primary.svg) | 40 px | Standalone mark, larger icons and display artwork |
| [Small lockup](../../packages/brand/logo/small/primary.svg) | 16 px tall | Flat mark with outlined lettering in tight navigation |
| [Horizontal](../../packages/brand/logo/horizontal/primary.svg) | 24 px tall | Default signature |
| [Stacked](../../packages/brand/logo/stacked/primary.svg) | 56 px wide | Square and portrait spaces |
| [Tagline](../../packages/brand/logo/tagline/primary.svg) or [stacked tagline](../../packages/brand/logo/stacked-tagline/primary.svg) | 168 px wide | Welcome screens, README and social artwork |

Use `primary` on white, `reverse` on deep teal, `white` on solid Patina 600, and `black` or `currentColor` where only one ink is available. Use a flat mark in product navigation. The gradient is for larger identity artwork, app tiles, banners and stages.

### Misuse

Keep the sweep, the opening and the proportions intact. Never stretch, mirror, outline, close the cut, split the colours, add effects to the bare mark or use it to indicate successful recovery. [Examples of misuse](../../packages/brand/proof/misuse.png) show what to avoid.

The arch in [resource tiles and proof glyphs](DESIGN.md#proof-of-a-recovery-point) echoes the gate. A created backup, a full integrity check and a tested restore are separate facts. Each gets its own words and evidence. The Rook never certifies an operation.

## Patina

The highlights move from pale green to verdigris before the ramp deepens to teal. This keeps Ark distinct from Aether's cyan-to-blue gradient. The brand accent stays **#047781**. All stops use sRGB and follow the line from (35, 2) to (65, 96) in the master box.

| Ramp | 0% | 32% | 63% | 100% |
| --- | --- | --- | --- | --- |
| Mark | #9EE7BD | #44C39E | #087F7C | #003B43 |
| Reverse | #DCFBE5 | #91E6BF | #50CEB1 | #249EA3 |
| App tile | #74D7A4 | #079A80 | #005C60 | #002D37 |
| White against each mark stop | 1.44:1 | 2.20:1 | 4.84:1 | 12.30:1 |
| White against each tile stop | 1.75:1 | 3.53:1 | 7.78:1 | 14.68:1 |
| Reverse against dark canvas | 12.36:1 | 9.30:1 | 7.04:1 | 4.23:1 |

The lighter stops cannot carry white text. Never place a form, control, list or body copy on those gradients. The porcelain icon uses white through its midpoint, fading to #DCF7EF at the foot with two soft shadows behind it.

### Light and dark

| Role | Light | Dark |
| --- | --- | --- |
| Sunken / canvas / surface / raised | #EEF5F6 / #FFFFFF / #FFFFFF / #FFFFFF | #05252B / #103238 / #193A40 / #224349 |
| Primary / secondary text | #05252B / #506569 | #F7FBFC / #C6D4D7 |
| Accent fill / label | #047781 / #FFFFFF · 5.30:1 | #52BDC4 / #00242B · 7.33:1 |
| Danger fill / label | #720D23 / #FFFFFF · 11.68:1 | #FFD1C9 / #00242B · 11.82:1 |
| Links and focus | #025E68 | #88D7DA |

Patina identifies an action, link, focus or selection. Never use it to signal health. The danger fill is darker in light mode (relative luminance 0.040 against 0.148) and lighter in dark mode (0.711 against 0.422). The fills alone have ratios of 2.20:1 and 1.61:1, respectively. Always distinguish actions by name and show a distinct icon and words for every status.

The [colour-vision check](contrast.md#colour-vision) compares accent and danger in OKLab. Under simulated protanopia, deuteranopia and tritanopia their distances are 0.27, 0.17 and 0.29 in light mode and 0.11, 0.18 and 0.24 in dark mode. The closest of those pairs is dark mode under protanopia. A simulation cannot establish that everyone will distinguish a pair.

## Typography

The Ark wordmark is custom heavy sans lettering with a 72-unit cap height. The tagline is Archivo Medium, converted to paths from the bundled Latin font. The lockups and banners contain outlines and work without installed fonts. Use Archivo 700 for headings and Inter 400, 500 and 600 for interface text. JetBrains Mono remains the preferred code face in the token stack and is not bundled.

[Archivo](../../packages/brand/design/fonts/Archivo-OFL.txt) and [Inter](../../packages/brand/design/fonts/Inter-OFL.txt) are distributed under SIL Open Font License 1.1. Keep both licence files, copyrights and [third-party notices](../../THIRD_PARTY_NOTICES.md#fonts) with the font files. The [OFL FAQ, section 1.1](https://openfontlicense.org/ofl-faq/) covers using outlines in logos. The [Phosphor mapping](icons.md) and the six hand-drawn [proof glyphs](../../packages/brand/icons/proof/) are unchanged.

## Files

Paths below are relative to [packages/brand](../../packages/brand/).

| Path | Contents |
| --- | --- |
| `logo/` | Mark, outlined wordmark and all five lockup layouts in primary, reverse, black, white and inline currentColor variants |
| `icons/app/`, `icons/ios/`, `icons/macos/` | Rounded and full-bleed tiles, opaque 1024 px light, dark and tinted AppIcon set, macOS ICNS with a 100-unit margin |
| `icons/windows/`, `icons/linux/` | Nine-frame ICO and hicolor PNGs plus scalable SVG |
| `icons/android/` | Adaptive background, foreground and monochrome SVGs, resource XML and five density sets with legacy icons |
| `icons/toolbar/`, `icons/tray/` | 20 px toolbar template and 16 px light and dark tray artwork |
| `web/` | Theme-aware SVG favicon, 16/32/48 px PNG and ICO, 180 px touch icon, 192 and 512 px regular and maskable icons, manifest fragment |
| `banners/` | Light and dark 1280 × 320 README, 1280 × 640 social and 1200 × 630 Open Graph artwork in SVG and PNG |
| `design/colors.json`, [tokens](../../packages/tokens/) | Brand colours, interface roles, CSS and JSON |
| `proof/` | One overview, also available under the existing `preview.png` name, plus refinement, construction, misuse, concepts and recovery states |

### Rebuild

From the repository root, render the tokens before the specimens. The tools use Bun, Python 3.10+ with the standard library, librsvg's `rsvg-convert`, Fontconfig and ImageMagick 7. The supplied outlines and local fonts are the only lettering inputs.

```sh
bun packages/tokens/scripts/build.ts
python3 -I -B packages/brand/tools/export.py
python3 -I -B packages/brand/tools/proof.py
```

The token renderer checks 390 contrast pairs before writing CSS and the report. The [exporter](../../packages/brand/tools/export.py) checks dimensions, opacity, alpha channels, the two small favicon cuts, ICO entries and ICNS frames. The [proof renderer](../../packages/brand/tools/proof.py) writes the review images and the single-page PDF. The Backups examples are static design specimens with illustrative data.

## Look-alike check

The visual search on 29 December 2026 covered rook, tower and castle marks in backup, storage, security and infrastructure software, including Apple App Store and Google Play listings.

| Neighbour | Visual comparison |
| --- | --- |
| [CNCF Rook](https://rook.io/) · [colour icon](https://raw.githubusercontent.com/cncf/artwork/main/projects/rook/icon/color/rook-icon-color.svg) | Closest match. This Kubernetes storage project also has three battlements, a separation and an arched opening. Its blue outline has a straight horizontal break, a round-bottomed body and an enclosed window. Ark uses solid flared feet, a rising cut and a gate open to the baseline. Keep “Rook” as the drawing's internal name. |
| [Rook Security](https://capstone.cse.msu.edu/2017-08/other-links/downloads/project-plan-examples/team-rook-project-plan.pdf#page=1) | The historical security logo shares the flared base. It has thin black sides and a hollow tower with no curved separation. |
| [Castle](https://castle.io/) · [identity study](https://blog.castle.io/introducing-the-new-castle/) | A white battlement in a blue circle. Its resemblance is strongest at favicon size, where the crenellations dominate. |
| [Tower Password Manager on the App Store](https://apps.apple.com/us/app/tower-password-manager/id6764791919) | A notched crest with a white keyhole on a dark tile. The pointed base and blue-to-pink fill separate it from Ark. |
| [Fortress Password Manager on Google Play](https://play.google.com/store/apps/details?hl=en&id=net.fortresshub.passmanager) | The name suggests a tower. The listing inspected shows a wizard and lock. |
| [Arq Backup](https://www.arqbackup.com/) · [icon](https://www.arqbackup.com/images/ArqIcons/icon_256x256.png) | A close-sounding name in backup software. Its blue shield contains white layers. |

**This is not a trademark clearance.** Have counsel check the name, shape and colour before public release. Check the installed app in a real dock, home screen, browser tab and dark toolbar before distribution. The rendered proofs cover artwork and sizes only.
