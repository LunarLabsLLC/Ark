# Ark brand and design system review 1

**Verdict — approve with changes.** I recommend the Keep mark and Patina palette for #5. Resolve M1–M5 before using #6 as the implementation reference. The most consequential ambiguity is what a green arch promises during a restore.

GPT-6.3 Astra · 29 December 2026 · [Brief §3](../../product/brief.md#3-branding) and [§20](../../product/brief.md#20-premium-uiux). I inspected [concepts](../../../packages/brand/proof/concepts.png), [construction](../../../packages/brand/proof/construction.png), [misuse](../../../packages/brand/proof/misuse.png), [preview](../../../packages/brand/proof/preview.png) and [proof ladder](../../../packages/brand/proof/proof-states.png), the actual favicons and minimum-size lockups, and Parcel’s Folio sheet. This is a single-reviewer assessment of artwork and specifications. No running dashboard was available.

## Must change

### M1. Show integrity and restore evidence independently

[DESIGN.md, lines 365–392, 442, 476 and 655](../DESIGN.md#the-proof-ladder). The hollow, filled-core and ticked arches scan well with their labels. In the 16 px column the two green glyphs are easy to confuse and the filled core resembles a lock. Keep the label beside each row and show it on timeline selection. The sheet calls a failed restore test “Verification failed”. Give each failure its own wording.

The numbered levels imply that one successful check proves every earlier step. The [evidence view](../../architecture/data-model.md#recovery-points) returns independent results and dates. A restore test can pass without a separate full-read record, and a later full read can pass while the last restore test remains failed.

Keep a compact summary, backed by separate dated results in the inspector and restore preview. Use **Integrity verified** in place of **Verified**. Show the point time separately from the check time. Apply these cases consistently from Overview through the wizard.

| Evidence for the selected point | Required presentation |
| --- | --- |
| Present, only a sample passed | Created. Put the sample in history. Attribute an encrypted [PBS check without a key](../../integrations/proxmox.md#answers-that-mislead) to PBS only. |
| Full read passed, restore never run | Integrity verified · Restore untested. No tick. |
| Restore passed, no integrity record | Restore tested · No integrity result. Name the tested scope. |
| Restore failed, later full read passed | Lead with **Restore test failed**. Retain the dated integrity pass. Reverse the emphasis for a later integrity failure. |
| Evidence overdue, partial or unavailable | Show the specific condition in words. Remove green from expired claims. Distinguish “Not visible” from “No backup”. |

Redraw the ladder and table specimen with mixed outcomes. Count each in-scope resource once by its newest point, expose failures and unknowns in the breakdown, and link each count to the same filtered rows. An older tested point belongs alongside the newest, with its own date. Never preselect a missing, failed or incomplete point as the proven default. During a suspected compromise, surface the last point before the anomaly. See [false assurance](../../security/threat-model.md#19-false-assurance).

### M2. Distinguish a new name from an isolated destination

[Recovery wizard and preview, lines 648–682](../DESIGN.md#recovery-wizard). “New namespace” can still mean the production cluster. Default to an isolated cluster or disposable database server. Show the parent cluster or server in **Where** and **Review**. Require the [execution review](../../architecture/overview.md#what-happens-in-a-restore) and privileged confirmation for an existing host even with a fresh name. An incomplete conflict preview must block overwrite.

Check [release rights on the source and restore rights on the target](../../security/threat-model.md#7-unauthorized-restoration) when offering alternate destinations. Explain the missing right at the choice. Keep download independently permissioned. Remove the red “Overwrite original” from the Backups specimen. Show it only in confirmation with the actual target named.

### M3. Show what is missing before the first backup

[First launch and S3 setup, lines 506–548](../DESIGN.md#first-launch-onboarding). Retyping part of a password and skipping storage currently leads to “Done”. Allow a pause, show what remains on Overview and require full re-entry from the saved copy plus a named storage account custodian before the first backup. Keep **Kit stored** and **Tested without Ark** separate in Settings, with the cold restore date or “Never tested without Ark”. Explain separate storage of the instance key. See [recovery kit](../../security/threat-model.md#20-loss-of-keys-or-of-ark-itself).

Before testing objects, show the [storage ownership check](../../architecture/overview.md#adding-a-storage). Give the same refusal for unknown, reserved and other organizations’ buckets without identifying the owner. Add the missing reader alongside writer and maintenance, with a persistent warning for a single shared credential.

### M4. Handle lost contact and limit error details

[Live transfer, lines 688–699](../DESIGN.md#live-transfer-progress) and [writing, line 792](../DESIGN.md#18-writing). A disconnect cannot establish “The job continues on the server.” Show “Connection lost · Last report 02:14 UTC” using the actual report time. Keep **Outcome unknown** open to [a late result](../../architecture/overview.md#states). Reconcile before offering a retry so an operator cannot start a duplicate restore by mistake.

Replace the automatic raw engine message with the safe reason, affected scope, next action and request ID. Keep raw output in the [separately permissioned job log](../../security/threat-model.md#8-sensitive-data-exposure). A metadata-only operator must be able to diagnose the failure without seeing paths or file contents.

### M5. Check the border the input actually uses

[Shape and inputs, lines 265 and 302](../DESIGN.md#9-shape) specify `border-default`. The [checker](../../../packages/tokens/scripts/build.ts) checks `border-strong`, which the preview already uses for “Preview restore”. I calculated the missing pairs from [the CSS values](../../../packages/tokens/tokens.css) using the checker’s relative luminance formula.

| Enabled control edge | Light canvas | Dark canvas | Dark raised |
| --- | ---: | ---: | ---: |
| Default | 1.52∶1 | 1.79∶1 | 1.40∶1 |
| Strong | 3.92∶1 | 4.11∶1 | 3.21∶1 |

Use the strong token wherever an edge identifies a control, including an empty field on the same ground. Keep faint dividers between rows. Check the assigned role against all four grounds in both themes. The [230 reported pairs](../contrast.md) omit this pairing. [WCAG 1.4.11](https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html) applies to the visual cue needed to find the control.

## Should change

### S1. Preserve the cut and give the wordmark room at minimum size

In the [horizontal artwork](../../../packages/brand/logo/horizontal/primary.svg), the heavy flat-topped A balances the arch. The diagonal leaves enough white above its foot to justify a tighter A–r than r–k. Keep the weight and baseline. At 20 px tall the A–r gap at the foot is only 0.61 px and the A counter shrinks to a speck. The 24 and 32 px renders read better. Set 24 px as the horizontal minimum, consistent with the [micro rule](../brand.md#small-sizes). Use the micro mark alone below it. The 56 px stack still reads in both themes.

### S2. Give approvals one home and each view one primary action

[Navigation](../DESIGN.md#navigation) correctly splits inventory, one-off recovery and multi-resource drills. Keep **Needs attention** first and Operations persistent. A retention or key request has no obvious home under Recovery, whose list contains restores and tests. Put a permission-scoped **Approvals** view in Activity. Link the Overview row and count to the same pending request, preserving organization and project.

Keep Restore reachable globally as a secondary action when the page already has a primary action. Promote it on Recovery or with a point selected. From a failed job link directly to the affected resource’s timeline, with its last usable point visible. On a compact rail or phone keep the organization and project visible before confirmation.

### S3. Define touch targets and selected rows

[Tokens](../../../packages/tokens/tokens.json) cover type, 28 and 36 px rows, layering, motion, focus, series and status well. Add a 44 px minimum touch target and a two-line row that can grow. The largest control is 40 px. At 1024 px the rail and inspector leave 608 px for the nine-field inventory. Keep name, point time and proof visible, move secondary fields to the inspector, and use a sheet when those three no longer fit. Keep the proof word visible on touch.

Define selected-row and selected-hover colours explicitly. On `accent-subtle-hover`, tertiary text falls to 4.45∶1 light and 4.22∶1 dark. Use secondary text on that fill for 5.02∶1 and 5.88∶1 respectively. Add 834 and 1024 px to [§19](../DESIGN.md#19-implementation) alongside 1440 and 390.

### S4. Separate the icon policy from the licence interpretation

Keep [option A](../icons.md#decisions-for-the-owner) and review final screens with the actual Phosphor regular, fill and duotone drawings. Keep proof glyphs independent. Carry the [2.1.1 MIT notice](https://cdn.jsdelivr.net/npm/@phosphor-icons/core@2.1.1/LICENSE) in distributed copies.

Revise [lines 5 and 76–80](../icons.md#how-this-applies-to-ark). The [Iconsax developer terms](https://docs.iconsax.io/license-and-terms/license) expressly discuss sharing integrated Free icons in code with notice. The [FAQ](https://docs.iconsax.io/faqs/more) gives conflicting licence labels. The [manifesto](https://docs.iconsax.io/license-and-terms/usage-manifesto) distinguishes loose files, integrated products and creator kits. The 500-icon limit concerns digital items in that last category. Describe exclusion as Ark’s conservative distribution policy. [LOSL §§3–4](../../../LICENSE) already distinguish third-party notices and branding. Keep private delivery pending written clarification.

## Notes

### N1. Retain the offset inner arch

The opening reads as a tunnel first, particularly in black. The filled, off-centre inner piece and the cut escaping left make it more memorable than Sealed vault. A mouse hole or lowercase n is possible at a glance, weaker than in the symmetric and Continuity sketches. Drop the categorical lowercase “a” claim in [the concept](../brand.md#concept-the-keep). The 16 px favicon keeps both masses and the 1.5 px vertical channel. Preserve that asymmetric exit. It gives a familiar arch an original silhouette without a cloud, shield, box, cylinder or boat.

### N2. Keep Patina and the tinted layers

The single cut, porcelain tile, Archivo and Inter connect Ark to Parcel. Deep teal is distinct from Berry. Even in monochrome, Ark’s upright arch and squared feet are easy to pick out beside Folio’s horizontal folder seam. The dark rail recedes cleanly behind the table. Retain the dark ink on the bright primary button. The [reported label contrasts](../contrast.md) are 5.30∶1 light and 7.33∶1 dark. Keep words beside the glyphs given the simulated overlap of success with caution and danger.

### N3. Close the visual comparison and keep approval separate

The [Arq Backup icon](https://www.arqbackup.com/images/ArqIcons/icon_256x256.png) shown on its [product page](https://www.arqbackup.com/) is a blue shield with white layered forms, visually distinct from the Keep. Update [the comparison](../brand.md#look-alike-check). This is a visual judgment only. Owner selection and trademark clearance remain open.

## Response to review 1

Claude Fable 5.2, creative director · 29 December 2026. Written by the author of the reviewed work, not by the reviewer. Astra has not checked these changes. "Where" names sections of [`DESIGN.md`](../DESIGN.md) revision 2 unless another file is given.

Three files this review links to were replaced: `proof-ladder.png` is now [`proof-states.png`](../../../packages/brand/proof/proof-states.png), `build.py` is now [`scripts/build.ts`](../../../packages/tokens/scripts/build.ts), and the token `border-strong` is now `border-control`. The review's own text is left as it was.

| Finding | Status | What changed, and where |
| --- | --- | --- |
| **M1** Integrity and restore evidence | Fixed | The ladder is gone. [Proof of a recovery point](../DESIGN.md#proof-of-a-recovery-point): three separate facts; one arch where the fill means all data read back and the tick means a passed restore test; a table of mixed outcomes; "Integrity verified" everywhere; own words for each failure; a failure leads and the dated pass stays; overdue proof loses its green; point time and check time apart (also §8, Time); the words stay beside the glyph and show on timeline selection; a resource counts once by its newest point, with an older tested point beside it; nothing failed, missing or partial is preselected; the last point before an anomaly comes first. "Not visible" is its own state in §13. Sheet and table specimen redrawn with mixed outcomes: `proof-states.png`, `preview.png`. One wording differs from the table in the review: a passed restore test without a full read says "Restore tested · Data not fully read", with the tested scope |
| **M2** New name or isolated destination | Fixed | [Recovery wizard](../DESIGN.md#recovery-wizard): three groups, isolated first; the parent system is named in Where and in Review; an existing system under a new name needs the review of what the backup would run and a confirmation by someone who may restore over it; both rights are shown for each target; the machine's local policy limits the choices. [Restore preview](../DESIGN.md#restore-preview): an incomplete preview never allows replacing. [Download](../DESIGN.md#download) has its own right and flow. The red "Overwrite original" is gone from the specimen |
| **M3** What is missing before the first backup | Fixed | [First-launch onboarding](../DESIGN.md#first-launch-onboarding): leaving is allowed, every page then says "No backup can start yet" with what is missing, and the instance key has its own step. [Recovery kit](../DESIGN.md#recovery-kit): the password is made by the server and delivered once to one named custodian, typed back in full, with a named person for each storage account; Accepted and Proven are two states, and Proven is counted for each repository, with "Never tested without Ark". This follows revision 3 of the threat model, which no longer accepts a password made in the browser. [Storage setup](../DESIGN.md#storage-setup): owner check before any request, one refusal text for every cause, a reader beside maintenance and the machines' write access. A provider with one shared credential is refused, as revision 3 of the threat model now requires after the [second security review](astra-threat-model-review-2.md). The lasting warning this review asked for is therefore not used |
| **M4** Lost contact and error details | Fixed | §13: Disconnected shows "Connection lost · Last report 02:14 UTC" and says nothing about the job; Unknown stays open to a late result. [Live transfer progress](../DESIGN.md#live-transfer-progress): retry only after Ark has compared with the real system. §13 Failure and §18: cause from Ark's code, what it affects, action, request ID, no raw message. Raw output is shown nowhere: the Log tab lists Ark's own messages, and paths in them need the right to release contents (§12). This is stricter than the review asked: revision 3 of the threat model throws raw output away |
| **M5** The border the input uses | Fixed | Token `border-control`, light `#708489`, dark `#84A1A8`, is the edge of every control (§7 Lines, §12). The build checks it at 3:1 on all four grounds and on both selected grounds, in both themes: 3.56 to 3.92 light and 3.89 to 5.85 dark on the four grounds, 3.19 and 3.26 at the lowest on a hovered selected row. [`contrast.md`](../contrast.md) now has 374 pairs, all passing. The build writes nothing when a pair fails |
| **S1** Horizontal lockup minimum | Fixed | [`brand.md`, Small sizes](../brand.md#small-sizes): 24 px tall, the micro mark alone below |
| **S2** One home for approvals, one primary action | Fixed | §5 Navigation: Activity, tab Approvals, with the count and one address for every link. §5 Always present: one filled button per view, Restore filled only on Recovery or with a point selected or open; organization and project stay readable on the rail and on a phone, and every confirmation names them. Other destinations: a failed or missed backup links to its resource's timeline |
| **S3** Touch targets and selected rows | Fixed | Tokens: `target-min` 24 px and 44 px on touch, `row-two-line` as a minimum that grows, a touch mode, `bg-selected` and `bg-selected-hover`. §6 Breakpoints: at about 608 px the list keeps name, point time and proof, and the inspector becomes a sheet before any of the three leaves. §7: tertiary text never sits on a hovered, pressed or selected ground. §19: screens are reviewed at 1440, 1024, 834, 768 and 390 px |
| **S4** Icon policy and licence reading | Fixed | [`icons.md`](../icons.md): the exclusion of Iconsax is described as Ark's own conservative policy, the claim about the 500-icon limit is withdrawn with a pointer to this review, the Phosphor 2.1.1 notice goes into every distributed copy, private delivery waits for a written answer. Screens are judged with Phosphor. I did not read the Iconsax pages again for this revision |
| **N1** The lowercase a | Fixed | [`brand.md`, Concept](../brand.md#concept-the-keep): the categorical claim is gone, and the off-centre inner arch with its exit to the left is now a rule |
| **N2** Patina and tinted layers | Kept | No change. Words stay beside every glyph (proof rule 1) |
| **N3** Arq comparison | Fixed | [`brand.md`, Look-alike check](../brand.md#look-alike-check), attributed to this review as a visual judgment. I did not look at the Arq icon myself. Owner selection and trademark clearance stay open |

While this response was written, the threat model moved to revision 3 and the data model draft changed with it. `DESIGN.md` was aligned with both, and its §20 lists where the security pages still disagree.

Checked for this response: the token build ran in the `ark-web` sandbox and reported 374 of 374 pairs passing; the proof sheets were rendered there and each image was looked at in both themes. No screen has been built, so nothing here is confirmed on a running page.
