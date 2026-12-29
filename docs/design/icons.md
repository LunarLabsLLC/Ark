# Ark icons

Verdict first:

1. **Iconsax files do not go into this repository or into any build made from it.** Neither Premium nor Free. This is Ark's own distribution policy, chosen to be conservative. It is not a ruling on what the Iconsax licences allow.
2. **Every build uses Phosphor Icons (MIT).** There is one set and no build flag.
3. Screens may be sketched with Iconsax through the Iconsax MCP. They are judged with Phosphor's drawings, because those are what ships. Code refers to icons by Ark's own names, so the set behind a name can change later without touching a screen.
4. A private Iconsax pack for LunarLabs-hosted builds stays off until Iconsax has answered in writing.

Licence texts were read on 2026-12-29. Quotations are verbatim, including their spelling.

## What the Iconsax MCP serves

The server describes itself as "Iconsax Free": "1210 unique icons · 7260 variants · 6 styles", with the line "Upgrade to Pro at iconsax.io for 50,000+ more icons". The styles are bold, linear, outline, bulk, broken and twotone.

So the MCP gives the Free set, not the Premium collection. Ark's Premium licence covers more than the MCP can return. Parcel's design system records the same count.

## What the Iconsax terms say

### Premium

From `https://docs.iconsax.io/license-and-terms/license`:

> Redistribution (Loose Icons): FORBIDDEN!

> Permitted Use: UNLIMITED! Personal and Commercial. Use them integrated into your final product.

> Digital Items: Max 500 Premium icons.

The same page lists, under what a Premium user may not do:

> Create an "Improved Set" and Upload to GitHub/Web for Public Download.

It gives "Transferable License" as "No" and the duration as "Per Plan (Active subscription / Life)."

From `https://docs.iconsax.io/license-and-terms/usage-manifesto` ("The Iconsax V2 Usage Manifesto", "Last Updated: may 10/2025"):

> STRICTLY FORBIDDEN: Resale / Sublicensing / Redistribution of FILES!

> You cannot sell, license, rent, or redistribute the icon files (SVG, fonts, etc.), neither loose nor in packs.

> The ONLY golden rule here is: The source files of the icons are NEVER delivered to the client or end-user.

> It is NOT general permission to redistribute Iconsax icons in any way.

Its definition of redistribution includes "offering, sharing, or facilitating the download of Iconsax icon files" and adds "This includes giving them directly to your clients or end-users as standalone files."

What it allows:

> Websites and applications (free, paid, subscription, even paid SaaS!..).

On the subscription ending, the manifesto says the permission "lasts as long as your subscription (Monthly/Annual for Pro/Team) is active and paid up", that "Premium icons that you have already downloaded and used INTEGRATED into Final Products" may stay, and that after cancelling "What you CANNOT do after cancelling is use Premium icons (not even those you already downloaded)" in new projects.

From `https://docs.iconsax.io/faqs/pingpong`:

> Premium License type? Proprietary.

> Transferable License? Negative! Personal.

> Resell/Reditribute/Sublicense icons Premium? STRICTLY FORBIDDEN!

### Free

The Free set is not open source either. The licence page titles the developer terms "1.B For Developers (Propietary Free Licensed)" and says:

> Permitted Use: Integrate into Source Code (Personal and Commercial).

> Redistribution (Loose Icons): Only as PART of code (w/ notice).

> NO loose files.

The FAQ at `https://docs.iconsax.io/faqs/pingpong` answers "Redistribute Free? NEVER!". Another FAQ page, `https://docs.iconsax.io/faqs/more`, describes the Free set as "CC BY 4.0" for designers and "MIT/Apache" for developers, which contradicts the licence page. The older `lusaxweb/iconsax` repository on GitHub has no licence file, and its issue 10, "Lisence", has been open since 26 October 2021.

### How this applies to Ark

What follows is a policy of the project. It is not a legal reading of the Iconsax terms and not legal advice.

- **No Iconsax drawing is committed or shipped**, from either set, in any build.
- The reasons are practical. Ark's repository is public, and its [licence](../../LICENSE) lets others use, change and distribute the software. It sets third-party notices (section 3) and LunarLabs branding (section 4) apart, and gives nobody a right to someone else's drawings. The Premium licence is described by Iconsax as personal and not transferable, and the right to use Premium icons in new work ends with the subscription. A long-lived open project should not depend on either.
- The Free developer terms do discuss sharing icons as part of code, with a notice. The Iconsax pages quoted above still disagree about what the Free licence is. Ark does not have to settle that, because Phosphor covers every name it uses.
- The limit of 500 Premium icons concerns digital items such as kits, as the [brand review](reviews/astra-brand-review-1.md#s4-separate-the-icon-policy-from-the-licence-interpretation) points out. It is not a reason for this policy.
- The terms never mention open-source projects or public repositories by name. Only a written answer from Iconsax would settle what is allowed, and nobody has asked yet.

Limit of this research: the manifesto page was read in part (about 40,000 of 69,000 characters in full, the rest from a summary). Nothing found in the later chapters changes the clauses quoted here.

## The fallback: Phosphor Icons

| | |
| --- | --- |
| Set | Phosphor Icons, `@phosphor-icons/core` 2.1.1 |
| Licence | MIT |
| Licence text | `https://raw.githubusercontent.com/phosphor-icons/core/main/LICENSE`: "MIT License", "Copyright (c) 2023 Phosphor Icons" |
| Size | 1,512 icons in each of six weights: thin, light, regular, bold, fill, duotone |
| Format | SVG on a 256 by 256 view box, `fill="currentColor"` |

MIT allows use, modification and redistribution in open and closed products, as long as the copyright and permission notice stay with the copies. The notice of version 2.1.1 is in [`THIRD_PARTY_NOTICES.md`](../../THIRD_PARTY_NOTICES.md) at the root of the repository, and every distributed copy of Ark carries it.

Why Phosphor and not another open set:

- It is the only open set checked that has all three styles Ark uses. Regular, fill and duotone stand in for Iconsax linear, bold and bulk, so navigation and tiles keep their weight in public builds.
- It has the infrastructure nouns Ark needs. Every name in the registry below exists in all three weights (checked against the repository's file list).

Also checked: Lucide (ISC, "Copyright (c) 2026 Lucide Icons and Contributors", with an MIT part for icons that came from Feather) and Tabler Icons (MIT, "Copyright (c) 2020-2026 Paweł Kuna"). Both are fine legally. Tabler publishes outline and filled, Lucide one outline style. Neither has a duotone, so the tile style would be lost.

## Styles and sizes

| Use | Ark style | Phosphor | Iconsax, for sketches |
| --- | --- | --- | --- |
| Controls, table rows, menus | `line` | regular | linear |
| Selected navigation item, filled status | `solid` | fill | bold |
| Arch tiles, empty states | `duotone` | duotone | bulk |

Ark's style names avoid "bold" on purpose: Phosphor also has a weight called bold, which is a thicker outline and not the filled style.

- Sizes: 16, 20 and 24 px (`--ark-icon-sm`, `-md`, `-lg`). No other sizes.
- Icons take `currentColor`. Duotone takes the tile's foreground; its second layer is the same colour at reduced opacity.
- One style per context. Never `line` and `solid` in the same row unless `solid` marks the selected item.
- An icon without a visible label has an accessible name. A decorative icon is hidden from assistive technology.
- Icons never carry status alone. A status is an icon, a word and a tone.

## Registry

Screens use Ark's names. One module in the web package maps each name and style to a drawing: `<Icon name="backups" />`. Nothing outside that module imports an icon package.

- The module is generated from `@phosphor-icons/core`, which holds the plain SVG files. `@phosphor-icons/react` is not used: the feasibility review found that each of its icons brings all six weights.
- There is no build flag and no second set. A path that no build uses is a path nobody tests.
- Lint keeps other drawings out: no `<svg>` or `<path>` outside this module, the proof glyphs, charts and the brand. Code pasted from the Iconsax MCP is the likely leak.
- The Iconsax column below is for sketching only.

### Navigation

| Ark name | Iconsax | Phosphor |
| --- | --- | --- |
| `overview` | `home-2` | `house` |
| `resources` | `devices` | `devices` |
| `backups` | `archive` | `archive` |
| `recovery` | `rotate-left` | `clock-counter-clockwise` |
| `policies` | `clipboard-tick` | `clipboard-text` |
| `repositories` | `driver` | `hard-drives` |
| `agents` | `cpu` | `cpu` |
| `integrations` | `link-2` | `plugs-connected` |
| `disaster-recovery` | `routing-2` | `path` |
| `activity` | `activity` | `pulse` |
| `settings` | `setting-2` | `gear` |
| `administration` | `security-user` | `user-gear` |

### Resources and objects

| Ark name | Iconsax | Phosphor |
| --- | --- | --- |
| `host` | `monitor` | `computer-tower` |
| `vm` | `3dcube` | `cube` |
| `container` | `box` | `package` |
| `cluster` | `hierarchy-square-3` | `tree-structure` |
| `database` | `data` | `database` |
| `volume` | `external-drive` | `hard-drive` |
| `application` | `category` | `squares-four` |
| `folder` | `folder-2` | `folder` |
| `file` | `document` | `file` |
| `recovery-point` | `layer` | `stack` |
| `schedule` | `calendar` | `calendar-blank` |
| `retention` | `hourglass` | `hourglass` |
| `encryption-key` | `key` | `key` |
| `locked` | `lock` | `lock` |
| `hold` | `flag` | `push-pin` |
| `denied` | `slash` | `prohibit` |
| `approval` | `profile-tick` | `user-check` |
| `fingerprint` | `finger-scan` | `fingerprint` |
| `namespace` | `maximize` | `bounding-box` |
| `organization` | `buildings-2` | `buildings` |
| `user` | `user` | `user` |
| `members` | `people` | `users` |
| `role` | `user-tag` | `identification-badge` |
| `api-token` | `key-square` | `password` |
| `audit` | `scroll` | `scroll` |
| `notification` | `notification` | `bell` |

Three meanings, three drawings, see [holds and locks](DESIGN.md#holds-and-locks):

- `locked` is an object lock at the storage, and nothing else.
- `hold` is a hold in Ark. The Free Iconsax set has no pin, so sketches use `flag`.
- `denied` is a missing right. It shares its drawing with the status `disabled`.

None of them is ever used for "verified". "Not visible" uses `hide`.

### Actions

| Ark name | Iconsax | Phosphor |
| --- | --- | --- |
| `run` | `play` | `play` |
| `stop` | `stop` | `stop` |
| `retry` | `rotate-right` | `arrow-clockwise` |
| `refresh` | `refresh-arrow` | `arrows-clockwise` |
| `restore` | `rotate-left` | `arrow-counter-clockwise` |
| `verify` | `scan` | `scan` |
| `download` | `document-download` | `download-simple` |
| `search` | `search-normal` | `magnifying-glass` |
| `filter` | `filter` | `funnel` |
| `sort` | `sort` | `sort-ascending` |
| `add` | `add` | `plus` |
| `edit` | `edit-2` | `pencil-simple` |
| `delete` | `trash` | `trash` |
| `copy` | `copy` | `copy` |
| `more` | `more` | `dots-three` |
| `show` | `eye` | `eye` |
| `hide` | `eye-slash` | `eye-slash` |
| `forward` | `arrow-right` | `arrow-right` |
| `compare` | `arrow-swap` | `arrows-left-right` |
| `export` | `export-arrow` | `export` |
| `external` | `send-square` | `arrow-square-out` |
| `menu` | `menu` | `list` |
| `sign-out` | `logout` | `sign-out` |
| `theme` | `moon` | `circle-half` |

### Status

| Ark name | Iconsax | Phosphor | Tone |
| --- | --- | --- | --- |
| `succeeded` | `tick-circle` | `check-circle` | success |
| `at-risk` | `danger` | `warning` | caution |
| `failed` | `close-circle` | `x-circle` | danger |
| `note` | `info-circle` | `info` | info |
| `queued` | `clock` | `clock` | neutral |
| `skipped` | `minus-circle` | `minus-circle` | neutral |
| `disabled` | `slash` | `prohibit` | neutral |

Running work is shown by the progress ring component, not by an icon.

There is no pause icon: no job can be paused. Every Phosphor name above exists in regular, fill and duotone in `@phosphor-icons/core` 2.1.1, checked against the package's file list. Every Iconsax name exists in the Free set the MCP serves; the drawing behind `maximize` was not looked at. The table is the starting registry; add a row here before using a new icon.

## Drawn in-house

These are Ark's own paths. They are the same in every build.

| Glyph | Why it is not from a set |
| --- | --- |
| Proof glyphs: `none`, `created`, `verified`, `tested`, `verified-tested`, `failed` | The product's central signal. It must not change with the icon set. Specified in [`DESIGN.md`](DESIGN.md#proof-of-a-recovery-point). One source: the six SVG files in `packages/brand/icons/proof/`, read by the proof sheet and by the web package |
| `tick`, `close`, `chevron` | Drawn on the 16 px grid for checkboxes, dismiss buttons and disclosure, where set icons go soft. They arrive with the web package |
| The Ark mark | Brand, from `packages/brand` |

## Third-party logos

Proxmox, Kubernetes, PostgreSQL, MySQL, MariaDB, MongoDB, Redis, S3 vendors and Docker have their own marks and their own trademark rules. They are not part of either icon set and not part of this decision. Until each one's usage policy has been read and recorded, integrations show the generic type icon and the product's name in text.

## Notice

Every distributed copy of Ark carries Phosphor's MIT notice. It is in [`THIRD_PARTY_NOTICES.md`](../../THIRD_PARTY_NOTICES.md) at the root of the repository, the third-party licence file that section 3 of Ark's licence asks to keep. Phosphor files are already in the repository: 20 unchanged files from version 2.1.1 sit in [`packages/brand/tools/phosphor`](../../packages/brand/tools/phosphor) with their `LICENSE`, so that the specimen in [`preview.png`](../../packages/brand/proof/preview.png) is drawn with the icons that ship. They are read only by `proof.py`. The notices file names them, and the first commit that includes them includes it. If Iconsax icons are ever shipped in a private build, their attribution guide asks for the notice to be kept, in the form "// Icon assets from Iconsax - https://iconsax.io".

## Decisions for the owner

1. **Private Iconsax pack, yes or no.** Option A is what this page now describes, and both reviews keep it: Phosphor everywhere, Iconsax for sketches only. One look and no private build path. Option B: LunarLabs-hosted builds inject an Iconsax pack from a private source at build time. B needs a written answer from Iconsax that compiled icons in a hosted application built from an otherwise open repository are within the Premium licence. It means the hosted product and the self-hosted product look different, and it would bring back a build flag.
2. **Which licence is held.** The task calls the licence Premium. The MCP serves Free. Confirm the plan (Pro, Team or Lifetime) and who the licensee is, because the licence is personal and not transferable.
3. **Third-party logos.** Whether to use vendor marks in the integration screens at all.
