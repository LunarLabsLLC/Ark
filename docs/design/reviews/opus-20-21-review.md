# Ark dashboard · Architecture and security review of #20 and #21

**Approve · 2026-12-30.** Claude Opus 5.6 wrote this as the review sub-agent. No secret leaves the memory of the page, nobody sees the entries of another person, and the way back cannot lead out of Ark. Six defects of the app and two gaps in its tests are fixed in `web/`. One of them mattered for security: an API key meant for one project came back from a sign-in set to "All projects in the organization". Four gaps of the contract are left for the owner.

Reviewed: the uncommitted work of #20 and #21 in `web/` on `main` at `5fd951f`. I read all of the changed TypeScript, CSS and tests. I compared the calls with [the contract](../../../packages/contracts/openapi.yaml), and the rights, refusals and the way back from a provider with the Go handlers behind them. The rules are [DESIGN.md](../DESIGN.md), sections 5, 12, 17 and 19, and [the threat model](../../security/threat-model.md).

## Fixed

"Proven" means that a test fails when the fix is taken out. I ran that for rows 1 to 6.

| # | Defect | Fix | Test |
| --- | --- | --- | --- |
| 1 | A choice that came back from a sign-in and was not in the list, or not yet loaded, turned into the first entry of that list. For an API key that is "All projects in the organization", with the focus already on "Create key". The same rule served the role, the team member and the holder of project access, where another person or another role could be chosen without a word | A choice comes back only when it is offered. Otherwise the field is empty and has to be filled. One helper serves all four. [resume.ts](../../../web/src/auth/resume.ts), [Keys.tsx](../../../web/src/access/Keys.tsx), [Roles.tsx](../../../web/src/administration/organization/Roles.tsx), [Teams.tsx](../../../web/src/administration/organization/Teams.tsx), [ProjectAccess.tsx](../../../web/src/administration/organization/projects/ProjectAccess.tsx) | Proven for the project and the role. The other two use the same helper without a test |
| 2 | "Back" at the provider lost everything entered. The page loaded again and threw the entries away | They come back when the address is still the one they belong to. A person who is signed out by then gets them after signing in. [resume.ts](../../../web/src/auth/resume.ts), [App.tsx](../../../web/src/shell/App.tsx) | Proven, both halves |
| 3 | A bookmark opened while signed out ended on the overview after a sign-in at a provider. With a password it stayed. #20 asks for all three ways | The address is kept, and nothing else, because nobody is signed in yet. [SignIn.tsx](../../../web/src/auth/SignIn.tsx) | Proven |
| 4 | The filters of the audit log came back in their fields, but the list below showed every event | The list opens with the filters that the fields show. [Activity.tsx](../../../web/src/activity/Activity.tsx) | Proven |
| 5 | Someone who may create projects but not list them read "No projects yet", also when there are some | "You do not have permission to list projects." [Projects.tsx](../../../web/src/administration/organization/projects/Projects.tsx) | Proven |
| 6 | No test covered a second real person after row 2 made the entries wait for a sign-in | Morgan signs in where Ada left and gets the page without Ada's entries. [return.spec.ts](../../../web/tests/browser/return.spec.ts) | Proven |
| 7 | The notice "Only previously loaded rows are shown" touched the text above it on Security | 12 px between them. [access.css](../../../web/src/ui/access.css) | Seen |
| 8 | A test of #19 could fail by chance. The dialog "Rename" shows the new name while it closes, so the test found the name twice. It happened once in my first full run | The test looks in the list only. [access.spec.ts](../../../web/tests/browser/access.spec.ts) | Five runs in a row passed while the full run was going |

## Where the entries are kept

- **Only for a provider.** With a password or a passkey the page never goes away, and the entries stay in the form. Only leaving for a provider writes one record to `sessionStorage`. It is not in the address and not in the history.
- **A list of allowed fields.** A field that is not on the list is not kept, so a new field is left out until someone adds it. Password fields are refused by their type as well. Access key IDs, secret keys, session tokens, client secrets, codes and one-time secrets are never in it. The test fills all six key fields with a marker and looks for it.
- **Addresses** of a storage or a provider are kept only in the form that Ark accepts: `https`, without a user name, password or query.
- **Read once.** The record is removed at the next load, before the server has said who is signed in. It is used only for the account that wrote it. After "Back" from the browser's own cache it is removed too. That one line has no test, because the test browser has this cache turned off.
- **Nothing is sent.** The form only opens again. When its button had asked for the sign-in, the focus is on that button, and a person has to press it.
- **What it does hold** is not secret, but it is internal: names, the address of an invited person, a bucket, a prefix. Someone at the open tab could read it with the tools of the browser while the page of the provider is shown.

## Where the way back can lead

- **Only to a page of Ark.** The target is compared with the list of the app's own routes, from start to end, with IDs in the form of a UUID. It is opened by the router behind `#`, never by the browser. No parameter from outside reaches it, and the server knows only `/`, `/sign-in` and `/account`.
- **To the provider** Ark goes only by `https` and without a user name in the address.

## For the owner: gaps of the contract

1. **Rights in one project.** A project has no field that says what the person may do in it. Someone who may change or grant access in one project only sees that project without buttons, though the server would allow it. The page offers too little, never too much. A list of permissions in each project closes it.
2. **A second step for everyone.** The design has it on Security, "on or off". No route exists for it. The page says that Ark cannot require it, and shows who has one.
3. **Deleting a project.** No route exists, and a short name cannot be changed. A project made by mistake stays.
4. **Invitations has an address of its own**, `/o/{org}/settings/invitations`. The design names seven pages and keeps invitations under Members. Eight addresses are now fixed by a test, so the design should name the eighth or the page should move before people bookmark it.

## Suggestions

- **Saving a form that came back** without a change sends it, because the form no longer knows its first state. The log then has a change that never was.
- **Dialogs without fields**, such as "Delete role" or "Replace codes", do not open again after a provider. The page is right, but the focus is at its top.
- **"Both policies deny"** comes back checked. It is a statement of the person, and asking again costs one click.
- **"Grant access"** can show up to three buttons "Load more" without saying whether they load members, teams or service accounts.
- **Page titles.** "Summary · Northwind · Ark" does not say what is summed up. "Storage" would.
- **Find a page** (`Ctrl K`) knows Settings, but neither its eight pages nor the own account.
- **"View access" and "Edit project"** have the same name in every row, as in [#19](opus-19-review.md#suggestions).

## What holds

- **Sign-in from the last hour.** Setting and ending project access, invitations, roles, keys and providers are marked so on the server. Each refusal opens the dialog, and the entries are there afterwards. Renaming an organization or a project follows the server in the same way.
- **Rights.** The pages follow the permissions of the organization. Granting offers only roles that the person covers, without Owner, and only the rights that count in a project. The server checks the same again. A lost right closes the page on the next answer.
- **Addresses.** Every page of Settings and Administration, and every tab of a storage, has its own address that survives a reload, "Back" and "Forward". Old addresses with `?section=` lead to the new ones.
- **Titles** are `Page · Organization · Ark`. Pages of the instance leave the organization out. A name with a vertical bar or hidden characters is made visible or replaced.
- **States.** Loading, empty, failed, partial and denied exist on the three new pages. A failed refresh keeps the rows and says so.
- **Keyboard.** Dialogs return the focus, tabs answer to the arrow keys, and a removed row leaves the focus on the heading.

## Evidence and limits

All of it ran in the sandbox `ark-web`, which is deleted.

| Check | Result |
| --- | --- |
| `maid services-up` | exit 0 |
| `maid web-ci`, first full run | **exit 1.** 47 passed, 1 failed: the test of row 8 |
| `maid web-ci` on the final tree | exit 0. Biome: 63 files, no fixes. TypeScript: no errors. Build done. Playwright: 48 passed in 5.8 minutes, at 1440 and 390 |
| `go test -count=1 ./backend/internal/webapp` | ok |
| The test of row 8, five times at 1440 beside the final run | 5 passed |
| Three tests of #21 and the invitations with screenshots, at 1440, 834 and 390 | 9 passed |
| Rows 1 to 6 taken out in eight copies, at 1440 | the test failed each time, at the assertion written for it. With row 1 taken out, "Access" read `all`. An unchanged copy passed |

The screens of rows 5 and 7 are in `web/.screens/20-21-opus/`: 12 files, light and dark, at 1440, 834 and 390. I looked at three of them, and at 10 of the pictures and two of the overviews from `web/.screens/20-21-final/`, which are from before the fixes.

The provider is played by the test: it answers the start, shows an empty page and signs in beside it. A real round trip to a provider was not made.

Not checked: a real screen reader, 200 percent zoom, Firefox, Safari and a real phone. Contrast was not measured again, and no new pair of colours was added.
