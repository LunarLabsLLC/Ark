# Ark dashboard · Architecture and security review of #19

**Approve · 2026-12-30.** Claude Opus 5.6 wrote this as the review sub-agent. I found no leak of a secret and no way around a right. Seventeen defects are fixed in `web/`. Two of them blocked a person: connecting a sign-in provider ended on an error page, and a browser clock more than an hour ahead locked every change. Three pages that the design puts into Phase 1 are not built, and #19 does not name them. They need an owner decision, not a fix here.

Reviewed: the uncommitted work of #19 in `web/` on `main` at `02dd084`. I read all of the new and changed TypeScript, CSS and tests. I compared the calls with [the contract](../../../packages/contracts/openapi.yaml), and the refusals, limits and audit events with the Go handlers behind them. The rules are [DESIGN.md](../DESIGN.md) and [the threat model](../../security/threat-model.md), A2 to A5, A9 and A10.

## Fixed

"Proven" means that a test fails when the fix is taken out. I ran that for twelve of them, one at a time.

| # | Defect | Fix | Test |
| --- | --- | --- | --- |
| 1 | Connecting a provider ended on a JSON error. The server returns to `/account`, and the build made no such page. A refusal by the provider was never shown | The build makes the page. It opens Settings, and a refused connection says why above the sign-in methods. [vite.config.ts](../../../web/vite.config.ts), [main.tsx](../../../web/src/main.tsx), [Settings.tsx](../../../web/src/account/Settings.tsx) | Proven |
| 2 | The browser compared its own clock with the last sign-in. A clock more than an hour ahead asked for a new sign-in without end. Editing the own name or ending a session also asked, though the server does not | Only the server decides, as the design says. Its refusal opens the dialog. [Change.tsx](../../../web/src/ui/Change.tsx) | Proven |
| 3 | A new invitation link vanished from the screen when the window got focus again. The new link replaces the invitation, so its row was thrown away with the open dialog | The row belongs to the address, not to the ID. [Members.tsx](../../../web/src/administration/organization/Members.tsx) | Proven |
| 4 | One failed request for the roles closed an open dialog, with a link or a key in it | Only a lost right closes it. [Members.tsx](../../../web/src/administration/organization/Members.tsx), [Services.tsx](../../../web/src/administration/organization/Services.tsx) | Proven for invitations. Service accounts have the same rule without a test |
| 5 | A secret that arrived while the sign-in dialog opened was dropped without a word. The key or link existed and nobody knew | The dialog says that it was cleared and what to do. The text after a cleared secret now names the remedy too. [Change.tsx](../../../web/src/ui/Change.tsx) | Proven |
| 6 | "Sign out" on an invitation for someone else showed "This invitation no longer works" | It opens the sign-in. [App.tsx](../../../web/src/shell/App.tsx) | Proven |
| 7 | A second invitation link in the same tab did nothing, and its token stayed in the address | The page opens the new link and clears the address. [App.tsx](../../../web/src/shell/App.tsx) | Proven |
| 8 | After a `404` or `409` the list stayed old, so the same refused button was offered again | Every refusal reads the lists again when the dialog closes. [Change.tsx](../../../web/src/ui/Change.tsx) | Proven |
| 9 | Saving a form without a change wrote an audit event for a change that never was. #10 fixed the same for a storage | The dialog closes and sends nothing. [Change.tsx](../../../web/src/ui/Change.tsx) | Proven |
| 10 | Adding the same passkey twice read "That passkey did not work" | "This passkey is already registered." [passkey.ts](../../../web/src/auth/passkey.ts) | Proven |
| 11 | A wrong authenticator code read "Enter a code", as if the field had been empty | "This code did not work. Enter a new code." [Feedback.tsx](../../../web/src/ui/Feedback.tsx) | Proven |
| 12 | A refused registration by invitation dropped the keyboard focus | The emptied password field takes it. Not on touch. [Invitation.tsx](../../../web/src/auth/Invitation.tsx) | Proven |
| 13 | An expired API key carried the caution mark. The design has it muted | Muted. [Keys.tsx](../../../web/src/access/Keys.tsx) | Not tested |
| 14 | 366 days for a key was offered, and refused when the browser's clock was a little ahead | At most 365. [Keys.tsx](../../../web/src/access/Keys.tsx) | Not tested |
| 15 | On small screens the menu of Administration had a spoken name that differed from its visible one. The QR code had a name without a role. A failed invitation had no page title | The visible name counts, the code is an image, the title is there. [Administration.tsx](../../../web/src/administration/Administration.tsx), [Change.tsx](../../../web/src/ui/Change.tsx), [Invitation.tsx](../../../web/src/auth/Invitation.tsx) | The menu is part of the tests |
| 16 | "Save any recovery codes that follow" also appeared after a lost answer, when none follow | It stands in the form only. [Settings.tsx](../../../web/src/account/Settings.tsx) | Seen |
| 17 | A message under a heading of Settings touched it. The hover of an event was a grey box tight around its name | 12 px between them. The name is underlined. [access.css](../../../web/src/ui/access.css), [activity.css](../../../web/src/activity/activity.css) | Seen |

## For the owner

**Pages of Phase 1 without a screen.** [Settings](../DESIGN.md#organization-management) has seven pages in Phase 1. General, where an organization is renamed, Projects with project access, and Security are not built, though the API for the first two exists. A role can already hold "Create projects" and "Manage project access". #19 does not list them, so they need an issue of their own or a line in the design.

**Addresses.** The design has `/o/{org}/settings/{page}` and `/admin/{page}`. The app has one page with `?section=`, and the pages of the instance open at two addresses. It works, and links survive a reload. Changing it later breaks bookmarks.

## Suggestions

- **Page titles** are `Page · Organization · Ark` in section 5. They are `Administration · Ark` for all ten pages.
- **Back closes a dialog** with a one-time secret without asking. `Esc` and a click outside do ask.
- **More than 100 open invitations.** A new link can move its row to a page that is not loaded, and its dialog closes. The way out is a dialog above the list.
- **A running storage test** reads "Unknown" in Activity. The history of a storage knows that it runs.
- **A provider test that failed** reads "Allowed" in the log. The server keeps `passed: false` in the details, and only "Event JSON" shows it.
- **Locked-out administrators.** Section 17 has a sentence for an account in the wrong hands. The row of an administrator does not say it.
- **Buttons of rows** share one name, such as "Revoke key". Every dialog names its target, but a list of buttons in a screen reader does not.
- **Password managers** find no user name in "Change password". A hidden field with the address helps them.
- **The filter for actions** is free text. A list of the known actions would spare guessing.
- **Four refusals** have only the general text: `slug_taken`, `permission_denied`, `foreign_origin` and `people_only`.
- **A provider sign-in for the last hour** still loses the page, as in [#10](opus-10-dashboard-review.md#not-fixed).

## What holds

- **Shown once.** API keys, service-account keys, invitation links, recovery codes and the authenticator secret pass through one component and live in its state only. No query or mutation cache holds them, no address, storage or log. They leave with the dialog, before a sign-in and when the page is left. The tests look for them in the page, the address, both storages, the console and every request address.
- **Invitation.** The token is taken out of the address before the first paint, sent only in bodies, and the page works without a history of addresses. The page answers with `no-referrer`.
- **Sign-in from the last hour.** Every route that the server marks so opens the dialog on its refusal, and password fields come back empty.
- **CSRF.** Every change carries the token of the current session.
- **Administrators and owners.** Buttons that would remove another administrator's rights, or the last owner, are absent with the reason beside them. A change in between is refused by the server and explained.
- **Rights.** Pages, buttons, roles and scopes follow the permissions. A `403` reads them again, and the page closes when the right is gone. A role with more rights than one's own is not offered.
- **Foreign text.** Names, addresses and IDs go through one component. The QR code is drawn on a canvas, so the content policy stays closed. Provider addresses must be `https` without credentials.
- **States.** Loading, empty, failed, partial and denied exist on each list. A failed refresh keeps the last answer and says so.
- **Look.** Lists, quiet states and red removal dialogs match the storage pages, in both themes.

## Evidence and limits

All of it ran in the sandbox `ark-web`, which is deleted.

| Check | Result |
| --- | --- |
| `maid services-up` | exit 0 |
| `maid web-ci` on the final tree | exit 0. Biome: 57 files, no fixes. TypeScript: no errors. Build done. Playwright: 28 passed in 4.3 minutes, at 1440 and 390 |
| `go test -count=1 ./backend/internal/webapp` | ok |
| Access tests with screenshots, at 1440, 834 and 390 | 24 passed |
| The two tests behind row 17 again with screenshots, after that fix | 6 passed |
| Fixes 1 to 12 taken out one at a time, at 1440 | the test failed each time, at the assertion written for it |

In rows 1 and 5 the part taken out was the page of the build and the check that dropped the answer. For row 4 it was the rule on the row of an invitation.

The first run failed in two tests. One was a locator that matched two names. The other showed that my first version of fix 5 was wrong, and it was changed.

The screens are in `web/.screens/19/opus/`: 174 files, 29 screens in light and dark at three widths. I looked at 20 of them, and at 13 of the 28 overviews from before the fixes.

The refusal of a provider is a row that the test writes into the database, because the sandbox has no provider. A real round trip to a provider was not made. The aborted answer of a passkey or an authenticator app during a sign-in has a message but no test.

Not checked: a real screen reader, 200 percent zoom, Firefox, Safari and a real phone. Contrast was not measured again, and no new pair of colours was added.
