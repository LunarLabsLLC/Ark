# Ark accounts, organizations and permissions · Independent review of #8

**Changes required. Hold #8.** Start with transaction isolation. With PostgreSQL set to `REPEATABLE READ`, two owners both left the same organization in an existing race test. A second test committed an organization change after the caller lost the required right.

GPT-6.3 Astra, 2026-12-29. I reviewed the uncommitted backend, migration, API contract and tests on `main` at `d61a422` against [#8](https://github.com/LunarLabsLLC/Ark/issues/8), [threat-model.md:106](/home/luna/Ark/docs/security/threat-model.md:106) and [data-model.md:147](/home/luna/Ark/docs/architecture/data-model.md:147). I excluded the dashboard, web tasks and web CI jobs for #10. The findings below are from source review unless marked reproduced.

## Critical · reproduced in the review sandbox

### 1. Use a fresh database snapshot after the organization lock · A3

[transaction.go:21](/home/luna/Ark/backend/internal/platform/database/transaction.go:21) inherits the connection's isolation level. [administer.go:18](/home/luna/Ark/backend/internal/tenancy/administer.go:18) locks the organization, rereads the actor and compares the rights of other administrators. [administer.go:49](/home/luna/Ark/backend/internal/tenancy/administer.go:49) locks the row without updating it. Under [PostgreSQL Repeatable Read](https://www.postgresql.org/docs/18/transaction-iso.html#XACT-REPEATABLE-READ), each waiter keeps the snapshot it acquired before the wait. Two people can change distinct membership rows and each still counts the other owner at [administer.go:80](/home/luna/Ark/backend/internal/tenancy/administer.go:80).

I ran `TestA3/last-owner` and `TestA3/authority-lost-while-waiting` with `default_transaction_isolation=repeatable%20read` on the test database URL. [rights_test.go:528](/home/luna/Ark/backend/internal/app/rights_test.go:528) reported both `[204 204]` and `[200 204]`, followed by **0 owners are left**. At [rights_test.go:568](/home/luna/Ark/backend/internal/app/rights_test.go:568), the organization PATCH after loss of the right returned 200 and changed the database. Some other revocations returned 500. Both cases passed at the normal default.

**Fix.** Explicitly begin transactions that rely on rereading after a lock with `pgx.ReadCommitted`. Keep the lock and subsequent reads as separate statements. Run both cases with a repeatable-read connection default in CI. Check the isolation assumption for invitation acceptance, setup and account edits too.

## High · permissions and identity

### 2. Enforce `project:read` on each listed project · A1, A3

[openapi.yaml:1229](/home/luna/Ark/packages/contracts/openapi.yaml:1229) and [organization/projects.go:14](/home/luna/Ark/backend/internal/httpapi/organization/projects.go:14) require this right. [authz.go:82](/home/luna/Ark/backend/internal/authz/authz.go:82) checks only the key's scope for `AnyProject` and lets a person through. [authz/projects.go:18](/home/luna/Ark/backend/internal/authz/projects.go:18) and [access/projects.go:33](/home/luna/Ark/backend/internal/access/projects.go:33) accept **any** project permission on the owner. A custom role with `org:read` and `backup:read` sees every project ID, slug, name and description. A previously issued `project:read` key still lists those rows after its owner is reduced to that role. The corresponding detail request is denied.

**Fix.** Filter before pagination by the precise right held through the organization, direct grant or team, intersected with key scopes and the key's project restriction. Assert returned IDs and cursors for a person and both key types before and after losing just this right, with another project as a control.

### 3. Recheck time after waiting for locks · A2, A3

[guard.go:115](/home/luna/Ark/backend/internal/httpapi/router/guard.go:115) checks recency once. [principal.go:42](/home/luna/Ark/backend/internal/authz/principal.go:42) checks session liveness inside the transaction using `now()`. [invitations.go:143](/home/luna/Ark/backend/internal/tenancy/invitations.go:143) uses it again after the organization lock at [invitations.go:167](/home/luna/Ark/backend/internal/tenancy/invitations.go:167). A request started just before session expiry, the one-hour boundary or invitation expiry can still complete after that boundary. [PostgreSQL fixes now() at transaction start](https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT). [rights_test.go:552](/home/luna/Ark/backend/internal/app/rights_test.go:552) sets expiry to the earlier blocking transaction's start, so it catches an explicit edit and misses elapsed time.

**Fix.** Acquire the relevant locks, then compare the stored expiry, activity and authentication times to a fresh wall clock in a subsequent check. Carry the route's recency requirement into the mutation. Test each deadline by letting it pass while the request waits, without editing the row.

### 4. Bind provider linking to a live, recent, uncancelled attempt · A2

[provider.go:104](/home/luna/Ark/backend/internal/identity/provider.go:104) claims the attempt before the external token exchange. [provider.go:222](/home/luna/Ark/backend/internal/identity/provider.go:222) only needs the initiating session to remain live. [account.go:66](/home/luna/Ark/backend/internal/identity/account/account.go:66) never checks its age. Someone who starts linking at minute 59 can finish at minute 61. Deleting the attempt at [attempts.go:148](/home/luna/Ark/backend/internal/identity/attempts.go:148) during the exchange also fails to stop linking. The identity link and sibling-session revocations commit before [provider.go:151](/home/luna/Ark/backend/internal/identity/provider.go:151) tries to settle the attempt, and zero affected rows count as success.

**Fix.** After the exchange, lock and validate the returned attempt, provider, initiating session, expiry, connecting flag and recent sign-in inside the transaction that links the identity and records the event. Require exactly one transition to connected. Test cancellation and expiry during the exchange and assert that the link, events and sibling sessions reflect refusal.

### 5. Commit a successful second factor with the session and event · A2, A4

[secondstep.go:41](/home/luna/Ark/backend/internal/identity/secondstep.go:41) verifies before it starts the completion transaction. [recovery.go:69](/home/luna/Ark/backend/internal/identity/twostep/recovery.go:69) commits `used_at` through the pool. [authenticator.go:137](/home/luna/Ark/backend/internal/identity/twostep/authenticator.go:137) commits `last_step` separately. When the event at [signin.go:137](/home/luna/Ark/backend/internal/identity/signin.go:137) fails, the session rolls back and the recovery code is gone. Two different valid codes for one attempt can both be spent even though only one completion wins.

**Fix.** Lock and validate the attempt first. Consume the successful factor, finish the attempt, create the session and append its event in one transaction. Preserve failed-guess accounting on refusal. [requests_test.go:72](/home/luna/Ark/backend/internal/app/requests_test.go:72) actually submits a recovery code but [audit_test.go:193](/home/luna/Ark/backend/internal/app/audit_test.go:193) excludes both factor tables and the attempt. Assert the exact rows on audit failure for both methods and race two different codes on one attempt. Treat burning a WebAuthn challenge as a separate replay-prevention decision.

### 6. Reject missing security fields before applying zero values · A3

[openapi.yaml:2771](/home/luna/Ark/packages/contracts/openapi.yaml:2771) requires `disabled` and [openapi.yaml:2882](/home/luna/Ark/packages/contracts/openapi.yaml:2882) requires an explicitly nullable `project_id`. [transport.go:62](/home/luna/Ark/backend/internal/httpapi/transport/transport.go:62) accepts missing fields. At [serviceaccounts.go:34](/home/luna/Ark/backend/internal/access/serviceaccounts.go:34) and [serviceaccounts.go:133](/home/luna/Ark/backend/internal/access/serviceaccounts.go:133) an omitted or null boolean clears `disabled_at` on an otherwise valid edit. Unexpired keys immediately work again at [apikeys.go:82](/home/luna/Ark/backend/internal/apikeys/apikeys.go:82). At [apikeys.go:135](/home/luna/Ark/backend/internal/apikeys/apikeys.go:135) and [apikeys.go:181](/home/luna/Ark/backend/internal/apikeys/apikeys.go:181) omission selects organization scope for an issuer with those rights.

**Fix.** Check field presence and nullability. Require explicit `false` to re-enable an account and explicit `null` for organization scope. Submit malformed edits to a disabled account with a live key and verify continued denial. Check both key-creation routes with omitted, null and valid project IDs.

## High · platform controls and evidence

### 7. Invalidate provider credentials consistently and preserve a way back in · A2

[providers.go:213](/home/luna/Ark/backend/internal/identity/providers/providers.go:213) only ends sign-ins when disabling an enabled provider. Changing its client ID or secret leaves sessions and pending exchanges under the old configuration active. The inverse problem arises on disable or deletion. [providers.go:254](/home/luna/Ark/backend/internal/identity/providers/providers.go:254) checks an alternative only for the operator. An invited account created at [provider.go:272](/home/luna/Ark/backend/internal/identity/provider.go:272) can depend entirely on this provider. Deletion cascades through [0002_accounts.sql:43](/home/luna/Ark/backend/internal/platform/database/migrations/0002_accounts.sql:43) and can strand a sole organization owner despite a valid owner count.

**Fix.** Invalidate affected sessions and pending attempts on credential changes, including in-flight callbacks. Separate cosmetic edits. Check affected accounts for a usable alternative under lock before irreversible unlinking, or provide an explicit, audited recovery path. Test an operator with a password and a different owner who relies on the provider.

### 8. Handle wildcard listeners and every database endpoint · A8

[Dockerfile:19](/home/luna/Ark/deploy/docker/Dockerfile:19) sets `ARK_HTTP_ADDR=:8080`. [app.go:146](/home/luna/Ark/backend/internal/app/app.go:146) adds it to every provider connection's exclusion list. [egress.go:147](/home/luna/Ark/backend/internal/platform/egress/egress.go:147) resolves the empty host, which [Go 1.26.12 rejects](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/lookup.go#252). With the image default, even public provider discovery fails before dialing. [openidtest.go:101](/home/luna/Ark/backend/internal/identity/openid/openidtest/openidtest.go:101) returns an address for any lookup, including an empty name.

Ark adds only the first configured database host and port to the exclusion list. [The pinned pgx configuration](/home/luna/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/pgconn/config.go:633) keeps other hosts in `Fallbacks`. With a concrete listener, an otherwise eligible public or allowlisted failover address can reach the dialer even when it is Ark's database.

**Fix.** Represent wildcard binds via the existing local-interface check. Distinguish Unix sockets from TCP. Include every configured database endpoint and active peer in the exclusion set. Test a public success with the image defaults, a denied alias for a second database host, and a permitted different port. At [egress_test.go:341](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:341) the new test network lacks the database DNS answer. It fails at [egress_test.go:87](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:87) before calling `Own`, so removing the interface error check would still pass that case. Supply the mapping, assert the call and include a successful control.

### 9. Apply audit protections to the relation Ark actually uses · A4

[app.go:80](/home/luna/Ark/backend/internal/app/app.go:80) extracts an application username from the URL and reports readiness after grants. An owner URL reused for the application can complete migration and be rejected only at serve time. [rights.go:60](/home/luna/Ark/backend/internal/platform/database/rights.go:60) revokes rights across all public tables, including unrelated ones. [rights.go:87](/home/luna/Ark/backend/internal/platform/database/rights.go:87) checks `public.audit_events`, while [audit.go:81](/home/luna/Ark/backend/internal/audit/audit.go:81) and [audit.go:142](/home/luna/Ark/backend/internal/audit/audit.go:142) use unqualified names. An earlier schema with a same-named table writable by the application can receive events outside the protected log. The tenant trigger at [0002_accounts.sql:194](/home/luna/Ark/backend/internal/platform/database/migrations/0002_accounts.sql:194) also resolves `roles` on the caller's [schema search path](https://www.postgresql.org/docs/18/ddl-schemas.html#DDL-SCHEMAS-PATH).

**Fix.** Before migration, reject the same effective principal and incompatible role memberships. Scope grants and revocations to Ark objects. Set a trusted search path on both connections and trigger functions, qualify the protected tables and verify the actual application principal against the migrated database. Test an earlier schema, inherited rights, the same login and an unrelated table.

### 10. Prove that each generated secret appears only once · A5

[secrets_test.go:56](/home/luna/Ark/backend/internal/app/secrets_test.go:56) silently deduplicates values. [secrets_test.go:83](/home/luna/Ark/backend/internal/app/secrets_test.go:83) strips allowed fields from **every** creation response, and line 105 drops every `Set-Cookie`. [secrets_test.go:149](/home/luna/Ark/backend/internal/app/secrets_test.go:149) repeats requests in three sessions without checking their outcomes. A handler returning the original secret again in the same field to another session passes this check. This is a blind spot in the test. I found no such repeated delivery in the handlers.

**Fix.** Bind each generated value to one request ID, successful response, intended recipient and allowed fields. Check nonempty values, unexpected duplicates and retry status before redaction. Permit the TOTP secret's URI and QR representations only within its own response. Inspect unrelated cookies, short codes in their field context, and database state before fixture cleanup at [secrets_test.go:193](/home/luna/Ark/backend/internal/app/secrets_test.go:193). Prove the test rejects an intentionally repeated disclosure. Exercise both API-issued key types on an allowed route and compare each returned value with the digest in its exact row.

## Medium · remaining baseline gaps

### 11. Record failed security proofs · A4

A wrong current password at [accounts.go:208](/home/luna/Ark/backend/internal/identity/accounts.go:208), wrong enrollment code at [authenticator.go:96](/home/luna/Ark/backend/internal/identity/twostep/authenticator.go:96) and rejected registration proof at [passkeys.go:183](/home/luna/Ark/backend/internal/identity/passkeys/passkeys.go:183) return 422. [guard.go:133](/home/luna/Ark/backend/internal/httpapi/router/guard.go:133) omits that status, and [signin.go:142](/home/luna/Ark/backend/internal/identity/signin.go:142) excludes it too. Early authentication and throttle failures can also exit before an event. Repeated attempts to replace a sign-in method can leave no refusal history.

**Fix.** Classify failed proofs explicitly and record one bounded, secret-free refusal with the request ID. Test each rejection and failure to append its event. Reconcile the five exemptions at [audit_test.go:22](/home/luna/Ark/backend/internal/app/audit_test.go:22) with A4, distinguishing a preview from persisted attempts, challenges and cancellation.

### 12. Require CSRF proof when replacing existing browser state · A9

[guard.go:95](/home/luna/Ark/backend/internal/httpapi/router/guard.go:95) checks Origin on writes but starts CSRF checks at `DuringSignIn`. [signin.go:30](/home/luna/Ark/backend/internal/httpapi/signin/signin.go:30) and [signin.go:99](/home/luna/Ark/backend/internal/httpapi/signin/signin.go:99) accept an ambient session on password sign-in. A same-origin request without proof can replace it at [sessions.go:56](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:56), contrary to [openapi.yaml:26](/home/luna/Ark/packages/contracts/openapi.yaml:26). The foreign-origin check still applies. [baseline_test.go:110](/home/luna/Ark/backend/internal/app/baseline_test.go:110) repeats the same route threshold.

**Fix.** Require proof for any write that uses or replaces an existing session or attempt. Exercise missing, mismatched and correct tokens with both cookie states on the entry routes. Define how an anonymous initial request satisfies A9.

### 13. Align throttling with the daily limit and protect account access · A2, A10

[limits.go:19](/home/luna/Ark/backend/internal/identity/limits/limits.go:19) uses process-local, continuously refilling buckets. [limits_test.go:43](/home/luna/Ark/backend/internal/identity/limits/limits_test.go:43) allows more than 100 or 300 requests within six hours despite [openapi.yaml:17](/home/luna/Ark/packages/contracts/openapi.yaml:17) promising a daily stop. Another replica or a restart has fresh counters. [signin.go:67](/home/luna/Ark/backend/internal/identity/signin.go:67) charges the email before verification. Someone who knows an email can keep a password-only account throttled, including the holder's correct password as asserted at [signin_test.go:156](/home/luna/Ark/backend/internal/app/signin_test.go:156).

**Fix.** Define and enforce the documented window across instances. Keep responses indistinguishable and provide a separately throttled, verified way to regain access. Test restart, two instances, sustained exhaustion and a real user's return. See [OWASP's account lockout guidance](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html#account-lockout).

### 14. Enforce account and organization budgets · A10

[router.go:143](/home/luna/Ark/backend/internal/httpapi/router/router.go:143) limits client addresses. [guard.go:141](/home/luna/Ark/backend/internal/httpapi/router/guard.go:141) limits refusals per actor. Successful requests distributed over addresses have no shared account or organization limit. [baseline_test.go:252](/home/luna/Ark/backend/internal/app/baseline_test.go:252) tests different IPs with 403 responses on protected paths. Separately, [organizations.go:112](/home/luna/Ark/backend/internal/tenancy/organizations.go:112) checks the global organization count while holding only a session lock. Two sessions can both take the last slot.

**Fix.** Apply bounded quotas to authenticated accounts and organizations. Serialize the global capacity check with creation. Test two addresses for one account, several accounts for one tenant, an unrelated tenant that continues working, and two simultaneous creations at the limit.

## Lower priority · robustness

### 15. Bound the stored password profile

[password.go:22](/home/luna/Ark/backend/internal/identity/password/password.go:22) creates Argon2id hashes with 64 MiB, three passes, one lane, a 16-byte random salt and 32-byte output. Verification uses a dummy hash for missing accounts, concurrency slots and a constant-time comparison. [password.go:96](/home/luna/Ark/backend/internal/identity/password/password.go:96) accepts arbitrary stored memory and iteration costs and only requires a nonempty decoded digest. A damaged imported row can exhaust memory on login.

**Fix.** Validate the supported parameter sets, salt and digest sizes before calling Argon2id. Test malformed values through the parser without allocating the requested resources.

## Evidence for all 31 required tests

I ran `go test -race -count=1 -timeout 10m ./backend/...` through [boat.sh:1](/home/luna/Ark/scripts/boat.sh:1) in `ark-review-8` with Go 1.26.12 and the PostgreSQL 18 test service. An initial JSON run printed passes for all 31 named subtests and ended with wrapper status 143. A fresh full run exited **0**. The separate isolation run in finding 1 exited **1**. I deleted the sandbox and verified its absence. These are independent review runs. CI remains a separate release condition.

The rows follow [threat-model.md:569](/home/luna/Ark/docs/security/threat-model.md:569). **Direct** means a relevant regression would fail the cited assertion. **Partial** identifies an untested part of the rule. **Failed** means an existing assertion caught a real failure in the additional configuration.

### A1 and A2 · tenant boundaries and sessions

| Test | Assessment |
| --- | --- |
| [`authz-every-route-as-outsider`](/home/luna/Ark/backend/internal/app/rights_test.go:257) | Direct. Compares valid foreign slugs, IDs and nested objects with missing ones and checks stored state. Includes keys on reads. |
| [`authz-every-route-by-role`](/home/luna/Ark/backend/internal/app/rights_test.go:277) | Partial. Compares written statuses. Skips all signed-in columns for entry routes and never checks which rows a 200 contains. See 2. |
| [`session-after-sign-out`](/home/luna/Ark/backend/internal/app/signin_test.go:60) | Direct. Replays the old cookie on a read and write, verifies 401 and counts remaining sessions. |
| [`session-after-reset`](/home/luna/Ark/backend/internal/app/signin_test.go:81) | Partial. Checks siblings, pending password sign-in, linking, disabling and deletion. Missing provider credential edits. See 7. |
| [`sign-in-limits`](/home/luna/Ark/backend/internal/app/signin_test.go:138) | Partial. Real address and email bursts, unknown accounts, second step and Retry-After. Missing the daily boundary, multiple processes and recovery from sustained throttling. See 13. |

### A2 · freshness, replay and setup

| Test | Assessment |
| --- | --- |
| [`recent-sign-in-every-sensitive-route`](/home/luna/Ark/backend/internal/app/signin_test.go:195) | Partial. Uses 61 and 59 minutes on authenticated changes. Misses time spent waiting and the provider callback. See 3–4. |
| [`totp-and-recovery-code-once`](/home/luna/Ark/backend/internal/app/signin_test.go:227) | Direct. Races the same code on separate attempts, checks cookies and late replay, and rejects the enrollment code. Add the inverse race from 5. |
| [`setup-needs-proof`](/home/luna/Ark/backend/internal/app/setup_test.go:37) | Direct. Compares open and closed refusals, including missing and wrong proof, no configured secret, restart against the same database, changed secret and malformed retries. Checks account count and access. |
| [`setup-two-at-once`](/home/luna/Ark/backend/internal/app/setup_test.go:113) | Direct. Eight claims across two servers yield one session, one administrator and identical 409 refusals for the rest. |
| [`setup-nothing-in-log`](/home/luna/Ark/backend/internal/app/setup_test.go:141) | Direct. Tries log words as credentials and scans completed logs for marked values with and without setup configured. |
| [`https-before-secrets`](/home/luna/Ark/backend/internal/app/setup_test.go:168) | Partial. Checks status, cookies, redirects, proxy trust and bad public URL. [scene_test.go:262](/home/luna/Ark/backend/internal/app/scene_test.go:262) removes activity timestamps. Age a cookie and key and compare raw timestamps to catch credential use before refusal. |

### A3 · effective rights

| Test | Assessment |
| --- | --- |
| [`key-after-owner-lost-right`](/home/luna/Ark/backend/internal/app/rights_test.go:356) | Partial. Verifies member, service and project-detail reductions. Misses list contents and an owner retaining a different project permission. See 2. |
| [`people-only-with-full-key`](/home/luna/Ark/backend/internal/app/rights_test.go:396) | Direct. Exercises a full key alone and alongside an admin cookie, plus a key presented as a password. |
| [`role-raises-itself`](/home/luna/Ark/backend/internal/app/rights_test.go:439) | Direct. Attempts grants through member, role, team, project, invitation and machine paths, with allowed controls. |
| [`last-owner`](/home/luna/Ark/backend/internal/app/rights_test.go:500) | **Failed under Repeatable Read.** Checks both statuses and the remaining owner count in concurrent departures and demotions. |
| [`authority-lost-while-waiting`](/home/luna/Ark/backend/internal/app/rights_test.go:536) | **Failed under Repeatable Read.** A separate connection holds the lock and changes authority. Add natural expiry as in 3. |
| [`administrator-stays`](/home/luna/Ark/backend/internal/app/rights_test.go:577) | Direct for both administrator permissions, mixed gains and losses, owners, direct and team rights, positive additions and self-demotion. [rights_test.go:314](/home/luna/Ark/backend/internal/app/rights_test.go:314) shares the production view and permission set. Add an independent two-project expectation and removal of a redundant grant covered elsewhere. |

### A4 and A5 · audit and secrets

| Test | Assessment |
| --- | --- |
| [`audit-every-changing-route`](/home/luna/Ark/backend/internal/app/audit_test.go:119) | Partial. Checks event fields and request IDs, origin and role denials. Explicit exclusions and untested failed proofs remain. See 11. |
| [`audit-write-fails`](/home/luna/Ark/backend/internal/app/audit_test.go:186) | Partial. Revokes event insertion, requires 500 and checks selected rows and cookies. Excludes the spent recovery code. See 5. |
| [`audit-change-as-application`](/home/luna/Ark/backend/internal/app/audit_test.go:215) | Direct. Requires SQLSTATE 42501 for the real application role, checks owner triggers, unchanged history and startup refusal. Extend for 9. |
| [`secret-marked-everywhere`](/home/luna/Ark/backend/internal/app/secrets_test.go:172) | Partial. Searches responses, logs, metrics, audit and stored rows. [secrets_test.go:375](/home/luna/Ark/backend/internal/app/secrets_test.go:375) inspects a separate setup process. No trace capture. Repeat disclosure in the allowed field is invisible. See 10. |
| [`secret-moved-to-other-row`](/home/luna/Ark/backend/internal/app/secrets_test.go:245) | Direct. Moves ciphertext between apps, setups and providers and exercises actual consumers. Scope the final log assertion to its own request. |
| [`secret-from-dump`](/home/luna/Ark/backend/internal/app/secrets_test.go:296) | Partial. Checks four sealing contexts with correct, wrong and empty keys. [secrets_test.go:349](/home/luna/Ark/backend/internal/app/secrets_test.go:349) takes an arbitrary row and splits the key at the last underscore, which can fall inside the random suffix. Use the issued row's prefix and an allowed read with a working key control. |

### A8 and A9 · network and browser

| Test | Assessment |
| --- | --- |
| [`egress-address-notations`](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:172) | Direct for literals, mapped addresses, mixed DNS results and positive dial controls. Some unusual spellings can pass on a missing fake DNS entry. Assert the normalized lookup or an explicit parse refusal. |
| [`egress-name-moves`](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:263) | Direct. Requires the first checked IP, two lookups and no second dial after rebinding. |
| [`egress-allowed-name-forbidden-address`](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:283) | Partial. Direct database and metadata cases count dials. The lost-interface case fails earlier on DNS. Missing the shipped bind and database failover. See 8. |
| [`egress-redirect`](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:381) | Direct. Counts requests and dials for GET and POST across five redirect statuses. The provider-specific check only requires an error. |
| [`egress-endless-answer`](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:418) | Direct. Tests the body boundary, oversized headers, a silent TLS peer and the configured timeout. |
| [`egress-plain-http`](/home/luna/Ark/backend/internal/platform/egress/egress_test.go:479) | Direct. Requires zero dials, a successful HTTPS control, rejection of bad certificates and insecure discovery endpoints. |
| [`egress-only-one-client`](/home/luna/Ark/backend/internal/app/uses_test.go:229) | Direct for the source inventory. Injected examples exercise the syntax scan. Dependency internals and runtime data flow remain outside it. |
| [`web-foreign-origin`](/home/luna/Ark/backend/internal/app/baseline_test.go:99) | Direct for Origin. Checks changing routes with foreign, missing and null origins plus successful controls. CSRF coverage stops short of sign-in entry routes. See 12. |

## Other checks

- **Tenant and administrator boundaries.** I found no confirmed cross-organization read in the normal configuration. [administer.go:58](/home/luna/Ark/backend/internal/tenancy/administer.go:58) compares each other administrator's rights by user, project and permission. Organization rights cover matching project rights. The view at [0002_accounts.sql:304](/home/luna/Ark/backend/internal/platform/database/migrations/0002_accounts.sql:304) includes team grants. The isolation failure in 1 undermines the timing of this comparison.
- **Sessions and passkeys.** [sessions.go:56](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:56) rotates the token and deletes the replaced session. [cookies.go:19](/home/luna/Ark/backend/internal/httpapi/transport/cookies.go:19) sets secure host cookies. [passkeys.go:55](/home/luna/Ark/backend/internal/identity/passkeys/passkeys.go:55) requires user verification and the configured RP and origin. [passkeys.go:279](/home/luna/Ark/backend/internal/identity/passkeys/passkeys.go:279) locks the credential, validates the assertion and rejects counter warnings. [methods_test.go:59](/home/luna/Ark/backend/internal/app/methods_test.go:59) exercises altered origins, challenges, RP IDs, handles, verification flags, signatures and counter races with a software authenticator. I did not test physical devices.
- **Stored secrets.** [sealing.go:22](/home/luna/Ark/backend/internal/platform/sealing/sealing.go:22) uses AES-256-GCM with random nonces and binds table, column and row. [apikeys.go:202](/home/luna/Ark/backend/internal/apikeys/apikeys.go:202) stores the full key's SHA-256 digest and a lookup prefix. [apikeys.go:82](/home/luna/Ark/backend/internal/apikeys/apikeys.go:82) checks expiry, revocation and disabled accounts. The response handling and scope findings above still apply.
- **Scope and hygiene.** The surface check passed. I found reserved permissions and no later-phase route, task, table, switch or handler stub in the reviewed changes. I found no added source comments in the backend, migration or contract. `git diff --check` passed for the tracked backend, contract and module changes.

## Author response

2026-12-29. All 15 findings are accepted and fixed in the working tree. Parts of 5, 7, 8, 9, 11, 13 and 14 are solved differently from the proposal, and one part of 11 is not changed. Each is marked with **Different** or **Not changed** and a reason.

I broke 41 places of the fixes one at a time, most of them by going back to the old line, and ran the named tests. Each time at least one failed. The line numbers above are from before the changes.

| Finding | Where it is fixed | Tests that fail without it |
| --- | --- | --- |
| 1 | [transaction.go:25](/home/luna/Ark/backend/internal/platform/database/transaction.go:25) runs every transaction at Read Committed, whatever the connection says, and repeats it after `40001` and `40P01`, five times at most. [database.go:63](/home/luna/Ark/backend/internal/platform/database/database.go:63) sets the same level for the whole connection | `last-owner`, `authority-lost-while-waiting`, `setup-two-at-once`, `TestOnlyOneOfTwoAtOnce` and `TestTheLastPlaceIsGivenOnce` run under all three levels on a connection that [starts at that level](/home/luna/Ark/backend/internal/app/isolation_test.go:21). `TestInTx…`, `TestConnectDecidesTheSettingsOfTheSession` |
| 2 | [projects.go:18](/home/luna/Ark/backend/internal/authz/projects.go:18) and [projects.go:35](/home/luna/Ark/backend/internal/access/projects.go:35) ask for `project:read` before the page is cut | `key-after-owner-lost-right`: list, cursors and details for a person, their key, a key of one project and a service account |
| 3 | [principal.go:48](/home/luna/Ark/backend/internal/authz/principal.go:48) locks the session and then reads its times against `clock_timestamp()`. It also repeats the one-hour rule of the route. The same clock in [invitations.go:143](/home/luna/Ark/backend/internal/tenancy/invitations.go:143), [attempts.go:83](/home/luna/Ark/backend/internal/identity/attempts.go:83) and [authenticator.go:81](/home/luna/Ark/backend/internal/identity/twostep/authenticator.go:81) | `TestDeadlinesPassWhileWaiting`: ten requests that wait for a lock until the time has passed. No row is edited meanwhile |
| 4 | [provider.go:249](/home/luna/Ark/backend/internal/identity/provider.go:249) demands a recent sign-in. [provider.go:254](/home/luna/Ark/backend/internal/identity/provider.go:254) needs exactly one live attempt in the transaction that connects. [provider.go:156](/home/luna/Ark/backend/internal/identity/provider.go:156) is the same condition for every other end of an attempt | `TestWhatChangesWhileTheProviderAnswers`: cancelled, expired, new client secret, an hour passed, signed out, each during the exchange, for connecting, signing in and an invited person |
| 5 | [secondstep.go:28](/home/luna/Ark/backend/internal/identity/secondstep.go:28) holds the attempt, uses the code, ends the attempt, creates the session and writes the event in one transaction. A wrong code still counts | `TestSecondFactorIsSpentWithTheSession`, `audit-write-fails` |
| 6 | [transport.go:86](/home/luna/Ark/backend/internal/httpapi/transport/transport.go:86) checks presence and `null` for every body | `TestMissingFieldsAreRefused` takes every field of every body from the contract. `TestOnlyAnExplicit…` for the two cases of the finding |
| 7 | [providers.go:220](/home/luna/Ark/backend/internal/identity/providers/providers.go:220) ends sessions and attempts after a new client ID or secret. [providers.go:278](/home/luna/Ark/backend/internal/identity/providers/providers.go:278) locks the connected accounts and refuses the deletion with `provider_needed` | `session-after-reset`, `TestProviderThatSomebodyNeeds`, and the race in `TestOnlyOneOfTwoAtOnce` |
| 8 | [egress.go:158](/home/luna/Ark/backend/internal/platform/egress/egress.go:158) leaves a listener without a host to the check of the own addresses. [database.go:37](/home/luna/Ark/backend/internal/platform/database/database.go:37) names every database server and leaves out sockets | `egress-allowed-name-forbidden-address`, `TestProvidersAndTheAddressesOfArk`, `TestEndpointsNamesEveryDatabaseServer` |
| 9 | [rights.go:58](/home/luna/Ark/backend/internal/platform/database/rights.go:58) touches only the tables of Ark. [rights.go:93](/home/luna/Ark/backend/internal/platform/database/rights.go:93) refuses an owner, a superuser and every membership that can change them. [audit.go:81](/home/luna/Ark/backend/internal/audit/audit.go:81) names the schema, [0002_accounts.sql:198](/home/luna/Ark/backend/internal/platform/database/migrations/0002_accounts.sql:198) and the connection have a fixed search path | `TestMigrateRefusesAnApplicationWithTooManyRights`, `TestMigrateLeavesOtherTablesAlone`, `TestEventsGoToTheProtectedTable` |
| 10 | [secrets_test.go:86](/home/luna/Ark/backend/internal/app/secrets_test.go:86) | See below |
| 11 | [problem.go:49](/home/luna/Ark/backend/internal/platform/problem/problem.go:49) marks a failed proof, [guard.go:165](/home/luna/Ark/backend/internal/httpapi/router/guard.go:165) records it as `proof_failed` | `TestFailedProofsAreEvents`, `audit-every-changing-route` |
| 12 | [guard.go:121](/home/luna/Ark/backend/internal/httpapi/router/guard.go:121) | `web-foreign-origin` with a session, an attempt, both, dead cookies and none |
| 13 | [limits.go:48](/home/luna/Ark/backend/internal/identity/limits/limits.go:48) counts in PostgreSQL, [signin.go:98](/home/luna/Ark/backend/internal/identity/signin.go:98) | `TestGuessesOfADay` with two servers and a restart, `sign-in-limits` |
| 14 | [guard.go:59](/home/luna/Ark/backend/internal/httpapi/router/guard.go:59), [limits.go:15](/home/luna/Ark/backend/internal/httpapi/router/limits.go:15), [organizations.go:193](/home/luna/Ark/backend/internal/tenancy/organizations.go:193) | `TestBudgets`, `TestTheLastPlaceIsGivenOnce` |
| 15 | [password.go:94](/home/luna/Ark/backend/internal/identity/password/password.go:94) accepts only the one profile that Ark writes | `TestVerifyRejectsMalformedHashes` |

### What is different, and why

- **1. A few single statements outside a transaction** rely on the level of the connection. Under Repeatable Read without it, the slower of two requests can get `500` instead of `409`. It still changes nothing. The server cannot reach this state, because it sets the level itself.
- **4. No new reason.** A sign-in that is not recent any more ends as `signed_out`, which the contract and the web app already know. The person has to sign in again either way.
- **5. Different.** A WebAuthn challenge is still used up before the transaction, also when the event cannot be written. It would otherwise work a second time.
- **7. Different.** *Disabling* a provider that somebody needs stays possible. It removes no connection, can be undone, and an operator must be able to do it at once when a provider was taken over. Whoever changes the client keeps their own session, as with a new password. Otherwise a typing error in the secret would lock out the only person who can correct it.
- **8. Different.** The active peer is not listed separately. The names are resolved again for every connection. What remains is an old address of a database whose name has moved, and only when it is public or listed. It would also have to answer HTTPS with a valid certificate.
- **9. Different.** There is no check before the migration. It is the last step inside the same transaction, so a refusal leaves no table behind. The test looks for that.
- **11. Not changed.** `429` and callers without a valid session or key stay in the request log and in the metrics. An event for each would let anybody fill the audit log. The five exemptions stay too: [audit_test.go:22](/home/luna/Ark/backend/internal/app/audit_test.go:22) now proves that a preview changes nothing and the other four only the short-lived attempt, whose end is always an event. A sentence about this in A4 is for the owner of the threat model.
- **12. A first request without a session or an attempt** needs only the `Origin`. The contract now says so. The way back from a provider is a `GET` and is protected by `state`.
- **13. Different.** The way back in is a passkey, a sign-in provider or a browser that is still signed in. Guesses at the password do not stop any of them. Someone with only a password and a new browser has to wait for the end of the 24 hours. Phase 1 sends no email, so a verified way for this case is a decision for the owner.
- **14. Different.** The budgets of accounts and organizations are in the process, like the one for addresses. One server is what [overview.md](/home/luna/Ark/docs/architecture/overview.md) describes for now, with Valkey later.

### 10 in detail

Every value that Ark shows once now belongs to one request ID, one successful answer and its fields. It must not be empty and must not have been known before. A failed answer may contain none. Cookies other than the two of Ark are searched, short codes are searched in quotation marks, and the rows of a provider are searched before the test deletes it. The [answers to a repeat](/home/luna/Ark/backend/internal/app/secrets_test.go:242) in three sessions are written down. `TestTheSecretsTestNoticesARepeat` gives the check 15 second answers, 12 bad and 3 harmless ones, and a key that the real server returned twice made `secret-marked-everywhere` fail. `secret-names-its-issuer` uses both kinds of keys and compares each secret with the hash in its row.

### The tests marked as partial

- **`authz-every-route-by-role`** searches every answer for IDs of the other organization. Entry routes keep one column, because they have no signed-in caller.
- **`recent-sign-in-every-sensitive-route`** is completed by the tests of 3 and 4.
- **`https-before-secrets`** ages the cookie and the key and compares the stored times of their last use.
- **`administrator-stays`** has two projects whose reach is written down and read through the API, and removes a grant that a team also gives.
- **`audit-write-fails`** compares every table. Only the used challenge is left out, and the claimed attempt of a provider.
- **`secret-from-dump`** uses the prefix of the issued row and a working key as the control. **`secret-moved-to-other-row`** looks for the log line of its own request.
- **`egress-address-notations`** checks that each unusual spelling is looked up and reaches a public address, or is read as an address without a lookup.
- **Traces:** Ark has none in Phase 1, so there is nothing to capture.

### What ran

In the sandbox `ark-build-8`, on the same tree, only documents changed afterwards:

- `maid services-up && maid ci` on PostgreSQL 18.7: exit 0. This includes the race suite, lint with 0 issues and the scans.
- `go test -race -count=1 -timeout 10m ./...` on PostgreSQL 16.16: exit 0. 252 tests and subtests passed, none failed or was skipped, and all 31 named tests are among them.

A run before that failed once on PostgreSQL 16 in `TestBudgets`. The test expected an empty budget after a pause in which it had already filled again. The test was wrong and is corrected.

## Verification

**Changes required · 2026-12-29.** The two reproduced A3 failures are fixed. Hold #8 for the five cases below. The first two affect network isolation and access to accounts. These are findings from the revised source, distinct from the tests I ran.

### What passed independently

On the revised working tree at `d61a422`, I ran `go test -race -count=1 -timeout 10m ./backend/...` with JSON reporting in `ark-review-8` against the default PostgreSQL 18.7 service. **250 tests and subtests passed, zero failed or skipped.** I matched all 31 names in [the #8 row](/home/luna/Ark/docs/security/threat-model.md:572) to passing subtests. I also ran `TestA3/last-owner` and `TestA3/authority-lost-while-waiting` separately with the connection default set first to Repeatable Read and again to Serializable. Both runs passed all six cases across the three isolation levels. The tests check the incoming level before Ark starts its transaction.

I checked all 15 replies, the new test assertions and the pinned Go 1.26.12 decoder and HTTP transport. The tracked backend and contract diff passed the whitespace check. I found no added code comments or new later-phase surface. I did not repeat the author's mutation runs, PostgreSQL 16 run or CI. The dashboard is outside this review.

### Remaining blockers

#### V1 · High · Protect live database peers when DNS changes (8, A8)

[database.go:37](/home/luna/Ark/backend/internal/platform/database/database.go:37) enumerates configured TCP names including fallbacks. [app.go:145](/home/luna/Ark/backend/internal/app/app.go:145) passes these to [egress.go:147](/home/luna/Ark/backend/internal/platform/egress/egress.go:147) for a fresh lookup. A pool connection can still be using remote address A on port 5432 while the database name now answers only B. An otherwise permitted alias for A on that port passes the check at [egress.go:113](/home/luna/Ark/backend/internal/platform/egress/egress.go:113) and reaches the dialer at [egress.go:121](/home/luna/Ark/backend/internal/platform/egress/egress.go:121). A rolling failover or a resolver returning different subsets is enough. [Go dials TCP before starting TLS](https://go.googlesource.com/go/+/refs/tags/go1.26.12/src/net/http/transport.go#1815). A certificate failure comes too late for [A8](/home/luna/Ark/docs/security/threat-model.md:263). This finding concerns the connection itself. It does not establish that PostgreSQL accepted HTTP or received credentials.

**Fix and test.** Keep the configured-name checks and include the actual remote TCP peers for the lifetime of pooled connections, accounting for multiple connections to one peer. Extend [provider_test.go:131](/home/luna/Ark/backend/internal/app/provider_test.go:131) with a live peer absent from the next DNS answer. Expect zero dial calls for its alias and a successful control on a different permitted port. Wildcard listeners and static fallbacks are fixed.

#### V2 · High · Keep successful sign-ins from exhausting every way back in (13, A2)

[limits.go:30](/home/luna/Ark/backend/internal/identity/limits/limits.go:30) and [limits.go:48](/home/luna/Ark/backend/internal/identity/limits/limits.go:48) count all calls against the same persistent 300-per-address window. Both the challenge at [secondstep.go:74](/home/luna/Ark/backend/internal/identity/secondstep.go:74) and the valid assertion at [secondstep.go:104](/home/luna/Ark/backend/internal/identity/secondstep.go:104) spend a slot. **150 successful passkey sign-ins** spread over a day behind one office address consume the entire allowance with zero wrong proofs. The next passkey, provider start ([provider.go:39](/home/luna/Ark/backend/internal/identity/provider.go:39)) and password confirmation from an existing session all get 429 for the rest of the window. [signin.go:98](/home/luna/Ark/backend/internal/identity/signin.go:98) changes only the account key. [signin_test.go:203](/home/luna/Ark/backend/internal/app/signin_test.go:203) exhausts only the email allowance. The separate test at [limits_test.go:24](/home/luna/Ark/backend/internal/identity/limits/limits_test.go:24) checks counts without any sign-in outcome.

**Fix and test.** Keep burst controls on every path. Separate the daily guess limit from successful authentications and challenge issuance. Reserve guesses atomically so parallel requests cannot exceed the cap. Give verified alternatives independent bounded capacity. Exercise successful sign-ins from one address, exhaust its password allowance and complete an alternate proof from that same address. The restart and shared-counter fix works. A password-only user in a new browser still has no assured return if someone keeps exhausting each new window. That recovery policy needs an explicit decision.

#### V3 · High · Check the session after the last blocking lock (3, 4, A2)

The original exchange and account-lock cases now pass. [account.go:71](/home/luna/Ark/backend/internal/identity/account/account.go:71) checks the session **before** the callback at [provider.go:251](/home/luna/Ark/backend/internal/identity/provider.go:251) waits for the provider's share lock at [providers.go:145](/home/luna/Ark/backend/internal/identity/providers/providers.go:145). A concurrent cosmetic provider edit can hold the row at [providers.go:209](/home/luna/Ark/backend/internal/identity/providers/providers.go:209) without invalidating the attempt. If the one-hour boundary passes during that wait, [provider.go:254](/home/luna/Ark/backend/internal/identity/provider.go:254) checks only the attempt. The link and revocation of other sessions can still commit. The new capacity lock has the same ordering for session expiry at [organizations.go:113](/home/luna/Ark/backend/internal/tenancy/organizations.go:113) and [organizations.go:194](/home/luna/Ark/backend/internal/tenancy/organizations.go:194).

**Fix and test.** Lock the relevant records first, then recheck the live session and required recency immediately before the protected change. Add cases to [waiting_test.go:30](/home/luna/Ark/backend/internal/app/waiting_test.go:30) that hold the provider or instance row across the deadline without editing the session. Assert refusal, no link or new organization, and no sibling-session revocation. [provider_test.go:35](/home/luna/Ark/backend/internal/app/provider_test.go:35) advances the deadline during the exchange, before the session check.

#### V4 · Medium · Validate the same field names the handler consumes (6, A3)

[transport.go:65](/home/luna/Ark/backend/internal/httpapi/transport/transport.go:65) decodes into a struct and separately checks exact map keys at [transport.go:93](/home/luna/Ark/backend/internal/httpapi/transport/transport.go:93). [Go accepts case-insensitive struct matches and processes fields in order](https://pkg.go.dev/encoding/json#Unmarshal). With a valid `project_id` followed by a differently cased `PROJECT_ID` set to `null`, the presence check sees the UUID while [apikeys.go:181](/home/luna/Ark/backend/internal/apikeys/apikeys.go:181) sees a nil pointer. A caller entitled to both scopes can unintentionally issue an organization-wide key. The same ambiguity can override `disabled` on a service account. The caller still needs the underlying permissions. [The closed request schema](/home/luna/Ark/packages/contracts/openapi.yaml:2892) disallows the second spelling.

**Fix and test.** Reject noncanonical, duplicate and colliding keys before binding security fields. Add raw-body cases in both orders alongside [fields_test.go:93](/home/luna/Ark/backend/internal/app/fields_test.go:93). Assert no key or account change. The original missing-field and explicit-null tests pass.

#### V5 · Medium · Make the A4 exemptions agree with the event writers (11)

[threat-model.md:179](/home/luna/Ark/docs/security/threat-model.md:179) excludes 429 responses and callers without a valid session or key. The router follows that distinction. The sign-in service at [signin.go:159](/home/luna/Ark/backend/internal/identity/signin.go:159) excludes only 422 among recognized errors. A blocked authenticator at [authenticator.go:149](/home/luna/Ark/backend/internal/identity/twostep/authenticator.go:149) returns 429 through the deferred writer at [secondstep.go:40](/home/luna/Ark/backend/internal/identity/secondstep.go:40), while an early limit at [secondstep.go:33](/home/luna/Ark/backend/internal/identity/secondstep.go:33) bypasses it. [audit_test.go:60](/home/luna/Ark/backend/internal/app/audit_test.go:60) explicitly expects anonymous proof failures to be events. Also, cancellation at [attempts.go:160](/home/luna/Ark/backend/internal/identity/attempts.go:160) and expiry at [signin.go:177](/home/luna/Ark/backend/internal/identity/signin.go:177) can remove attempts without a terminal event despite A4's last sentence.

**Fix and test.** Apply the 429 decision consistently. Distinguish bounded sign-in results from unauthenticated requests to protected routes in A4. State whether cancellation and expiry count as results. Assert the event count by request ID for each case, including both 429 paths. The three signed-in failed proofs now produce the expected events.

### Other decisions and test limits

| Findings | Disposition |
| --- | --- |
| 1, 2, 10, 15 | Closed. Explicit Read Committed, project visibility before paging, repeated-secret detection and the exact password profile address the original failures. |
| 5 | Accepted. TOTP and recovery-code use now commit with the session and event. Consuming a WebAuthn challenge on failure is defensible. [audit_test.go:203](/home/luna/Ark/backend/internal/app/audit_test.go:203) excludes the entire attempt or setup table. Narrow this to the expected row and fields so changes to a second browser's attempt fail the test. |
| 7 | Accepted for existing sessions and attempts. Keeping the editor's session during rotation and reversible emergency disablement have a recovery rationale. Deletion checks dependent users under lock. One follow-up remains at [provider.go:64](/home/luna/Ark/backend/internal/identity/provider.go:64). A start can read the old configuration, wait in discovery, then store a fresh attempt after rotation or disablement. Revalidate the enabled configuration under lock before insertion. The callback reopens the provider at [provider.go:116](/home/luna/Ark/backend/internal/identity/provider.go:116), so a disabled provider still fails closed. |
| 9, 12 | Accepted. The final privilege check runs inside the migration transaction and the rollback tests check for leftover tables. Live browser state now requires CSRF proof. The first-request Origin exception is explicit in [openapi.yaml:32](/home/luna/Ark/packages/contracts/openapi.yaml:32) and should also be stated in A9. |
| 14 | Accepted for the documented single-server deployment. The capacity lock prevents two successful claims on the last slot. [budgets_test.go:51](/home/luna/Ark/backend/internal/app/budgets_test.go:51) and [budgets_test.go:67](/home/luna/Ark/backend/internal/app/budgets_test.go:67) check a minimum and eventual throttling. A doubled burst can still pass. Use a fixed clock to check the precise upper bounds and refill rates. |

## Author response 2

2026-12-29. V1 to V5 and the follow-ups of 5, 7, 9 and 14 are accepted and fixed in the working tree. The line numbers in "Verification" are from before these changes.

I broke 45 places of the new fixes one at a time and ran the tests named here. Three breaks survived at first: the last checks of a sign-in with a passkey and of a connection, and a callback that also touched the attempt of a second browser. Each got a case of its own. Now every break makes at least one test fail.

| Finding | Where it is fixed | Tests that fail without it |
| --- | --- | --- |
| V1 | [peers.go:27](/home/luna/Ark/backend/internal/platform/database/peers.go:27) remembers the remote address of every connection that the pool makes. [database.go:37](/home/luna/Ark/backend/internal/platform/database/database.go:37) names them before the configured servers, and [egress.go:152](/home/luna/Ark/backend/internal/platform/egress/egress.go:152) asks for the list again at every dial | [`TestTheDatabaseServerThatTheNameLeftBehind`](/home/luna/Ark/backend/internal/app/provider_test.go:170): zero dials to the live peer, to the next one after a move and to the one before it. Other ports of the same address work. [`TestEndpointsNamesEveryDatabaseServer`](/home/luna/Ark/backend/internal/platform/database/database_test.go:201) compares with a real connection |
| V2 | [limits.go:70](/home/luna/Ark/backend/internal/identity/limits/limits.go:70) reserves a place in one statement before the proof is checked, and [limits.go:116](/home/luna/Ark/backend/internal/identity/limits/limits.go:116) returns it after a right one. [limits.go:23](/home/luna/Ark/backend/internal/identity/limits/limits.go:23) gives each kind of proof its own count. Challenges and provider starts only have the burst limit | [`TestManyPeopleBehindOneAddress`](/home/luna/Ark/backend/internal/app/office_test.go:17): one address with 299 of 300 wrong proofs of six kinds, then right ones of all six kinds, which leave the count at 299, then the last wrong password and the other ways from the same address. [`TestGuessesAtTheSameMoment`](/home/luna/Ark/backend/internal/identity/limits/limits_test.go:115), [`TestEveryWayHasItsOwnGuesses`](/home/luna/Ark/backend/internal/identity/limits/limits_test.go:180), [`TestAGuessOfYesterdayIsNotGivenBackToday`](/home/luna/Ark/backend/internal/identity/limits/limits_test.go:155) |
| V3 | [principal.go:51](/home/luna/Ark/backend/internal/authz/principal.go:51) locks the session, checks it, runs the change and checks both times again after its last statement, still inside the transaction. [attempts.go:84](/home/luna/Ark/backend/internal/identity/attempts.go:84) does the same for an attempt and [invitations.go:192](/home/luna/Ark/backend/internal/tenancy/invitations.go:192) for an invitation | [`TestDeadlinesPassWhileWaiting`](/home/luna/Ark/backend/internal/app/waiting_test.go:14) has eight more requests, among them the locks of a provider, a role and the row that counts places. [`TestDeadlinesPassWhileTheProviderIsChanged`](/home/luna/Ark/backend/internal/app/waiting_test.go:73) is your cosmetic edit. [`TestASignInExpiresWhileItWaits`](/home/luna/Ark/backend/internal/app/waiting_test.go:113) has the four ways to finish a sign-in |
| V4 | [transport.go:110](/home/luna/Ark/backend/internal/httpapi/transport/transport.go:110) compares every key, also in nested objects and lists, before anything is bound. An unknown, repeated or differently spelled one answers `400 invalid_body` | [`TestDecodeAcceptsOneSpellingOnly`](/home/luna/Ark/backend/internal/httpapi/transport/transport_test.go:28). [`TestMissingFieldsAreRefused`](/home/luna/Ark/backend/internal/app/fields_test.go:14) tries four wrong spellings of every field in the contract. The two cases of the finding in both orders: [`TestOnlyAnExplicitNullMakesAKeyForTheOrganization`](/home/luna/Ark/backend/internal/app/fields_test.go:158), [`TestOnlyAnExplicitFalseEnablesAServiceAccount`](/home/luna/Ark/backend/internal/app/fields_test.go:101). The nested `holder`: [`TestTheHolderOfAccessIsNamedOnce`](/home/luna/Ark/backend/internal/app/fields_test.go:138) |
| V5 | [signin.go:163](/home/luna/Ark/backend/internal/identity/signin.go:163) leaves out `429` on every path. [endings.go:52](/home/luna/Ark/backend/internal/identity/endings.go:52) ends attempts and writes one event for each that had no result, for [endings.go:75](/home/luna/Ark/backend/internal/identity/endings.go:75) and [endings.go:81](/home/luna/Ark/backend/internal/identity/endings.go:81). [app.go:178](/home/luna/Ark/backend/internal/app/app.go:178) runs the second once a minute | [`TestWhatIsNotAnEvent`](/home/luna/Ark/backend/internal/app/endings_test.go:208) counts events by request ID, with both `429` paths. [`TestEveryBeginningHasAnEnd`](/home/luna/Ark/backend/internal/app/endings_test.go:90): five kinds of attempt, cancelled and expired, with a locked attempt, without a writable audit log and in the running server |
| 5, follow-up | [audit_test.go:31](/home/luna/Ark/backend/internal/app/audit_test.go:31) names the one row and the one field that may change without an event. Everything else in the database is compared | A callback or a passkey that touches another browser's attempt makes `audit-write-fails` fail |
| 7, follow-up | [providers.go:155](/home/luna/Ark/backend/internal/identity/providers/providers.go:155) compares the client ID and the sealed secret under the lock, [provider.go:74](/home/luna/Ark/backend/internal/identity/provider.go:74) asks it in the transaction that stores the attempt | [`TestAProviderThatChangesBeforeTheSignInLeaves`](/home/luna/Ark/backend/internal/app/endings_test.go:273): a new client ID, a new secret, turned off, renamed and unchanged, each during discovery, for signing in and connecting |
| 9, follow-up | [A9](/home/luna/Ark/docs/security/threat-model.md:281) now has the exception for a first request | `web-foreign-origin`, as before |
| 14, follow-up | [router.go:81](/home/luna/Ark/backend/internal/httpapi/router/router.go:81) lets a test stop the clock | [`TestBudgets`](/home/luna/Ark/backend/internal/app/budgets_test.go:40): exactly 300 and then 30 in the next second for an account, 500 and 50 for an organization, 60 recorded refusals and then one in two seconds |

### What is different, and why

- **V1. A peer is remembered until the server restarts,** not only while a connection to it is open. The list can only be too long. The price: a provider that later moves to the old address and port of the database is refused until a restart.
- **V2. A right proof is counted while it is checked.** Behind an address with 299 wrong ones, two right ones at the same moment can get one `429`. Counting afterwards would let parallel guesses pass the limit.
- **V2. The setup secret** has a count of its own too. It gives nothing back, because a right one closes the setup.
- **V2. Not decided here:** a person with only a password and a new browser still waits for the end of the 24 hours. That is for the owner.
- **V3. The check is after the change and before the commit,** not before the change. Some locks are taken by the change itself, such as those of a unique key or of a deleted session. A refusal rolls everything back.
- **V5. The text of A4 is new.** It separates the results of a sign-in, which are events also without an account, from calls of protected routes, which are not. Cancelling is no longer among the routes without an event, so four are left.
- **V5. The price of an event for every expiry:** beginning a sign-in needs no proof, so one address can cause up to about 43,000 `expired` events a day with passkeys and as many with providers. A4 says so. Wrong proofs stay at 300 a day for each kind and address.
- **V5. Expiry is no longer handled in requests.** The server does it itself, and it is the only work in the background. The sentence about tasks above the surface list says so now.

### What ran

In the sandbox `ark-build-8`, on the finished tree. Only this section was added afterwards:

- `maid services-up && maid ci` on PostgreSQL 18.7: exit 0. This includes the race suite, lint with 0 issues and the scans.
- `go test -race -count=1 -timeout 10m ./...` on PostgreSQL 16.16: exit 0. 298 tests and subtests passed, none failed or was skipped, and all 31 named tests are among them.

A `maid ci` before that ended with exit 1 in lint, for a type assertion in a new test. It is corrected. CI on GitHub has not run.

## Verification 2

**Changes required · 2026-12-29.** V1, V3 and V4 are closed. The shared-address sign-in case in V2 and both 429 audit cases in V5 pass. Four blockers remain. W2 and W3 were reproduced against a running server. W1 and W4 follow from the code and test assertions.

### W1 · High · Bound anonymous starts before they produce permanent records (V5)

**Use a separate daily allowance of 300 unverified starts per client address for each of standalone passkeys and providers.** Keep the short burst limit. Reserve one slot before persisting the attempt, remember the originating address and window, and return it once the proof succeeds. Release failed insertions. Keep the charge on abandonment, cancellation and failed verification. Keep this independent of password, confirmation, second-step and proof budgets. A legitimate completion must still work when it holds the final slot.

The present limit at [limits.go:43](/home/luna/Ark/backend/internal/identity/limits/limits.go:43), [secondstep.go:83](/home/luna/Ark/backend/internal/identity/secondstep.go:83) and [provider.go:40](/home/luna/Ark/backend/internal/identity/provider.go:40) permits about **86,400 permanent expiry events a day per address** across the two methods at a sustained rate. That is over 31 million rows a year in a [grow-only table](/home/luna/Ark/docs/architecture/data-model.md:40). [endings.go:61](/home/luna/Ark/backend/internal/identity/endings.go:61) collects every due row and records each separately in one transaction. Loss of database space also stops audited account changes. This is too much exposure for a self-hosted server. [OWASP's logging guidance](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html#verification) specifically calls for testing that log growth cannot exhaust disk or database log space.

Aggregating just expiries leaves two other paths open. I confirmed that cancelling a fresh passkey challenge before proof writes `session.start / cancelled`. Provider callbacks also write cancellations and failures at [provider.go:127](/home/luna/Ark/backend/internal/identity/provider.go:127) and [provider.go:150](/home/luna/Ark/backend/internal/identity/provider.go:150). The daily provider reservation at [provider.go:289](/home/luna/Ark/backend/internal/identity/provider.go:289) is on registration, outside that callback. Bounding admission preserves A4's individual outcomes across all three paths. Test 300 abandoned or cancelled starts, refusal of the next start before insertion, successful completions behind a shared address, an independent method, restart and a late refund across the window boundary.

### W2 · High · Return reservations when no proof was checked (V2)

I reproduced both cases below on a fresh database. The counts are changes to `sum(guesses)` across the isolated fixture.

| Request | HTTP | Audit events | Daily charges |
| --- | --- | --- | --- |
| Code while the authenticator was already paused | 429 | 0 | +2, account and address. The authenticator's failure count stayed at zero |
| Registration using a just-cancelled attempt | 409 | 0 | +1, provider address |

[secondstep.go:36](/home/luna/Ark/backend/internal/identity/secondstep.go:36) reserves before [authenticator.go:149](/home/luna/Ark/backend/internal/identity/twostep/authenticator.go:149) returns the pause. [secondstep.go:51](/home/luna/Ark/backend/internal/identity/secondstep.go:51) exits before the refund at line 60. At 99 charged account guesses, one retry during the pause therefore closes both TOTP and recovery codes until the daily reset. [provider.go:289](/home/luna/Ark/backend/internal/identity/provider.go:289) reserves before validating the name or reading the attempt. [secondstep.go:113](/home/luna/Ark/backend/internal/identity/secondstep.go:113) has the same ordering for missing passkey challenges.

**Fix and test.** Check cheap prerequisites before reserving. Preserve atomic admission for actual proofs and release the reservation on a known no-check result, including a paused authenticator or an attempt lost while waiting. Extend [endings_test.go:233](/home/luna/Ark/backend/internal/app/endings_test.go:233) and [endings_test.go:268](/home/luna/Ark/backend/internal/app/endings_test.go:268) to check both counters and complete a recovery-code sign-in after the pause response at 99. The current test checks status and events only.

### W3 · Medium · Keep malformed setup requests out of the audit log (V5)

With setup open, an unknown JSON field produced **400 and an `instance.set_up / invalid_body` event**. A non-JSON content type produced **415 and an `instance.set_up / json_required` event**. A malformed password sign-in produced 400 with no event. A wrong setup proof correctly produced 403 with one `setup_refused` event. I matched events by request ID.

[accounts.go:71](/home/luna/Ark/backend/internal/identity/accounts.go:71) installs the refusal writer before decoding at line 79. [signin.go:163](/home/luna/Ark/backend/internal/identity/signin.go:163) skips 422 and 429 but still records these two pre-proof errors, contrary to [threat-model.md:181](/home/luna/Ark/docs/security/threat-model.md:181). Preserve the closed-setup response and classify unusable input before auditing proof results. Add the four controls above to [endings_test.go:208](/home/luna/Ark/backend/internal/app/endings_test.go:208). The state comparison at [scene_test.go:261](/home/luna/Ark/backend/internal/app/scene_test.go:261) excludes audit and guess rows.

### W4 · Medium · Settle a provider refusal with its event (V5)

[provider.go:150](/home/luna/Ark/backend/internal/identity/provider.go:150) inserts the refusal through the pool. A separate statement at line 153 marks the attempt refused. A failure between them leaves a committed refusal beside a `returned` attempt. There is also a deterministic case when the callback runs past expiry. The condition at [provider.go:159](/home/luna/Ark/backend/internal/identity/provider.go:159) excludes the expired row, the zero-row result is ignored, and [endings.go:57](/home/luna/Ark/backend/internal/identity/endings.go:57) later treats it as unfinished and adds `expired`. The history can show two terminal outcomes for one attempt. [waiting_test.go:168](/home/luna/Ark/backend/internal/app/waiting_test.go:168) checks the callback alone.

**Fix and test.** Let refusal, cancellation and expiry compete for one terminal transition under the row lock. Commit that transition and its event together. Define which result wins if the deadline passed and preserve the expiry check on every successful path. Run the expiry sweep twice after the delayed callback, check the start and callback request IDs together, and cover failure of the terminal write. At [endings_test.go:165](/home/luna/Ark/backend/internal/app/endings_test.go:165) compare the full expected event even when the actual target ID is empty. The current condition skips that comparison when an expected ID goes missing.

### Verified fixes and scope

- **V1, V3, V4.** The peer history and different-port controls passed, including a pool reset. Keeping old peers until restart is conservative. Final session checks inside the transaction rolled back changes across the provider and instance waits. Both field orders, duplicate keys, nested holders and the positive key-scope controls passed.
- **V2, V5 and follow-ups.** Shared-address successes, concurrent reservations, late refunds, early and late 429 audit exclusions, expiry and cancellation rollback all passed their existing tests. The audit rollback comparison now identifies the permitted row and field. Provider configuration is rechecked under lock. Fixed-clock budgets cover exact bursts and refill rates. A9 now states the first-request Origin exception. Password-only recovery from a new browser during repeated lockouts remains an owner decision.
- **Independent runs.** In `ark-review-8` on Go 1.26.12 with the default PostgreSQL 18.7 service, `go test -race -count=1 -json -timeout 10m ./backend/...` passed **296 tests and subtests, zero failed or skipped**, including all 31 named cases. Separate Repeatable Read and Serializable runs of `last-owner` and `authority-lost-while-waiting` each passed all six isolation cases. I also ran the loopback HTTP and database checks above with a disposable account and separate application and migration roles. The source comment scan and tracked whitespace check were clean. I excluded the dashboard and did not rerun PostgreSQL 16, CI or the author's mutation suite.

## Author response 3

2026-12-29. W1 to W4 are accepted and fixed in the working tree. The line numbers in "Verification 2" and in "Author response 2" are from before these changes.

I broke 32 places of the new fixes one at a time and ran the tests named here. One break survived at first: a connection that is removed while the sign-in waits for the account. The test removed it too early. It now waits at a lock, and every break makes at least one test fail.

| Finding | Where it is fixed | Tests that fail without it |
| --- | --- | --- |
| W1 | [secondstep.go:80](/home/luna/Ark/backend/internal/identity/secondstep.go:80) and [provider.go:41](/home/luna/Ark/backend/internal/identity/provider.go:41) take one of 300 places for the address before anything is stored, and return it when the start fails. The attempt keeps the place and its window in [`start_guess`](/home/luna/Ark/backend/internal/platform/database/migrations/0002_accounts.sql:124). [signin.go:158](/home/luna/Ark/backend/internal/identity/signin.go:158) returns it in the transaction that begins the session. [limits.go:119](/home/luna/Ark/backend/internal/identity/limits/limits.go:119) changes only the window that it came from | [`TestUnfinishedSignInsOfADay`](/home/luna/Ark/backend/internal/app/starts_test.go:28): the last of 300 end cancelled, expired, with a wrong passkey, cancelled at the provider, not connected and failed. All stay counted. The next start is refused before it is stored, without an event, also by a second server on the same database. The other method, a password with a second step and other addresses go on. [`TestTheLastSignInOfADay`](/home/luna/Ark/backend/internal/app/starts_test.go:128): the last place finishes in four ways and is returned, but not to the next window. [`TestAStartThatFailsIsNotCounted`](/home/luna/Ark/backend/internal/app/starts_test.go:185). [`TestManyPeopleBehindOneAddress`](/home/luna/Ark/backend/internal/app/office_test.go:25) has both starts at 299 too |
| W2 | [signin.go:166](/home/luna/Ark/backend/internal/identity/signin.go:166) says what a wrong proof is, and [signin.go:171](/home/luna/Ark/backend/internal/identity/signin.go:171) returns the place after every other result. [secondstep.go:32](/home/luna/Ark/backend/internal/identity/secondstep.go:32) and [secondstep.go:121](/home/luna/Ark/backend/internal/identity/secondstep.go:121) look at the attempt before they reserve, and [secondstep.go:130](/home/luna/Ark/backend/internal/identity/secondstep.go:130) returns the place unless a passkey was checked and refused. The registration at a provider checks no proof and reserves nothing any more | [`TestOnlyAWrongProofIsCounted`](/home/luna/Ark/backend/internal/app/charges_test.go:37) compares `sum(guesses)`, the answer and the exact events of 23 requests. Your two cases are among them, with the recovery code that works after the pause at 99, and an attempt that is lost while the request waits for the account. [`TestASignInExpiresWhileItWaits`](/home/luna/Ark/backend/internal/app/waiting_test.go:111) checks the counts too |
| W3 | [accounts.go:67](/home/luna/Ark/backend/internal/identity/accounts.go:67) asks whether the setup is open, then reads the body, and only then reserves, compares and records | [`TestTheProofOfASetup`](/home/luna/Ark/backend/internal/app/charges_test.go:118): an unknown field, no body, another content type, a body that is too large, and the right secret with a short password: no event and no count, before and after the setup. A wrong or missing secret: `403`, one event, one count |
| W4 | [provider.go:149](/home/luna/Ark/backend/internal/identity/provider.go:149) settles the attempt and writes the event in one transaction. [provider.go:169](/home/luna/Ark/backend/internal/identity/provider.go:169) finds only an attempt that is still waiting and has time left. Without one there is no event | [`TestOneEndForEverySignInAtAProvider`](/home/luna/Ark/backend/internal/app/outcomes_test.go:22): the callback runs past the deadline, and the event cannot be written. [`TestARefusalAndACancellationAtOnce`](/home/luna/Ark/backend/internal/app/outcomes_test.go:88) at all three isolation levels. [`TestWhatEndsASignIn`](/home/luna/Ark/backend/internal/app/outcomes_test.go:108). [`TestWhatChangesWhileTheProviderAnswers`](/home/luna/Ark/backend/internal/app/provider_test.go:26), [`TestDeadlinesPassWhileTheProviderIsChanged`](/home/luna/Ark/backend/internal/app/waiting_test.go:73) and [`TestASignInExpiresWhileItWaits`](/home/luna/Ark/backend/internal/app/waiting_test.go:111) now expire what is left, sweep twice and compare every event of the sign-in, whatever its request ID |
| W4, comparison | [endings_test.go:173](/home/luna/Ark/backend/internal/app/endings_test.go:173) and [endings_test.go:26](/home/luna/Ark/backend/internal/app/endings_test.go:26) always compare the whole event, with the target ID | An expiry that loses its target makes [`TestEveryBeginningHasAnEnd`](/home/luna/Ark/backend/internal/app/endings_test.go:98) fail |

### What is different, and why

- **W1. The place comes back when the session begins,** not at the proof of the provider. A person who proves themselves at the provider and then stops at the second step still leaves an `expired` event, so that start stays counted.
- **W1. Connecting a provider to the own account is not counted.** It needs a session with a recent sign-in, so it is not an anonymous start.
- **W1. The price:** somebody behind a shared address can use up its 300 starts, and then nobody can begin a sign-in with a passkey or a provider there until the window ends. Passwords go on. A person without a password has to use another address.
- **W1. What stays without a limit per day:** a sign-in with a right password that stops at the second step, and a registration with a valid invitation for an address that has an account. Both need something secret and are slowed down. [A4](/home/luna/Ark/docs/security/threat-model.md:183) says so.
- **W4. Once the time has passed, the end is `expired`,** whatever the callback found, and only the sweep writes it. Before that the first end wins.
- **W4. Two more refusals end the attempt.** After a wrong passkey alone, and after a registration at a provider that is refused because of the invitation, the address or the connection, the attempt went on and later got a second end. Now the refusal and the end are one transaction. A wrong code or passkey in a second step is an event of its own and does not end the sign-in, as before.
- **A step of a sign-in that has ended, and a setup after the first one,** no longer write events. No proof was checked.

### What ran

In the sandbox `ark-build-8`, on the finished tree. Only this section was added afterwards:

- `maid services-up && maid ci` on PostgreSQL 18.7: exit 0. This includes the race suite, lint with 0 issues and the scans.
- `go test -race -count=1 -timeout 10m ./...` on PostgreSQL 16.16: exit 0. 311 tests and subtests passed, none failed or was skipped, and all 31 named tests are among them.

The contract changed in its descriptions only. CI on GitHub and the tasks of the web app have not run.

## Verification 3

**Changes required · 2026-12-29.** W1–W3 are closed. W4's provider refusal and audit write now commit together at [provider.go:157](/home/luna/Ark/backend/internal/identity/provider.go:157). One Phase 1 audit defect remains in cancellation.

### X1 · Medium · Keep expiry as the result when cancellation arrives late

[A4](/home/luna/Ark/docs/security/threat-model.md:181) assigns an unfinished sign-in the result `expired` at its deadline, with the starting request ID and address. [endings.go:77](/home/luna/Ark/backend/internal/identity/endings.go:77) deletes by token alone. [endings.go:42](/home/luna/Ark/backend/internal/identity/endings.go:42) keeps the cancellation request's identity. The sweep at [endings.go:83](/home/luna/Ark/backend/internal/identity/endings.go:83) then has no row to process.

I reproduced this on the running server with standalone passkey challenges, their cookies and valid CSRF tokens. I shortened the deadlines in PostgreSQL. Both cancellations returned the expected 204.

| Timing of `DELETE /api/v1/auth/attempt` | Audit history after two restarts |
| --- | --- |
| After expiry, before cleanup | One `session.start / cancelled` under the DELETE request ID and address `192.0.2.63`. No event under the start from `127.0.0.1` |
| Sent while live, confirmed waiting on a row lock before expiry, processed after expiry | One `cancelled` under the DELETE request ID. No event under the start |
| No DELETE on an expired control | One `expired` under the start request ID |

The error affects the permanent reason and attribution. Neither cancellation issued a session or caused a second event.

**Fix and regression test.** Lock the matching attempt, then check the deadline against `clock_timestamp()` while holding the lock. Cancel only a live attempt. Leave expired attempts for cleanup and preserve the idempotent 204. [outcomes_test.go:99](/home/luna/Ark/backend/internal/app/outcomes_test.go:99) moves the deadline after both requests finish, so it misses both cases. Add them alongside the live cancellation control. Sweep twice and check both request IDs, reason, target and original address as in [endings_test.go:163](/home/luna/Ark/backend/internal/app/endings_test.go:163).

### Independent checks

- **W1.** With 299 passkey starts charged, the next start succeeded. The following start returned 429 with `Retry-After` and no event. Cancelling at the cap preserved the limit. A password still reached the second step.
- **W2 and W3.** Registration after cancellation (409), paused TOTP (429), malformed setup JSON (400) and the wrong media type (415) each added zero charges and zero events. A recovery code at 99 charges opened a session. A wrong setup secret produced 403, one charge and one `setup_refused` event.
- **W4.** Provider refusal rollback, the delayed callback and simultaneous cancellation tests passed. The expiry test now compares the whole target.
- **Runs.** The first backend run stopped with exit 143. The full rerun of `go test -race -count=1 -json -timeout 10m ./backend/...` on Go 1.26.12 and PostgreSQL 18.7 passed **309 tests and subtests, including all 31 named cases**, with no failures or skips. Separate Repeatable Read and Serializable runs of `last-owner` and `authority-lost-while-waiting` each passed all six isolation cases. The live checks used a fresh database with separate migration and application roles in `ark-review-8`. The comment scan and tracked whitespace check were clean. I excluded the dashboard and did not repeat PostgreSQL 16, CI or mutation testing.

## Author response 4

2026-12-29. X1 is accepted and fixed in the working tree. The line numbers in "Verification 3" are from before this change. The last part of this section, "The same gap in the changes", came later on the same day; the links here follow the code after it.

| Finding | Where it is fixed | Tests that fail without it |
| --- | --- | --- |
| X1 | [endings.go:17](/home/luna/Ark/backend/internal/identity/endings.go:17) locks the attempt, with the statement that finishing a sign-in already uses at [attempts.go:119](/home/luna/Ark/backend/internal/identity/attempts.go:119). A second statement then ends it, only while its own time and that of its session are not over by `clock_timestamp()`. An expired one stays for the sweep. The answer is `204` and the cookie is dropped in every case | [`TestTheDeadlineOfASignIn`](/home/luna/Ark/backend/internal/app/outcomes_test.go:133), at first `TestACancellationAndTheDeadline`: all five kinds of sign-in, and a connection whose session ends. Each is cancelled [in time](/home/luna/Ark/backend/internal/app/outcomes_test.go:211), [after the deadline](/home/luna/Ark/backend/internal/app/outcomes_test.go:212) and [while it waits for the row across the deadline](/home/luna/Ark/backend/internal/app/outcomes_test.go:216). The last case checks that the request waits before the deadline. The cancellation comes from another address than the start. After two sweeps the test compares request ID, address, action, reason and target of every end under both request IDs |

I changed the fix in six ways and ran this test each time: the old condition, no lock first, no deadline of the attempt, none of the session, the time at the start of the transaction, and nothing is cancelled. Every one makes it fail. Without the lock first, only the case that waits fails, so both statements are needed.

### Found on the way

A change that ends sign-ins had the same gap. When the password or the provider was changed, or the person signed out, between the deadline and the sweep, the expired attempt was deleted with the others, and no `expired` was written. The lead decided that this is to be closed too. See "The same gap in the changes" below.

### What ran for X1

In the sandbox `ark-build-8`, on the tree of that time:

- `maid services-up && maid ci` on PostgreSQL 18.7: exit 0. This includes the race suite, lint with 0 issues and the scans.
- `go test -race -count=1 -timeout 10m ./...` on PostgreSQL 16.16: exit 0. 318 tests and subtests passed, none failed or was skipped, and all 31 named tests are among them.

The contract changed in one description only.

### The same gap in the changes

**The rule.** A4 now says it in two sentences: [every sign-in that has begun ends exactly once, and exactly one event says how](/home/luna/Ark/docs/security/threat-model.md:181), and [one whose time has passed always ends as `expired`](/home/luna/Ark/docs/security/threat-model.md:182). For a sign-in that a change ends in time, that event is the one of the change, as before.

**The fix.** Everything that ends attempts without a result of their own goes through [one function](/home/luna/Ark/backend/internal/identity/endings/endings.go:56). It deletes the rows and reads in the same statement, after it has their locks, whether each was still live. For one that was not, it writes `expired` with the request ID and the address of the start, and with nobody as the actor. [A second function](/home/luna/Ark/backend/internal/identity/endings/endings.go:82) does this for the attempts of a session before it deletes the session, so the foreign key has nothing left to delete. Both moved to a package of their own because three packages need them.

| Change | Where |
| --- | --- |
| New password, and ending the other sessions | [account.go:106](/home/luna/Ark/backend/internal/identity/account/account.go:106) |
| Provider changed, turned off or deleted | [providers.go:304](/home/luna/Ark/backend/internal/identity/providers/providers.go:304) |
| Sign-out, and ending one session | [sessions.go:140](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:140) |
| New sign-in that replaces the session of the browser | [sessions.go:58](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:58), [provider.go:216](/home/luna/Ark/backend/internal/identity/provider.go:216) |

The last row was not in the request. It deletes attempts in the same way, and "always" would be wrong without it.

**Results that arrive at the deadline.** They could break the same sentence, so I closed these too:

- A refusal by the provider, and the step to register, now lock the attempt before they check its time: [provider.go:161](/home/luna/Ark/backend/internal/identity/provider.go:161), [provider.go:256](/home/luna/Ark/backend/internal/identity/provider.go:256).
- The time of the session counts wherever the time of the attempt does: [attempts.go:70](/home/luna/Ark/backend/internal/identity/attempts.go:70), and at the end of a sign-in at a provider, [provider.go:226](/home/luna/Ark/backend/internal/identity/provider.go:226).
- A wrong passkey that waited across the deadline no longer ends the attempt as `passkey_refused`: [secondstep.go:185](/home/luna/Ark/backend/internal/identity/secondstep.go:185). Its guess stays counted.

**The tests.** [`TestTheDeadlineOfASignIn`](/home/luna/Ark/backend/internal/app/outcomes_test.go:133) has 15 cases now: the six cancellations, and nine changes, among them the three that were asked for. Each runs in time, after the deadline and waiting across it, and is compared as described above. In time, a change must write no second event. [`TestAResultThatWaitsAcrossTheDeadline`](/home/luna/Ark/backend/internal/app/outcomes_test.go:235) has the four results: a stranger, an invited person, a browser whose session ends, and a wrong passkey.

I changed the code in 22 ways and ran these tests each time. 19 make them fail. One of these, a second event for a sign-in that a change ends in time, went unnoticed at first; [the comparison](/home/luna/Ark/backend/internal/app/outcomes_test.go:111) now sees it. The other three are in the cancellation: without the lock first, without its own check of the time, and without both. They change nothing that can be seen, because the shared function already decides under the lock. I kept both, as "Verification 3" asks for them. So the sentence above, that both statements are needed, was true for X1 alone and no longer is.

**What behaves differently:**

- A sign-in at a provider, begun in a browser whose session ends meanwhile, no longer signs in. It ends as `expired`, and `GET /api/v1/auth/attempt` shows `none`. [One case](/home/luna/Ark/backend/internal/app/waiting_test.go:78) of an earlier test expected `signed_out` for a connection and now expects `expired`. `signed_out` stays for a sign-in that is older than an hour.
- A wrong passkey that arrives in time but is checked after the deadline gets `409 sign_in_stopped`, not `401 passkey_refused`.

### What ran for this part

In the sandbox `ark-build-8`, on the finished tree. Only this review file was changed afterwards:

- `maid services-up && maid ci` on PostgreSQL 18.7: exit 0. This includes the race suite, lint and the scans.
- `go test -race -count=1 -timeout 10m ./...` on PostgreSQL 16.16: exit 0. 332 tests and subtests passed, none failed or was skipped, and all 31 named tests are among them.

The contract did not change in this part. CI on GitHub and the tasks of the web app have not run.

## Verification 4 (Fable)

**Approved · 2026-12-29.** X1 is closed, and so is the same gap in the changes. No blocker is left for the backend of #8. Three points below are not blocking.

Claude Fable 5.2 wrote this section. GPT-6.3 Astra, who wrote the review and the first three verifications, was not available for this step. I checked "Author response 4" on the uncommitted tree at `d61a422`. The newest backend file is from 20:15 local time and my first run began at 20:31, so every run below saw the same code. The dashboard in `web/` is not part of this.

### X1 and the gap, from the code

- **Cancellation.** [endings.go:17](/home/luna/Ark/backend/internal/identity/endings.go:17) locks the attempt. [endings.go:20](/home/luna/Ark/backend/internal/identity/endings.go:20) then ends it only while [`Live`](/home/luna/Ark/backend/internal/identity/endings/endings.go:22) holds, which is the earlier of its own time and that of its session against `clock_timestamp()`. A late one stays for the sweep.
- **The shared function.** [endings.go:58](/home/luna/Ark/backend/internal/identity/endings/endings.go:58) deletes and returns `live` in one statement. `RETURNING` is computed after the row lock, so a request that waited across the deadline reads the time after the wait. [endings.go:45](/home/luna/Ark/backend/internal/identity/endings/endings.go:45) turns every end that is not live into `expired` with the stored request ID and address and an empty principal. [endings.go:72](/home/luna/Ark/backend/internal/identity/endings/endings.go:72) writes nothing for a live attempt that a change ends.
- **Every path.** Outside this function only two statements remove attempts: [attempts.go:133](/home/luna/Ark/backend/internal/identity/attempts.go:133), after the attempt was read as live under its lock and with a time check at the end of the transaction, and the foreign keys. The keys find nothing: [endings.go:83](/home/luna/Ark/backend/internal/identity/endings/endings.go:83) ends the attempts of a session before the session, a provider is deleted only after [providers.go:266](/home/luna/Ark/backend/internal/identity/providers/providers.go:266) under its row lock, and Phase 1 deletes no account. Sessions are deleted only by `endings.Sessions` and by the sweep, and the sweep skips sessions that still have attempts.
- **Results at the deadline.** [provider.go:161](/home/luna/Ark/backend/internal/identity/provider.go:161) and [provider.go:256](/home/luna/Ark/backend/internal/identity/provider.go:256) lock before they check the time. [provider.go:226](/home/luna/Ark/backend/internal/identity/provider.go:226), [secondstep.go:60](/home/luna/Ark/backend/internal/identity/secondstep.go:60), [secondstep.go:168](/home/luna/Ark/backend/internal/identity/secondstep.go:168) and [secondstep.go:185](/home/luna/Ark/backend/internal/identity/secondstep.go:185) check it again as the last step, and a refusal rolls the result back.
- **A4.** [Line 181](/home/luna/Ark/docs/security/threat-model.md:181) and [line 182](/home/luna/Ark/docs/security/threat-model.md:182) match this code. One clause of line 182 is not exact for one flow, see N1.

### X1 on a running server

I built `ark-server`, migrated a fresh database with separate owner and application roles and repeated the three cases of "Verification 3" with standalone passkey challenges, plus a cancellation in time. Each start came from its own address, every `DELETE /api/v1/auth/attempt` from `192.0.2.63` with the cookie and a valid CSRF token. I shortened the deadlines in PostgreSQL and restarted the server twice.

| Case | `DELETE` | Audit history after two restarts |
| --- | --- | --- |
| After the deadline, before the sweep | 204, cookie dropped | One `session.start / expired` under the request ID of the start, address `198.51.100.11`, actor unknown. Nothing under the `DELETE` |
| Sent in time, waiting for the row lock across the deadline. While it waited, PostgreSQL showed one lock that was not granted and the attempt was still live | 204, cookie dropped | One `expired` under the start, address `198.51.100.12`. Nothing under the `DELETE` |
| No `DELETE` | none | One `expired` under the start, address `198.51.100.13` |
| Cancelled in time | 204, cookie dropped | One `cancelled` under the `DELETE`, address `192.0.2.63`. Nothing under the start |

Four events in all. Three attempts were left before the restarts and none after.

### Do the tests fail without the fix

I changed the code in the sandbox copy only, one change at a time, and ran the five tests of [outcomes_test.go](/home/luna/Ark/backend/internal/app/outcomes_test.go) each time. 20 of 21 changes make them fail. The counts include the parent tests.

| Change | Result |
| --- | --- |
| Nothing | Pass |
| Cancellation without the lock first and without its own time check | Pass. The author said so: the shared function decides under the lock |
| X1 as before the fix: delete by token, keep `cancelled` for a late one | Fails in all six cancellations |
| The shared function counts every attempt as live | 23 fail |
| `Live` without the time of the session | Fails in both connections of an ended session and in the sign-in whose session ends |
| `Live` by `now()` | 19 fail |
| `expired` under the request ID of the change | 17 fail |
| `expired` with the address of the change | 16 fail |
| A change in time writes a second event | 10 fail |
| Plain `DELETE` in place of the shared function, one call at a time: [account.go:106](/home/luna/Ark/backend/internal/identity/account/account.go:106), [account.go:109](/home/luna/Ark/backend/internal/identity/account/account.go:109), [providers.go:304](/home/luna/Ark/backend/internal/identity/providers/providers.go:304), [providers.go:307](/home/luna/Ark/backend/internal/identity/providers/providers.go:307), [sessions.go:58](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:58), [sessions.go:140](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:140), [provider.go:216](/home/luna/Ark/backend/internal/identity/provider.go:216) | Each fails in the case of its own change, "after the deadline", with no event where `expired` is wanted |
| No lock before the time check of a refusal by the provider | "a stranger" ends as `not_connected` |
| No lock before the time check of the step to register | "an invited person" is at `register` |
| No time check at the end of a sign-in at a provider | "a sign-in in a browser whose session ends" signs in |
| No time check before a wrong passkey ends the attempt | "a wrong passkey" gets `401 passkey_refused` |
| Reading an attempt without the time of the session | "a sign-in in a browser whose session ends" signs in |
| The sweep without the time of the session | "a connection of an ended session that is cancelled" leaves no event |

No test failed that the change did not concern, in 22 runs.

### What ran

All in the boat sandbox `ark-review-8`, through `ARK_BOAT_BOX=ark-review-8 scripts/boat.sh '<command>'`, with Go 1.26.12 and PostgreSQL 18.7. The sandbox is deleted.

- `maid services-up`, then `ARK_TEST_DATABASE_URL='postgres://ark:ark@127.0.0.1:55432/ark?sslmode=disable' go test -race -count=1 -json -timeout 10m ./backend/...`: exit 0. **330 tests and subtests passed, none failed or was skipped.** All 31 names of [the #8 rows](/home/luna/Ark/docs/security/threat-model.md:578) are among them.
- The same URL with `&default_transaction_isolation=repeatable%20read`, then with `serializable`, and `go test -race -count=1 -timeout 8m -v -run 'TestA3/(last-owner|authority-lost-while-waiting)' ./backend/internal/app/`: both `ok`, six cases each. This is the reproduction of finding 1.
- For each change above: `go test -count=1 -timeout 8m -run 'TestOneEndForEverySignInAtAProvider|TestARefusalAndACancellationAtOnce|TestTheDeadlineOfASignIn|TestAResultThatWaitsAcrossTheDeadline|TestWhatEndsASignIn' ./backend/internal/app/`, without the race detector.
- `maid format-check`, `maid tidy-check`, `maid vet`, `maid lint`: exit 0 each.
- The comment scan of `backend/internal/identity` and of the three test files of the endings, and `git diff --check` on the tracked backend and contract: clean.

I did not run PostgreSQL 16, the scans and the image of `maid ci`, or CI on GitHub. I did not repeat the reproductions of W2 and W3 by hand. Their tests, `TestOnlyAWrongProofIsCounted` and `TestTheProofOfASetup`, are in the full run.

### Not blocking

- **N1 · After a provider, the `expired` of a second step names the way back.** [secondstep.go:27](/home/luna/Ark/backend/internal/identity/secondstep.go:27) stores the attempt for the second step with the request ID of the request that is running, and after a provider that is the return from it. I ran this in the sandbox with a temporary test: a signed-in browser, an account with an authenticator app, a sign-in at the provider. After the deadline the only event was `session.start / expired` under the request ID of the return. No event names the start. Line 182 says "the request that began the sign-in". Either hand the request ID and the address of the first attempt on to the second, or let A4 say that it is the request that began the step that expired. There is still exactly one `expired`, and both requests come from the same browser.
- **N2 · The earlier session of the browser ends at the return, before the second step.** In the same run, the session was gone after the return and no event had been written. [provider.go:216](/home/luna/Ark/backend/internal/identity/provider.go:216) ends it, and with a second step the transaction writes none. When the person gives up, the log has only the `expired` of N1, and nothing says that the earlier session ended. Other live sign-ins of that session end there too, without an event in the same transaction as line 181 has it. [sessions.go:58](/home/luna/Ark/backend/internal/identity/sessions/sessions.go:58) already ends the session of the cookie when the new one begins, so line 216 could wait for that. It fails closed, and only the person in that browser can cause it. I did not check whether this is older than this round.
- **N3 · Two statements in `endings.Sessions`.** From the code only, not reproduced. An attempt that is stored for one of these sessions between [line 83](/home/luna/Ark/backend/internal/identity/endings/endings.go:83) and [line 86](/home/luna/Ark/backend/internal/identity/endings/endings.go:86) is removed by the foreign key without an event. The start at a provider holds no lock that prevents it. Such an attempt is new, so the change ends it in time, as line 181 allows. It is a late one only when the time of the session passes between [provider.go:61](/home/luna/Ark/backend/internal/identity/provider.go:61) and the insert, in the same instant. `SELECT … FOR UPDATE` on these sessions first would close it.

## Author response 5

2026-12-30. N2 and N3 are closed with #22, in the working tree. Fable checked both and confirmed them closed in [fable-review-22.md](fable-review-22.md). N1 was closed before, by the last sentence of the rule in A4.

| Finding | Where it is fixed | Tests that fail without it |
| --- | --- | --- |
| N2 | The return from a provider ends no session any more. It hands the earlier one to `sessions.Begin`, which ends it in the transaction that writes `session.start`. With a second step it stays until that step is done | `TestTheEarlierSessionOfABrowserEndsWithTheNextSignIn` |
| N3 | `endings.Sessions` locks the sessions first, then ends their attempts, then deletes exactly the locked ones | `TestALateSignInIsStoredWhileItsSessionEnds` |

Both tests run under every isolation level. The sweep of ended sessions now uses the same function, because it could lose an attempt in the same way. No test fails without that change: the attempt would have to be stored between the snapshot of one statement and its row lock.
