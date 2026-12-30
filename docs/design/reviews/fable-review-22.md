# Ark dashboard details · Independent review of #22

**Approved for the Phase 1 baseline · 2026-12-30.** No blocking finding. I found no way to get past the two-step requirement, to delete a project with rights one lacks, or to lock an organization out for good. Seven points below are not blocking. Three of them are tests that do not yet pin a safeguard that the code has.

Claude Fable 5.2 wrote this as the review sub-agent. I reviewed the uncommitted tree on `main` at `0346042`, backend and web: [0004_dashboard.sql](/home/luna/Ark/backend/internal/platform/database/migrations/0004_dashboard.sql), the changed Go, contract, web and test files, and the changed lines of the docs, against [#22](https://github.com/LunarLabsLLC/Ark/issues/22) with its two comments, A1 to A5, A9 and A10 of [threat-model.md:106](/home/luna/Ark/docs/security/threat-model.md:106), and N2 and N3 of [astra-review-8-accounts.md:563](/home/luna/Ark/docs/design/reviews/astra-review-8-accounts.md:563). I changed no file but this one. Mutations and temporary tests existed only in the sandbox copy.

## Blocking findings

None.

## What I looked for, and what I found

| Focus | Result |
| --- | --- |
| The switch locks out the last administrator | **Does not, ran.** It is refused while anybody who may manage members or roles has no second step, the caller included ([organizations.go:173](/home/luna/Ark/backend/internal/tenancy/organizations.go:173)). No route lets one person remove the second step of another. Whoever removes their own is shut out until they add one, and adding one needs no route of the organization. I ran this for an only owner: shut out, `403` on ending the requirement, then a new authenticator app, then the requirement ended with `200` |
| Switch and removal of a second step at once | **Two outcomes and no third, ran.** A temporary test sent the switch and `DELETE /me/authenticator-app` together, 8 times for another administrator and 8 times for the only owner in a second tab, under all three isolation levels. Either `409` and nothing required, or `200` and the person without a second step shut out. The second is the same state as removing the step one moment later, which [A3](/home/luna/Ark/docs/security/threat-model.md:157) allows. Each person got back in by adding an app. The removal takes no lock of the organization, so this is serialized by nothing, and it does not have to be |
| Switch and a new administrator at once | **Holds.** Both go through `tenancy.Administer` and wait for the lock of the organization. `TestARequirementAndANewAdministratorAtOnce` allows exactly the two serial outcomes |
| The requirement on every route | **Holds, ran.** One place decides: [authz.go:82](/home/luna/Ark/backend/internal/authz/authz.go:82), reached from the guard and again inside every change. A temporary test called all 48 routes under `/orgs/{org}` as an owner without a second step: `403 two_step_required` each time, and no row changed. The refusal comes before the answer about a project, so a project that does not exist reads the same as one that does |
| Personal keys and service accounts | **Holds.** A key of a person is that person: shut out with them, and working again when they add a step. `m.person` keeps service accounts out of the rule ([authz.go:109](/home/luna/Ark/backend/internal/authz/authz.go:109)). A3 says so. What it means in practice: a service-account key that a member made earlier goes on working after that member removes their second step |
| What a shut-out member still sees | Name, short name, `two_step_required` and their own role in `GET /orgs`, with empty rights. Nothing of what is in the organization. A custom role shows its name there |
| A second step that was never used | **None found.** `uses_two_step` asks whether the account has a passkey or an app. Every sign-in of such an account stops at the second step ([signin.go:132](/home/luna/Ark/backend/internal/identity/signin.go:132)), a provider's too, and adding a step ends the other sessions. So a live session of an account with a step has either passed it or enrolled it |
| Deleting a project with rights one lacks | **Holds.** The right is asked at the route and again after the lock. Every access to the project must give only rights that the deleter has ([projects.go:130](/home/luna/Ark/backend/internal/access/projects.go:130)), the same rule as ending one access. An access that gives another administrator a right they have nowhere else refuses the deletion with `administrator_stays`. Keys cannot delete: the route is for people, with a sign-in from the last hour |
| What ends with a project | **Holds.** `project_access` and `api_keys` go by their foreign keys in the same transaction, and the application still has no right to delete from `api_keys` itself. A key of the project answers `401` afterwards. A key or an access that is made at the same moment is gone too, or its request gets `404`. The short name can be used again and gets a new ID. No other table points to a project |
| The event of a deletion | One transaction with the change, refused without it. It has the project, its short name and two counts. It does not say whose access and which keys ended, see [N4](#later-hardening) |
| Rights in a project | **Holds.** [projects.go:22](/home/luna/Ark/backend/internal/authz/projects.go:22) gives the role in the organization and the accesses to this one project together, cut to what a key may do, and only the rights that count in a project. The list and the single record agree for eight kinds of caller, and a key of one project lists only that project |
| `User-Agent` | **Holds.** [inputs.go:25](/home/luna/Ark/backend/internal/httpapi/router/inputs.go:25) drops control characters and broken UTF-8, trims, cuts at 255 characters and trims again. The database checks the length once more. The name goes to one column and one answer: the person's own list of sessions. It is in no log line, no event and not in the list for instance administrators. Handlers never see the header ([guard.go:50](/home/luna/Ark/backend/internal/httpapi/router/guard.go:50)). Format characters such as `U+202E` stay in the stored text, see [N5](#later-hardening) |
| `GET /admin/users` | **Acceptable.** New for an instance administrator: the kinds of sign-in an account has, when a session was last used, and the oldest 100 organizations with ID, short name and name. No role, no project, no browser, no address. `GET /admin/organizations` already lists every organization with its owners. The route stays for instance administrators: another person gets `404`, and a key is refused |
| `secret_key_source`, `registration` | Two constants, `file` and `invitation`. The answer of the system has four fields and neither a path, a setting nor the key |
| N2 | **Closed.** The return from a provider ends no session. `sessions.Begin` ends the earlier one in the transaction that writes `session.start` ([sessions.go:60](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:60)). With a second step it stays until that step is done |
| N3 | **Closed.** [endings.go:83](/home/luna/Ark/backend/internal/identity/endings/endings.go:83) locks the sessions, ends their sign-ins, then deletes exactly the locked ones. An attempt that is stored meanwhile waits for the lock |
| Web: text from outside | **Holds.** The browser name goes through `Foreign`, which is a `<bdi>` with plain text and shows control and format characters as `[U+202E]`. No `dangerouslySetInnerHTML` in `web/src`. The browser test stores `<em>` in a name and finds no element |
| Web: dangerous dialogs | **Holds.** Deleting a project and ending the requirement are danger dialogs that say what ends. With a sign-in of 61 minutes the dialog asks for a new sign-in, comes back, and saves only after a second press. The switch opens a dialog and changes nothing by itself |
| Web: rights in a project | **Holds.** "View access", "Edit project" and "Delete project" follow `project.permissions`, and so do the roles that can be given ([Projects.tsx:118](/home/luna/Ark/web/src/administration/organization/projects/Projects.tsx:118)). The counts in the deletion dialog say "Count unavailable" when the person may not read them |
| Screenshots | I looked at `project-delete`, `security-locked`, `security-require`, `account-settings` and `users` in `web/.screens/issue-22/review-22`, desktop, tablet and phone, light and dark. Nothing broken. One point about the browser name, see [N6](#later-hardening) |
| Code comments | None in the new or changed Go, SQL, TypeScript and CSS |

## Tests against their safeguards

I broke 35 places one at a time in the sandbox copy and ran the tests that should notice. Where they did not, I ran the whole backend suite against the break. **31 were caught, 4 survived.** The code is right in all four places. Only the tests cannot tell.

| Break | Result |
| --- | --- |
| No refusal for a member without a second step | Caught, `TestTwoStepSignInForEveryone` |
| Service accounts shut out too | Caught |
| Keys of a person exempt | Caught |
| The refusal names no organization | Caught, by the event of a refused leave |
| A missing project answers `404` before the refusal | Caught |
| `GET /orgs` keeps the rights, or empties them without a requirement | Caught, both |
| No check for administrators at the switch | Caught |
| **An administrator is only who may manage members, or only who may manage roles** | **Survived twice, whole suite.** See [N1](#tests-that-should-exist) |
| The switch writes no event, needs no recent sign-in | Caught, both, by the tests of every route |
| The switch needs `org:update` instead | Caught only by `TestRoutesMatchContract`, which compares with the description. No built-in role has one right without the other |
| Deletion without the rights of the accesses | Caught, `TestA3` |
| Deletion needs `project:update` instead, at the route and after the lock | Caught, `TestA3` |
| **Deletion asks only for `project:read` after the lock** | **Survived, whole suite.** See [N2](#tests-that-should-exist) |
| Deletion writes no event, needs no recent sign-in | Caught, both |
| `project:delete` is not a right in a project | Caught, `authz-every-route-by-role` |
| Rights in a project: raw, with rights of the organization, without the scopes of the key, from other projects | Caught, all four, `TestTheOwnRightsInAProject` |
| Browser name with control characters, 300 long, ending blank | Caught, all three |
| No length rule in the database | Caught, `phase-1-surface` |
| Handlers see `User-Agent` | Caught, `undeclared-switch` in `TestA10Surface` |
| All organizations of a user, the last activity of anybody, the memberships of anybody | Caught, all three, `TestTheUsersOfTheInstance` |
| N3 without the lock | Caught, `TestALateSignInIsStoredWhileItsSessionEnds` |
| N2: the earlier session is never ended, or is ended at the return | Caught, both |
| **The sweep deletes expired sessions directly again** | **Survived, whole suite.** The author said so in [response 5](/home/luna/Ark/docs/design/reviews/astra-review-8-accounts.md:566). See [N3](#tests-that-should-exist) |

## What ran

All in the boat sandbox `ark-review-22`, Go 1.26.12, PostgreSQL 18.7 from the test compose file. Nothing ran on the workstation. I did not run PostgreSQL 16.

- **Backend.** `go test -race -count=1 -p 1 ./backend/...` on the unchanged tree: every package passed, `internal/app` in 338 s.
- **Temporary tests,** with `-race`, removed afterwards: the switch against the removal of a second step, and every route of an organization for a member without one. Both passed. Their numbers are in the table above.
- **Mutations,** without `-race`: as listed.
- **Web.** `maid web-ci` after installing Chromium for Playwright: install, lint, typecheck and build passed, and all 52 browser tests passed in 6.7 minutes. I did not make new screenshots. I looked at the ones the author made.

## Not blocking

### Tests that should exist

- **N1 · Who counts as an administrator at the switch.** [organizations.go:170](/home/luna/Ark/backend/internal/tenancy/organizations.go:170) passes both rights, and that is what A3 asks for. With only `member:manage` or only `role:manage` in that place no test fails, because no test has an administrator with one of the two alone. Then somebody with a custom role that manages roles and no second step would lose every right at the switch. Add two people to [requirement_test.go:47](/home/luna/Ark/backend/internal/app/requirement_test.go:47): a role with `role:manage` alone, a role with `member:manage` alone, each without a second step, each `409`.
- **N2 · Which right a deletion checks after the lock.** [projects.go:116](/home/luna/Ark/backend/internal/access/projects.go:116) asks for `project:delete`. `authority-lost-while-waiting` takes every right in the project at once ([rights_test.go:607](/home/luna/Ark/backend/internal/app/rights_test.go:607)), so the answer is `404` whatever right the code asks for. Add one case: the deletion waits, the person keeps `project:read` and loses `project:delete`, the answer is `403 permission_denied` and the project is still there. The same holds for the other routes of a project, and is older than #22.
- **N3 · The sweep.** No test fails when [endings.go:31](/home/luna/Ark/backend/internal/identity/endings.go:31) deletes directly. The window is between the snapshot of one statement and its row lock, and I see no way to hold it open from a test either. Fine to leave. The response already says it.

**Added by the author of #22 · 2026-12-30:** N1 and N2, the first two survivors, are now covered by `TestARequirementAndEachKindOfAdministrator` and `TestRightsLostWhileADeletionOfAProjectWaits`, and each fails under its break.

### Later hardening

- **N4 · The event of a deleted project names nothing that ended.** It has `"access": 1, "working_keys": 1`. After the commit the rows are gone, and `api_keys` loses rows nowhere else, revoked ones included. Whoever asks later whose key stopped working has to replay earlier events. The holders with their roles and the IDs and owners of the keys fit into the details. Both lists are bounded by the limits that exist.
- **N5 · Format characters in a browser name.** The contract says "without control characters". `U+202E`, zero-width characters and line separators are not control characters for `unicode.IsControl`, and the test keeps `U+202E` on purpose. The web app shows them as `[U+202E]`. Another client of the API gets them raw. Either drop the format and separator classes at intake too, or say in the contract that they stay.
- **N6 · A long browser name is cut and cannot be read.** [access.css:66](/home/luna/Ark/web/src/ui/access.css:66) ends it with an ellipsis and nothing opens the rest. At phone width `account-settings.jpg` shows "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KH…" for every Chromium, so two sessions cannot be told apart by it before one is ended. The part that differs is at the end. Let it wrap, or show the end.
- **N7 · A member who is shut out cannot leave.** `DELETE /orgs/{org}/membership` answers `403 two_step_required`, and the test wants that. It follows from "every route". The person stays in the list of members until they add a second step or somebody removes them. If that is meant, the contract of the route should say it.

## Agreement with the pages

[A2](/home/luna/Ark/docs/security/threat-model.md:132) lists both new routes under the recent sign-in. [A3](/home/luna/Ark/docs/security/threat-model.md:157) describes what the code does, the two races included. The surface list has the two routes, the header, the new values and the check of the column. The [data model](/home/luna/Ark/docs/architecture/data-model.md) no longer says that projects are never deleted. [readiness.md](/home/luna/Ark/docs/readiness.md) says that nobody else has reviewed #22. This file is that review, and the row can name it.
