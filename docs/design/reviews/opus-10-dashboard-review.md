# Ark dashboard · Architecture and security review of #10

**Approve · 2026-12-30.** Claude Opus 5.6 wrote this as the review sub-agent. I found no leak of a secret and no way around a right. Eleven defects are fixed in `web/`, and the three owner decisions from [Fable's review](fable-10-dashboard-review.md) are in. One gap against the design is left, because closing it is feature work: a sign-in at a provider loses the page and the wizard behind it.

Reviewed: part 1 on `main` at `a876e50`, and part 2 with Fable's fixes, uncommitted in `web/`. I read all TypeScript and CSS of `web/src` and its tests. I compared the calls with [the contract](../../../packages/contracts/openapi.yaml), and the error codes, limits and audit events with the Go handlers behind them. The rules are [DESIGN.md](../DESIGN.md) and [A5, A9 and A10 of the threat model](../../security/threat-model.md).

## Owner decisions

| # | Decision | What it is now |
| --- | --- | --- |
| 2 | Normal states are quiet | "Tested", "Current", "Passed", "Refused, as it should be" and "Allowed" are regular weight in secondary ink, without an icon. "Previous" and "Removed" are too, because an icon on a replaced key would be louder than the key in force. The heading "Passed" of a report is in secondary ink. "Not tested", failed, stopped, unknown and running keep icon and weight. [Status.tsx](../../../web/src/storage/Status.tsx), [storage.css](../../../web/src/storage/storage.css) |
| 3 | Removal is destructive | "Remove storage" is danger solid, without an arrow, from the tokens that existed for it. No accent is left in that dialog. [Fields.tsx](../../../web/src/auth/Fields.tsx), [base.css](../../../web/src/ui/base.css) |
| 4 | History uses the four words | The contract has five results. `done` is Allowed, `refused` is Refused, `failed` is Failed, `unknown` is Unknown. `intent` has no word of its own: section 17 asks for one row for a test. The intent is joined to its result by the test's ID and adds "Requested" with its time. An intent without a result reads "Testing" while the server says that this test runs, and "Unknown" otherwise. [History.tsx](../../../web/src/storage/detail/History.tsx) |

An unknown test in the history now also says that Ark does not repeat it, and names the person who asked for it. The server records the lost result without a person, so the row read "unknown" there.

Activity, Settings and Administration are unchanged, as asked.

## Fixed

"Proven" means that a test fails when the fix is taken out. I ran that for the first five.

| # | Defect | Fix | Test |
| --- | --- | --- | --- |
| 1 | When the session ended, the next request of the page of a storage replaced the page with "Ark could not complete this request". An open Change dialog was thrown away with what was typed. Section 19 keeps the entries. The overview had the same failure, which shows behind the dialog in `fable-review/1024-expired-light.png` | A `401` keeps the last answer behind the sign-in dialog and shows no failure there. [data.ts](../../../web/src/storage/data.ts) | Proven |
| 2 | One lost answer during a storage test stopped the page from asking again. It stayed at "Testing" until someone pressed "Try again" | Only `401`, `403` and `404` end the asking. [data.ts](../../../web/src/storage/data.ts) | Proven |
| 3 | A storage's link in the list opened twice, once by the link and once by its row. "Back" needed two steps, and by the code of React Aria a Ctrl+click also moved the tab it came from | The link takes its own press. [StorageList.tsx](../../../web/src/storage/list/StorageList.tsx) | Proven |
| 4 | A right that was taken away was read again only after a refused change, not after a refused read. The page kept offering what the person could no longer do | Every `403` reads the rights again, except the list of organizations itself, which would loop. [client.ts](../../../web/src/api/client.ts) | Proven |
| 5 | A refused password dropped the keyboard focus out of the form, because the emptied field is a new one | The new field takes the focus after a sent form. Not on touch, where it would open the keyboard. [SignIn.tsx](../../../web/src/auth/SignIn.tsx) | Proven |
| 6 | Focus was lost at "Test again", "Start test", "Replace", "Cancel" and "Save replacement", because the button that was pressed went away | "Test again" stays and shows that it works. The others move focus to the heading, back to the button, or to the tab Summary. [StoragePage.tsx](../../../web/src/storage/detail/StoragePage.tsx), [Keys.tsx](../../../web/src/storage/credentials/Keys.tsx), [Setup.tsx](../../../web/src/storage/setup/Setup.tsx) | Asserted |
| 7 | The box about `s3:BypassGovernanceRetention`, left empty, only turned red. Colour was the only sign | It says "Confirm that both policies deny this." [CredentialForm.tsx](../../../web/src/storage/credentials/CredentialForm.tsx) | Asserted |
| 8 | "Save changes" without a change sent an empty request, and the history then showed "Storage changed" | The dialog closes and sends nothing. [Actions.tsx](../../../web/src/storage/detail/Actions.tsx) | Asserted |
| 9 | At 100 storages the refusal `limit_reached` read "Try again", which cannot help | It names the limit and what to do. [Feedback.tsx](../../../web/src/ui/Feedback.tsx) | Not tested |
| 10 | A refused action read "You need permission to open this page" on a page that was open | "You need permission for this." [Feedback.tsx](../../../web/src/ui/Feedback.tsx) | Part of an older test |
| 11 | A state with an icon sat 3 px above the words beside it, in the history and at "Replacement · Test failed". On a phone "Refused, as it should be" broke before its last word | The word sets the line, not the icon. The result takes the width it needs. [storage.css](../../../web/src/storage/storage.css) | Seen |

## Not fixed

**A sign-in at a provider loses the page.** Section 12 asks that a sign-in dialog "works the same when sign-in leaves the page for a provider and comes back: what was entered is there again, and every secret field is empty". The app leaves with `location.assign`, and the server returns to `/`, which opens the overview. A person who signs in only through a provider and reaches "Register storage" an hour after their last sign-in starts the wizard again. No secret is at risk. Closing it means keeping the address and the entries without secrets in `sessionStorage`, dropping them when another person returns, and testing both. It deserves an issue of its own.

## Suggestions

- **Tabs change the address** in section 12. The tabs of a storage do not, so a reload or a shared link always opens Summary.
- **Page titles** are `Page · Organization · Ark` in section 5. They are `Storage · Ark`, so tabs of two organizations look the same.
- **Secret fields use `autocomplete="off"`.** Browsers can ignore that on password fields, and could offer the person's Ark password for "Secret access key". Compare it with `new-password` in real Chrome, Firefox and Safari. A headless browser cannot show it.
- **"Copied" is a live region inside a button with a fixed label.** Some screen readers may not read it. Put it beside the button.
- **Focus after a removal** falls back to the page, because the button that opened the dialog is gone. The heading would be the place.
- **"Ark cannot use this storage with the credentials tested."** also stands above "Ark could not connect to this address", where no credential was tested. Section 17 has the shorter "Ark cannot use this storage".
- **Two messages miss their case.** `csrf_token_invalid` says "Your sign-in has ended. Start again." inside the workspace too. A region or suffix in a wrong form gets the browser's own sentence, which does not name the form.

## What holds

- **Secrets.** Keys and passwords live in form fields only. They are emptied when a form is sent and before a sign-in dialog, and go into no address, storage, query or mutation cache, message or log. The storage forms avoid `useMutation` for that reason. The web app's storage holds the theme, the density and one mark that a provider sign-in has begun. An address with a user name or password is refused in the browser, before the bucket check would put it into a query.
- **No echo.** The API returns no key, not even a part of an ID, and the web app has no place to show one. Messages come from error codes. The `detail` of the server is never shown. This build makes no secret that is [shown once](../DESIGN.md#shown-once), so that component does not exist yet.
- **CSRF.** Each changing request carries the token of the session, or the one of the sign-in that has begun. It comes from memory and is replaced after every sign-in. Another person who signs in gets a fresh page.
- **Foreign text.** Every name and ID from outside goes through one component. There is no `dangerouslySetInnerHTML`. Provider addresses must be `https` without credentials.
- **Rights.** Buttons follow the permissions, and the server decides. The wizard, the tab Credentials and the history are absent or explained without their right.
- **Load.** A page asks every two seconds only while a test runs, and a hidden tab asks nothing. A finished test refreshes its own storage and not the others.

## Evidence and limits

All of it ran on the final tree in the sandbox `ark-web`, which is deleted.

| Check | Result |
| --- | --- |
| `maid services-up` | exit 0 |
| `maid web-ci` | exit 0. Biome: 39 files, no fixes. TypeScript: no errors. Build done. Playwright: 12 passed in 2.5 minutes, at 1440 and 390 |
| `go test -count=1 ./backend/internal/webapp` | ok |
| Storage tests with screenshots, at 1440, 834 and 390 | 6 passed |
| Fixes 1 to 5 taken out one at a time, at 1440 | the test failed each time, at the assertion written for it |

The screens are in `web/.screens/opus-review/`: 414 files, light and dark. The storage has 1440, 834 and 390. The shell and the sign-in have those and 1024 and 768. I looked at 45 of them, in both themes at every width, but not at each screen in each combination. The first capture run failed three times in the screenshot helper, which expected one open dialog and found two. The helper takes the upper one now. The shell was shot before the last change to `storage.css`, which it does not use.

The unknown tests in the history are rows that the test writes into the database. No worker was stopped for them.

Not checked: a real screen reader, 200 percent zoom, Firefox, Safari and a real phone. Contrast was not measured again. The new pairs, danger solid with its text and secondary ink on the canvas, are in [contrast.md](../contrast.md) and pass there.
