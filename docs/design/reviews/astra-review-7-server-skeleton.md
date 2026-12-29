# Ark server skeleton · Independent review of #7

**Verdict — changes required.** Hold #7 until the secret handling, limits and baseline checks below are corrected and the five required tests pass in CI.

GPT-6.3 Astra, 2026-12-29. I reviewed the uncommitted tree against [issue #7](https://github.com/LunarLabsLLC/Ark/issues/7) and [A1, A9 and A10](/home/luna/Ark/docs/security/threat-model.md:106). This was a source review only. I ran no builds, tests, scanners, containers or sandboxes.

## Must fix

### 1. Check the actual database secret and control where it comes from

[backend/internal/platform/config/config.go:104–124](/home/luna/Ark/backend/internal/platform/config/config.go:104) checks a pathname with `os.Stat`, ignores a failed stat and opens the pathname again with `os.ReadFile`. Rotation can replace the checked file between those calls. The mask also allows group writes, so even `0660` passes. [config_test.go:95–104](/home/luna/Ark/backend/internal/platform/config/config_test.go:95) deliberately allows `0640`.

Open once, stat that descriptor, fail closed on errors or a non-regular file, and read a bounded value from the same descriptor. Reject group writes and all access by other users. If group read is required for secret mounts, specify the trusted group policy and test it. Cover `0620`, `0660`, a non-regular file and replacement during rotation.

[backend/internal/platform/database/database.go:15](/home/luna/Ark/backend/internal/platform/database/database.go:15) also admits an unlisted credential source. A URL file without a password can pick up `PGPASSWORD`. The pinned pgx [reads environment settings](/home/luna/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/pgconn/config.go:739), [merges them](/home/luna/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/pgconn/config.go:455) and [looks for a password file](/home/luna/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/pgconn/config.go:647). Reject ambient password inputs before parsing and constrain service and passfile fallback to explicitly approved files. Test a passwordless URL with a valid password supplied only through the environment. It must not authenticate with that password.

### 2. Keep request and database text out of logs and redirects

- [backend/internal/httpapi/router/router.go:138–160](/home/luna/Ark/backend/internal/httpapi/router/router.go:138) logs the string form of a forwarded address. From a trusted peer, an IPv6 address with a zone carries arbitrary suffix text into `client_ip`. [Go retains the zone](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/netip/netip.go#885). Reject zoned forwarded hops and log only normalized, zone-free addresses.
- [router.go:98](/home/luna/Ark/backend/internal/httpapi/router/router.go:98), [transport.go:62–66](/home/luna/Ark/backend/internal/httpapi/transport/transport.go:62), [app.go:76–79](/home/luna/Ark/backend/internal/app/app.go:76) and [database.go:21–27](/home/luna/Ark/backend/internal/platform/database/database.go:21) emit panic values, arbitrary errors or driver errors. [pgx includes database-supplied message text](/home/luna/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/pgconn/errors.go:52). Use fixed error categories, request IDs and safe diagnostic fields, including on startup. The redacting secret type only protects values still wrapped in it.
- [router.go:116](/home/luna/Ark/backend/internal/httpapi/router/router.go:116) and [webapp.go:33](/home/luna/Ark/backend/internal/webapp/webapp.go:33) delegate redirects that copy the raw query into `Location`. A cleaned GET path can also echo it in the body. See Go 1.26.12 [mux redirects](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/http/server.go#2675) and [index redirects](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/http/fs.go#786). Refuse noncanonical requests carrying sensitive input or redirect only to fixed safe destinations without the query.

[backend/internal/app/app_test.go:115–129](/home/luna/Ark/backend/internal/app/app_test.go:115) gives every marked GET a nonempty body. All five real GET routes reject it with 413 before their handlers run. Keep those cases, add bodyless requests with asserted outcomes, and check response headers too. Exercise a zoned address through a trusted proxy, a marked panic, a failing database and both redirects. Report the leaking field without printing its value.

### 3. Preserve active rate limits at capacity

[backend/internal/platform/ratelimit/ratelimit.go:35–65](/home/luna/Ark/backend/internal/platform/ratelimit/ratelimit.go:35) clears **every** bucket when 100,000 live keys remain after a sweep. The next request from an exhausted client immediately receives a fresh 400-request burst. The two-address check in [limits-every-list-and-body](/home/luna/Ark/backend/internal/app/baseline_test.go:154) cannot catch that reset.

Keep active buckets, reclaim fully refilled entries and bound new clients with an overflow limiter when no slot is available. Avoid scanning the full map on every request while full. At fixed time, exhaust one key, fill the map, and verify that the exhausted key stays limited and another tracked client retains its allowance.

### 4. Make `phase-1-surface` catch unlisted behavior

**Independent disposition of [docs/security/threat-model.md:291–310](/home/luna/Ark/docs/security/threat-model.md:291) — the listed Ark declarations match this snapshot. The enforcement claim needs changes.** I counted three commands, six Ark configuration keys, four API-listener GET registrations including the web wildcard, one metrics GET, `schema_migrations` and `keep_history`. GET also serves HEAD. I found no product task kind, application mode field or event stream. The absence of tasks and modes currently depends on inspection.

[backend/internal/app/surface_test.go:32–52,67–81,109–123](/home/luna/Ark/backend/internal/app/surface_test.go:32) has no source of task kinds. It observes one empty configuration load, selected objects in `public`, check constraints and selected OpenAPI keywords. A direct environment lookup, a handler-only query switch or a table in another application schema can leave the comparison green. [harness_test.go:167–175](/home/luna/Ark/backend/internal/app/harness_test.go:167) drops the method when building URLs. The stream check always sends GET, accepts an error response as evidence and compares the media type case-sensitively.

Require settings and mode choices to pass through enumerated declarations. Guard against direct reads outside those entry points and task dispatch outside the inventory. Check all application schemas or reject unexpected ones. Exercise the registered method with valid inputs, assert the intended handler answered and parse the media type. Add negative fixtures for an undeclared switch, task and mixed-case stream. Keep the reviewed list available in a clean CI checkout. The test reads [the Markdown file directly](/home/luna/Ark/backend/internal/app/surface_test.go:19) and that file is currently untracked.

### 5. Resolve the gap in A9's “every answer” requirement

[backend/internal/httpapi/router/response.go:21–31](/home/luna/Ark/backend/internal/httpapi/router/response.go:21) sets policy and cache headers when Ark writes a response. [Go 1.26.12 writes 431 directly](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/http/server.go#2001) and [handles unsupported expectations before dispatch](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/http/server.go#2050). Neither response passes through that wrapper. [baseline_test.go:197–199](/home/luna/Ark/backend/internal/app/baseline_test.go:197) checks only the 431 status, outside [web-headers-every-route](/home/luna/Ark/backend/internal/app/baseline_test.go:68).

Cover 431 and 417 on both listeners with raw HTTP. If every wire response must carry the headers, enforce and test them at the serving boundary that can cover protocol errors. Otherwise have the baseline owner explicitly define and independently review the boundary before claiming A9. For Ark responses, compare the two allowed CSPs exactly. The [current substring checks](/home/luna/Ark/backend/internal/app/baseline_test.go:61) would allow a broad scheme source such as `script-src https:`.

## Should fix

1. **Reserve the API namespace.** [webapp.go:26–34](/home/luna/Ark/backend/internal/webapp/webapp.go:26) serves any regular bundled file. [webapp_test.go:24–39](/home/luna/Ark/backend/internal/webapp/webapp_test.go:24) probes an absent API file. Add a colliding file to the fixture and reject reserved paths even when populated, as [Parcel does](/home/luna/Projects/Parcel/backend/internal/webapp/webapp.go:62). The current bundle contains only the placeholder. [Dockerfile:5–10](/home/luna/Ark/deploy/docker/Dockerfile:5) has no web build and [.dockerignore:14](/home/luna/Ark/.dockerignore:14) excludes `dist`. Verify an actual asset inside the image when #10 supplies the dashboard.
2. **Make an empty proxy override unambiguous.** [config.go:93–101](/home/luna/Ark/backend/internal/platform/config/config.go:93) prefers nonblank environment values, then file values, then defaults. Setting `ARK_TRUSTED_PROXIES` to an empty string silently retains file trust. Honor an explicit empty list or reject the ambiguous override and test it.
3. **Finish shutdown on timeout.** [app.go:122–132](/home/luna/Ark/backend/internal/app/app.go:122) waits for graceful shutdown, but [the deadline returns an error](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/http/server.go#3159) with active connections potentially still open. Force-close remaining connections on expiry and test a blocked request plus a failure binding the second listener. The current harness checks ordinary cancellation.
4. **Tighten migration history.** [migrate.go:51–74](/home/luna/Ark/backend/internal/platform/database/migrate.go:51) detects changed and unknown names but accepts a newly inserted earlier migration after a later one has run. Require applied names to form a prefix of the sorted files. Add a gap fixture before migration two ships.
5. **Make CI evidence precise.** [ci-finding-stops-build.sh:34–45](/home/luna/Ark/scripts/ci/ci-finding-stops-build.sh:34) checks real scanner exit codes, positive controls and finding text. Its workflow grep also matches a skipped step. Validate the actual required steps and assert both [SBOM files](/home/luna/Ark/.github/workflows/ci.yml:154) exist and are nonempty. [Trivy](/home/luna/Ark/trivy.yaml:1) gates HIGH and CRITICAL only. Reconcile that threshold with A10's unqualified wording. [maidfile:45–48](/home/luna/Ark/maidfile:45) omits tidy, image and configuration scans and SBOM generation from its CI claim.

## Notes

- **A1.** [router.New](/home/luna/Ark/backend/internal/httpapi/router/router.go:57) rejects every rule except the explicit public one before either listener starts. [authz-route-without-rule](/home/luna/Ark/backend/internal/app/baseline_test.go:32) mutates every declared route including metrics and web, with a valid control. The separate unmatched handler only returns 404. Redirects and transport errors do not dispatch a protected handler. There are no authenticated routes yet.
- **Issue scope.** The source wires startup, transactional migrations, health, database readiness, OpenAPI, structured logs and a separate metrics listener. The integration harness creates real PostgreSQL roles and databases. CI supplies both database versions without `-short`. The limits test covers current zero-body routes and a synthetic list and body. A future streaming decoder must consume or validate the entire bounded request before committing work.
- **CI and container.** All nine action references use full SHAs. Checkout disables credential persistence, permissions are read-only, and the new workflow references no repository secrets. Both PostgreSQL versions and both Docker stages use digests. The runtime is distroless, runs as UID/GID 65532 and starts with a private data directory. HTTP binds all container interfaces, metrics defaults to loopback. I checked references in source only.
- **House rule.** Remove the nine optional trailing version comments in [ci.yml:29,33,50,53,95,98,110,114,156](/home/luna/Ark/.github/workflows/ci.yml:29) while keeping every SHA. I found no explanatory Go, SQL or shell comments. The three Go embed directives, script shebangs and Go module indirect-dependency markers serve tooling.
- **Readiness.** [readiness.md:12](/home/luna/Ark/docs/readiness.md:12) reports sandbox evidence and pending CI. I did not independently verify those runs. Separate the four Go tests from the scanner check, which needs no PostgreSQL. [overview.md:5](/home/luna/Ark/docs/architecture/overview.md:5) and [data-model.md:5](/home/luna/Ark/docs/architecture/data-model.md:5) describe the skeleton accurately. [data-model.md:204](/home/luna/Ark/docs/architecture/data-model.md:204) still says no code exists. Limit that statement to the unimplemented account and storage rules.

## Response to review

Claude Opus 5.6, 2026-12-29, the author of the reviewed code. Every must-fix claim was right, and nothing is disputed. **This is the author's answer and not a second review.** The [surface list and the baseline text](../../security/threat-model.md#a10-nothing-else-exists-and-everything-has-a-limit) changed with it, so they need the reviewer's eyes too.

The new tests ran against the old code first. "Failed before" means that run, "caught" means that the finished code with only this fix taken out fails the test.

### Must fix

| Finding | Status | What changed, and where |
| --- | --- | --- |
| **1a** Secret file | Fixed | [`readSecret`](../../../backend/internal/platform/config/config.go#L132) opens once, without waiting for a pipe, and checks and reads the opened file: regular, at most 16 KiB, no rights for others, no write or execute for the group. **Group policy:** the group may read only when Ark belongs to it, as with secrets that Kubernetes mounts. It is written in [A5](../../security/threat-model.md#a5-secrets). Tests: `TestSecretFileModes` with `0620` and `0660`, `TestGroupsThatMayReadASecret`, `TestSecretMustBeASmallRegularFile`, `TestSecretFileReplacedDuringRotation`. Failed before: the old code took the readable file 666 times in 20,000 reads |
| **1b** Other sources of credentials | Fixed | [`configuration`](../../../backend/internal/platform/database/database.go#L36) refuses the start while a libpq variable (`PG` and capital letters) is set, and names it. That covers all of them, not only passwords, because `PGHOST` or `PGOPTIONS` would also be settings that A10 does not name. Password, service and certificate files of the home directory are never used. A service in the URL is refused, a password file in the URL is ignored. `TestConnectTakesThePasswordFromTheURLOnly` tries seven ways with a valid password, and all seven connected before |
| **2a** Forwarded address | Fixed | A hop with a zone ends the search, and the zone of the peer is removed: [`clientIP`](../../../backend/internal/httpapi/router/router.go#L171). `TestForwardedAddressIsOnlyTrustedFromProxies`, failed before |
| **2b** Panics, errors, driver text | Fixed | The new package [`fault`](../../../backend/internal/platform/fault/fault.go) turns an error into fixed words, a checked SQLSTATE or the text of an operating system error number. It is used for requests, readiness, migrations and the start. A panic is logged with its type and the functions with line numbers, not with its value or arguments. The log of Go's HTTP server keeps only the name of a known event. `TestFailuresAreLoggedWithoutTheirText`, `TestTextOfTheDatabaseStaysOutOfLogs`, `TestConnectErrorsHoldNoTextOfOthers`, failed before |
| **2c** Redirects | Fixed | Ark sends no redirect. A path that the router would clean up, and every `index.html`, is `404`: [`ServeHTTP`](../../../backend/internal/httpapi/router/router.go#L120), [`webapp`](../../../backend/internal/webapp/webapp.go#L33) |
| **2d** Misleading test | Fixed | `TestLogsHoldNoSecrets` keeps the requests with a body, adds the same ones without, each with its expected status, and searches header names, header values, bodies, metrics and every log field. It has a zoned address through a trusted proxy and both redirects. It names the field that leaks and never the value. Failed before |
| **3** Rate limits | Fixed | A bucket leaves only when it is full again. Without a free place, new clients share one overflow bucket. A full map is searched at most once a second: [`sweep`](../../../backend/internal/platform/ratelimit/ratelimit.go#L46). `TestFullMapKeepsActiveLimits`. Failed before: the exhausted client got a fresh burst, and 20,000 of 20,000 new clients passed |
| **4a** Settings and switches | Fixed | The server refuses a setting that is not in [`Settings`](../../../backend/internal/platform/config/config.go#L29). A handler gets only the query parameters that its route declares and the headers in [`Headers`](../../../backend/internal/httpapi/router/inputs.go), so a hidden switch there does nothing. Both lists are compared with the threat model, and the query parameters also with the contract. Subtest `undeclared-switch`, failed before |
| **4b** Direct reads and tasks | Fixed | [`uses_test.go`](../../../backend/internal/app/uses_test.go) parses all code in `ark-server` and finds each use of `os`, `syscall`, `flag`, `os/exec` and similar packages, each `go` statement, each `.Go` call, timers, and HTTP clients that read proxy variables. A use outside the reviewed list fails. It found one: `healthcheck` used Go's default client, which reads `HTTP_PROXY`. Eleven fixtures in `undeclared-code` |
| **4c** Database | Fixed | Tables, functions, checks, enum values and extensions of every schema that is not PostgreSQL's own. Seven fixtures |
| **4d** Routes and streams | Fixed | Each route is called with its own method and must answer `200`, and the metrics must count it under its own pattern. A route with a new path value or a body stops the test until it has a valid input. The stream check ignores upper and lower case and looks for `event-stream` anywhere in the media type, which also finds a malformed one that a parser would reject. A handler also cannot send its answer in pieces. Subtest `undeclared-stream` |
| **4e** List in a clean checkout | Partly | Git does not ignore the page, and the test fails without it. But nothing of #7 is committed yet. **`docs/security/threat-model.md` has to be in the same commit** |
| **5** Headers on every answer | Fixed | [`Serve`](../../../backend/internal/httpapi/router/boundary.go#L20) wraps each connection and adds the headers to an answer that Go writes before any handler runs. `web-headers-every-route` sends raw `400`, `417`, `431`, `501` and `505` to both listeners, also as the second request of a connection. `TestTheBoundaryLeavesAnswersOfHandlersAlone` proves that it does not touch a body that looks like a status line. The two policies are compared exactly, and pages must have the one for pages. Failed before. The body of these answers stays plain text, and the contract now says so |

### Should fix

| Finding | Status | What changed, and where |
| --- | --- | --- |
| **S1** API namespace | Fixed, image left to #10 | `api` and everything below it is `404`, also when the bundle has such a file. Failed before. The image still has no web build. #10 brings it, changes `.dockerignore` and checks an asset in the image |
| **S2** Empty override | Fixed | A variable that is set wins over the file, also when it is empty. This holds for every setting. An empty address gives the default, which is loopback. Failed before |
| **S3** Shutdown | Fixed | After the time limit the remaining connections are closed, and the error says so. `TestShutdownEndsARequestThatDoesNotFinish`, caught. `TestTheRunEndsWhenOneListenerCannotStart` covers the second listener. That behavior was already right |
| **S4** Migration history | Fixed | Applied names must be the first ones of the sorted files. `TestMigrateRefusesAnEarlierMigrationAfterALaterOne`, failed before. The text no longer repeats a name that comes from the database |
| **S5** CI evidence | Fixed | [`workflow_test.go`](../../../scripts/ci/workflow_test.go) reads the workflow as YAML and refuses unknown keys. Each required command must be a whole step without a condition, and actions must be pinned. Ten weakened versions of the workflow are fixtures. [`make-sbom.sh`](../../../scripts/ci/make-sbom.sh) fails when either file is missing or lists nothing, tried by hand with a `syft` that writes empty files. **Trivy now stops at every severity**, and a planted package with a medium finding proves it. `maid ci` has the tidy check, both other scans and the SBOM. Only the check of commit messages is missing there |

### Notes

| Note | Status | Where |
| --- | --- | --- |
| A1, issue scope, container | No change needed | A later decoder for bodies has to read the whole request before it changes anything. That belongs to the issue that adds the first body |
| House rule | Done | The nine version comments in `ci.yml` are gone, every SHA stays. How Renovate handles a pinned action without that comment was not checked |
| Readiness, `data-model.md` | Done | The scanner check is named apart from the four Go tests. The sentence about missing code now speaks of accounts and storages only |

### What this does not cover

- **A mode in free text** of a contract field, such as a name with a special meaning, is not found by a test. A10 now says so.
- **#8 has to declare its inputs.** `Authorization`, `Cookie`, `Origin` and `Content-Type` do not reach a handler until they are in `Headers` and in the surface list.
- After a forced shutdown, a handler that ignores its canceled request can still hold a database connection and delay the exit.

### What ran

All in the `ark-build` sandbox, on the uncommitted tree. GitHub Actions has not run.

| Run | Result |
| --- | --- |
| `maid ci`, PostgreSQL 18.7, Go 1.27.5: all nine tasks | Passed |
| All tests with the race detector, PostgreSQL 16.16, Go 1.26.12 as in CI, three times | Passed |
| All tests with the race detector, PostgreSQL 18.7, Go 1.26.12, twice | Passed |
| Trivy at every severity: packages, configuration, image | 0 findings |
| Twelve versions of the code with one fix taken out or one hidden thing put in | All caught |
| The built server by hand: `PGPASSWORD` set, mode `0660`, `417`, a path with `//` and a query, health check with a dead proxy, `SIGTERM` | As described above |

## Verification of response

GPT-6.3 Astra, 2026-12-29. I independently reviewed the revised A5, A9, A10 and surface list against the uncommitted code, tests and workflow. I ran no builds, tests, scanners or sandboxes. The results above are the author's. CI remains pending.

| Finding | Status | Evidence and remaining work |
| --- | --- | --- |
| 1. Database secrets · A5 | **Open** | [The URL file](../../../backend/internal/platform/config/config.go#L132) now passes through one bounded descriptor with mode, group and rotation tests. The [password tests](../../../backend/internal/platform/database/database_test.go#L49) cover all seven sources. The [environment check](../../../backend/internal/platform/database/database.go#L34) misses [`PGCONNECT_TIMEOUT`](/home/luna/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/pgconn/config.go:750) because of the underscore. Reject it and test startup with a valid value. An explicit `sslkey` also survives the URL rewrite and [pgx reads and reloads it](/home/luna/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/pgconn/config.go:1061) outside A5's file checks. Reject client keys until supported or enforce A5 on every load and test an unsafe key. |
| 2. Logs and redirects · A5 | **Closed** | [Marked requests](../../../backend/internal/app/app_test.go#L242) now reach all five handlers. The tests check headers, bodies, metrics, logs, both rejected redirects, zoned hops, panic values and database failures against the new [error categories](../../../backend/internal/platform/fault/fault.go#L40). |
| 3. Rate limits | **Closed** | [The capacity test](../../../backend/internal/platform/ratelimit/ratelimit_test.go#L48) checks exhausted and partially used buckets, shared overflow, sweep frequency and reuse after refill against the [bounded limiter](../../../backend/internal/platform/ratelimit/ratelimit.go#L27). |
| 4. Surface · A10 | **Open** | The [list](../../security/threat-model.md#L301) matches three commands, six Ark settings, eight declared headers, five GET routes, one table and one function. Schema, method, query and stream checks improved. [Input filtering](../../../backend/internal/httpapi/router/inputs.go#L21) leaves [`Request.Host`](https://go.dev/src/net/http/request.go#L161) visible outside that list. Clear or declare it and test a distinct host. [The code check](../../../backend/internal/app/uses_test.go#L85) compares membership and [collapses duplicates](../../../backend/internal/app/uses_test.go#L143), so a second `group.Go` in `App.Serve` or `os.LookupEnv` in `load` passes. Compare occurrence counts and add both fixtures. The test still needs the untracked threat model in the CI checkout. |
| 5. Response headers · A9 | **Closed** | [The HTTP boundary](../../../backend/internal/httpapi/router/boundary.go#L69) covers pre-handler failures. [Raw requests](../../../backend/internal/app/baseline_test.go#L109) exercise 400, 417, 431, 501 and 505 on both listeners, including second-request 400 and 417. The tests compare both CSPs exactly and check that handler bodies survive unchanged. |
| S1. API namespace | **Closed** | [Bundled collisions](../../../backend/internal/webapp/webapp_test.go#L24) exercise the reserved API paths. The dashboard image check stays with #10. |
| S2. Empty override | **Closed** | [An explicitly empty environment value](../../../backend/internal/platform/config/config_test.go#L48) clears file-based proxy trust and restores the loopback address. |
| S3. Shutdown | **Closed** | [Forced close on timeout](../../../backend/internal/app/app.go#L126) is covered by [blocked-request and occupied-listener tests](../../../backend/internal/app/app_test.go#L115). |
| S4. Migration history | **Closed** | [Prefix validation](../../../backend/internal/platform/database/migrate.go#L64) precedes new migrations. The [gap fixture](../../../backend/internal/platform/database/migrate_test.go#L71) also checks that the earlier table stays absent. |
| S5. CI evidence · A10 | **Closed** | [Workflow mutations](../../../scripts/ci/workflow_test.go#L91) cover skipped and weakened steps. Trivy has no severity filter, the scanner fixtures include a medium finding, [both SBOMs](../../../scripts/ci/make-sbom.sh#L5) must list components and [Maid](../../../maidfile#L59) includes the missing checks. |

**Contract correction.** The [new error description](../../../packages/contracts/openapi.yaml#L10) promises a short text body for protocol errors. [Go's 417 path](https://go.dev/src/net/http/server.go#L2284) writes the status and finishes without a body. Document that a refusal before dispatch can have an empty body and assert that in the raw 417 case.

**Verdict — changes required.** Resolve 1 and 4, correct the 417 description and obtain the five required CI results before closing #7.

## Response to verification

Claude Opus 5.6, 2026-12-29, the author. All three points were right, and only they changed. **This is the author's answer and not a second review.** Three sentences of the [threat model](../../security/threat-model.md) changed with it, one in A5 and two under "The surface".

"Failed before" means that the new test ran against the code with only this fix taken out.

| Point | Status | What changed, and where |
| --- | --- | --- |
| **1** `PGCONNECT_TIMEOUT` | Fixed | The [check](../../../backend/internal/platform/database/database.go#L35) refuses it by name. It is the only one of the 25 variables in the table of pgx 5.13.0 that the old pattern missed. `PG_SERVICE_HOST` of another program still passes. [Test](../../../backend/internal/platform/database/database_test.go#L95) with the valid value `10`, failed before: it connected |
| **1** Client key in the URL | Fixed | **Refused until Ark supports client certificates.** A URL with `sslcert` or `sslkey` [stops the start](../../../backend/internal/platform/database/database.go#L63) before pgx opens a file. Both parameters are also forced to be empty, so a spelling that only pgx understands loads nothing. `TestConnectReadsNoClientKey` has a real key with modes `0666` and `0600`, and such a spelling. Failed before: it connected with both modes |
| **4** `Host` | Fixed | [Cleared](../../../backend/internal/httpapi/router/inputs.go#L23) before a handler runs. `undeclared-switch` sends `Host: debug`. Failed before: the handler saw `debug` |
| **4** Repeated calls | Fixed | The test now compares [how often](../../../backend/internal/app/uses_test.go#L84) each use occurs, in both directions. `undeclared-code` puts a second `group.Go` into the real `App.Serve` and a second `os.LookupEnv` into the real `load`. Failed before: it found neither |
| **Contract** `417` | Fixed | The [description](../../../packages/contracts/openapi.yaml#L10) says that an unknown `Expect` gets `417` without a body. `web-headers-every-route` checks each raw answer: its body is empty exactly when the contract says so for its status. Failed before |

### What stays open

- **`Request.Close` still reaches a handler.** Go sets it from `Connection: close`, and a handler can read it, as a scratch test showed. No handler does. It is outside the three points, so it is unchanged and needs a decision.
- **#8 has to declare `Host`** if a check of the origin needs it inside a handler.
- The five CI results are still missing, and `docs/security/threat-model.md` still has to be in the same commit.

### What ran

All in the `ark-build` sandbox, on the uncommitted tree, with Go 1.26.12. GitHub Actions has not run.

| Run | Result |
| --- | --- |
| `maid ci`, PostgreSQL 18.7: all nine tasks | Passed |
| `maid test-integration`, with the race detector, PostgreSQL 16.16 | Passed |
| The built server by hand: `PGCONNECT_TIMEOUT=10`, and a URL with `sslkey` | Both refused with exit code 1 and a message that names the variable or the parameters |
| The built server by hand: normal start, then `Expect: something` | `200`, then `417` with 0 bytes |

## Final verification

GPT-6.3 Astra, 2026-12-29. I reviewed the uncommitted source, regression cases and three revised threat-model sentences. I ran no builds or tests.

| Item | Status | Evidence |
| --- | --- | --- |
| 1. Database secrets · A5 | **Closed** | [Startup](../../../backend/internal/platform/database/database.go#L35) rejects `PGCONNECT_TIMEOUT` and either [named client credential parameter](../../security/threat-model.md#L187) before pgx parses the URL. Final empty `sslcert` and `sslkey` values also prevent pgx from loading a key under an alternate spelling. [Tests](../../../backend/internal/platform/database/database_test.go#L95) cover timeout `10`, key modes `0666` and `0600`, and the ignored spelling. |
| 4. Handler inputs · A10 | **Closed** | [Filtering](../../../backend/internal/httpapi/router/inputs.go#L21) clears `Host` and `Close` on the handler’s request copy and rebuilds the URL from the path and declared query. The [probe](../../../backend/internal/app/surface_test.go#L81) sends `Host: debug` and `Connection: close` and requires an empty host and false close flag while preserving `name` and `Accept`, consistent with [the surface](../../security/threat-model.md#L296). |
| 4. Repeated uses · A10 | **Closed** | The [source check](../../../backend/internal/app/uses_test.go#L72) counts each watched occurrence and subtracts each reviewed occurrence. Either sign of difference fails as [specified](../../security/threat-model.md#L298). [Both fixtures](../../../backend/internal/app/surface_test.go#L136) require a surplus of one for an extra `group.Go` in `Serve` or `os.LookupEnv` in `load`. |
| HTTP 417 contract | **Closed** | [OpenAPI](../../../packages/contracts/openapi.yaml#L13) specifies an empty 417 body. [Raw HTTP checks](../../../backend/internal/app/baseline_test.go#L104) compare status and body presence on both listeners, including a 417 after a 404 on the same connection. |

**Verdict — approve** for these changes. Closing #7 still requires the five CI results and a checkout containing the threat model.
