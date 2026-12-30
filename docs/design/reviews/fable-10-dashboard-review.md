# Ark dashboard · Design and UX review of #10

**Approve with changes · 2026-12-30.** Claude Fable 5.2 wrote this as the review sub-agent. Seven defects are fixed in `web/` and re-shot. One finding is not mine to fix and should be settled before #10 closes: three navigation items open placeholder pages. Opus's review is separate, and nothing here speaks for it.

Reviewed: part 1 on `main` at `a876e50` (shell, sign-in) and the uncommitted part 2 (`web/src/storage`: list, page of a storage, S3 wizard), against [DESIGN.md](../DESIGN.md), [brand.md](../brand.md), [the tokens](../../../packages/tokens/tokens.css) and [Astra's notes](astra-10-dashboard-shell.md). Astra leads the look. I changed no colour, face, radius or layout idea.

## What I looked at

The five folders hold 802 captures. I opened 30 in full, in both themes: 1440 (16), 1024 (1), 834 (2) and 390 (9) from `final/` and `storage/`, and one each from `security/` and `retry/`. That is a sample, chosen to cover every page kind and state family at desktop, tablet and phone. I opened no 768 capture, and none from `sign-in/`. I read all CSS and TSX of the shell, the storage pages and the wizard, so layout rules were checked at every width in the code. After the fixes I opened two new captures in full and crops of seven more.

Contrast was not measured from pixels. Every text and edge pair the code uses is in [contrast.md](../contrast.md) and passes there.

## Fixed

Before is in `web/.screens/storage/` or `final/`. After is in `web/.screens/fable-review/`, same file name unless noted.

| # | Defect | Fix | Before → after |
| --- | --- | --- | --- |
| 1 | The sidebar's ground and edge ended one viewport down on any page longer than the window. The `aside` was the sticky box and carried the ground | The `aside` now spans the page and carries ground and edge. Its content sticks inside a `.sidebar` box. [Workspace.tsx](../../../web/src/shell/Workspace.tsx), [shell.css](../../../web/src/shell/shell.css) | `storage/1440-detail-dark.png` → `fable-review/1440-detail-dark.png`, also `834-history-light.png` |
| 2 | "Skip to content" was hidden by moving it above the window, so a capture of a scrolled page painted it over the content, here over the tabs | Hidden with `clip-path` and shown on keyboard focus as before. [shell.css](../../../web/src/shell/shell.css) | `storage/390-failed-dark.png` → `fable-review/390-failed-dark.png` |
| 3 | Words in headings ran together: "Testfailed", "Addcredentials", "Signin to Ark". The gap in "Test failed" measured about 1 px at 15 px | `word-spacing` of 2 px (`--ark-space-half`) on `h1` to `h3`. [base.css](../../../web/src/ui/base.css) | `storage/1440-failed-light.png`, `final/1440-sign-in-light.png` → same names |
| 4 | "Stopped" and "Removed" carried the end time of the last test, which read as the time of the stop or the removal | "Stopped" has no date, because the API has none. "Removed" shows `removed_at`. The list column is "State", since its date now belongs to the state. [Status.tsx](../../../web/src/storage/Status.tsx), [StorageList.tsx](../../../web/src/storage/list/StorageList.tsx) | `storage/1440-stopped-light.png`, `storage/1440-removed-list-light.png` → same names |
| 5 | History began with two hairlines, the tab rule and the first entry's own. Section 9 allows one | The first entry of a tab panel has no top rule. [storage.css](../../../web/src/storage/storage.css) | `storage/1440-history-dark.png` → same name |
| 6 | At 1440 the tab rule ran 40 px past every row under it, because only the panel was capped at 68 rem | The cap sits on the tabs as a whole. [storage.css](../../../web/src/storage/storage.css) | `storage/1440-detail-dark.png` → same name |
| 7 | In the wizard a radio stood as close to the previous option's label as to its own | 16 px between options, 8 px inside one. [setup.css](../../../web/src/storage/setup/setup.css) | `storage/1440-where-dark.png` → same name |

One change to the evidence itself: the storage test captured its failed list refresh as `partial`, the name the shell test already uses, so a full capture run lost the shell's shot at 1440, 834 and 390. It is `list-partial` now, in [storage.spec.ts](../../../web/tests/browser/storage.spec.ts).

## Not fixed: decide before #10 closes

1. **Three destinations are placeholders.** Activity, Settings and Administration are in the navigation and the palette and open "… is unavailable in this build" (`final/1440-activity-light.png`). `AGENTS.md` asks that every action reach real functionality, and rules 8 and 14 of section 1 say a missing feature is absent, not announced. Part 2 already reads audit events for one storage, so Activity is the closest to real. Build them or take the three items out. This removes navigation and changes tests, so it is the owner's call.
2. **Normal states are louder than section 14 allows.** "Tested", "Current" and "Passed" carry an icon and primary ink. Section 14 writes the normal case in secondary ink without an icon, so that rows needing someone stand alone. Either follow it or amend it. I wrote that rule, Astra drew the screens, so I left it.
3. **The removal dialog confirms with the accent button and a forward arrow** (`storage/390-remove-dark.png`). Section 12 keeps danger solid for confirmations and asks for verb and object on the button. At least drop the arrow: nothing continues after a removal.
4. **Audit results use other words than section 14.** History shows "Completed" and "Intent", the page lists "Allowed · Refused · Failed · Unknown". "Intent" is the server's word. "Requested" would read.
5. **The heading fix belongs in the tokens.** I did not find out why Archivo's word gap is this narrow here. The 2 px in `base.css` is a compensation. Check the bundled subset, then move the value into `packages/tokens`.

## Suggestions, taste level

- Copy buttons sit up to about 500 px from their value at 1440 (`.remains`, columns `9rem 1fr auto`). Put the button beside the value.
- On the page of a storage the breadcrumb says "Organization / Storage" and a "Storage" link repeats it one line down. Let the breadcrumb carry the name and be the way back.
- `68rem` and `9rem` in `storage.css` are the only layout sizes outside the tokens.
- An expired credential in the list is a word in danger ink without an icon. `Status` already draws that case elsewhere.
- "Continue with  Northwind ID" shows a double gap, because the button's flex gap falls between the words and the name. Wrap the label in one `span` in [SignIn.tsx](../../../web/src/auth/SignIn.tsx).
- The page of a storage loads as two grey bars. Section 13 asks for the real layout as the skeleton.
- After a credential is replaced, the statement about `s3:BypassGovernanceRetention` repeats the same person and minute twice. Merge the two when both match.

## What holds

The stage, the wizard's five steps, the test lines and "Left by tests" are faithful to the brief and read well at 390. Copy stays inside what is proven: "Tested" never becomes "Ready", the standing sentence about what a test does not show is on every summary, and the capture runs found none of the words `protected`, `verified`, `restore tested`, `immutable` or `proven`. Failures name a cause and carry a request ID. Focus rings are visible in every capture I opened that has focus. Dark mode is four teal layers, never black.

## Evidence and limits

All of it ran in the boat sandbox `ark-web`, which is deleted. The last run, on the tree as it is now:

```sh
ARK_BOAT_BOX=ark-web scripts/boat.sh 'maid services-up && maid web-ci && go test -count=1 ./backend/internal/webapp && cd web && ARK_SCREENS=1 bun run test --grep "Storage"'
```

| Check | Result |
| --- | --- |
| `biome lint --error-on-warnings` | 39 files, nothing reported |
| `openapi-typescript` and `tsc --noEmit` | no error |
| `vite build`, `maid build` | 816 modules, built |
| Playwright, 1440 and 390 | 10 passed in 2.2 min |
| `go test -count=1 ./backend/internal/webapp` | ok |
| Storage captures at 1440, 834 and 390 | 3 passed in 1.2 min, 174 shots |

The run before it had the same tree except for the "State" header. It also passed 10 tests, and captured the first shell test at all five widths together with storage: 8 passed in 2.3 min. Its 222 shell shots are the ones in `fable-review/`. They do not show the renamed header.

The first attempt failed 8 of 10 tests in 4.8 s: a new sandbox has no Chromium. `scripts/boat.sh` runs CI's steps named "Install …", and CI's "Prepare Chromium" is not one of them. I ran `web/node_modules/.bin/playwright install --with-deps chromium` after `maid web-install`.

Not checked: a live scroll with the sticky sidebar and keyboard focus on the skip link, which I reasoned from the CSS and no test asserts. A screen reader, 200 percent zoom, reduced motion, Firefox, Safari and a real phone. The 768 captures.
