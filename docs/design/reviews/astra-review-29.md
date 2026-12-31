# Astra review of #29 (PR #45), machine enrollment

Reviewer: GPT-6.3 Astra, who did not write the code. Head reviewed: `90ea5b9`. Date: 2026-12-31.

**Verdict: merge after fixes. Keep G3 closed.** This is a functional review. It is not the independent security sign-off that G3 needs.

## Required before merge

1. **High: the full-disk drill accepts incorrect results.** `tests/agent/machine.sh:44`, `:155`
   - Reproduced in Boat: the assertion passed for an unconfirmed order, an already confirmed order and a missing order. All three produced an empty string.
   - Fix: require exactly one matching order with `confirmed_at`, `outcome` and `ended_at` all null. Check completion after space returns.

2. **Medium: certificate expiry contradicts the operator guide.** `agent/internal/daemon/daemon.go:140-149`
   - The daemon records `Expired` but keeps retrying. `docs/operations/agents.md:110` promises exit code 78.
   - Fix: include expiry in the terminal states and test it.

3. **Medium: local queue status omits the byte limit.** `agent/internal/daemon/status.go:76`
   - The CLI can report room while the daemon reports `queue_full` at 16 MiB with fewer than 1,000 files.
   - Fix: share the capacity calculation with the queue and test both limits.

4. **Medium: project deletion has an outdated contract.** `packages/contracts/openapi.yaml:1388`, `backend/internal/access/projects.go:153`
   - The contract still says nothing else belongs to a project, while the code adds `409 project_has_machines` with no regression test.
   - Fix: document the conflict and test created, revoked and empty projects through HTTP.

## Verification

| Check | Result |
| --- | --- |
| PostgreSQL 16.16 and 18.7 upgrade from migration 0007 | Passed |
| Existing audit record preserved | Passed |
| Created and revoked machines prevent project deletion | Passed on both |
| Queue and inventory Go tests | 6 passed |
| Full-disk assertion with three fixtures | False positive reproduced |

Read: all four committed distribution reports contain 58 matching rows each. Peak resident memory was 10.6 to 10.9 MiB. D7 and D8 are reflected in the documentation and packaging. All six commits follow Conventional Commits, use the required identity and contain no AI attribution. Not rerun: the full race suite and the hour-long drill.
