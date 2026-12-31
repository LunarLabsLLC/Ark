# Fable review of #29 (PR #45), machine enrollment, security

Reviewer: Claude Fable 5.2, who did not write the code. Head reviewed: `e3545ec`. Date: 2026-12-31.

**Verdict: merge after fixes. G3 stays closed.** No High finding. The token, the fingerprint step, the pin, the copy detection, revocation and the tenant boundary held against every planted fault. Four items block the merge: two ways to lose or block reports, one G3 test that fails at random, and three claims with no test behind them. With those fixed this is the security sign-off for the code of #29. Opening G3 also needs the five follow items closed.

## Must fix before merge

1. **Medium: a report that Ark refuses blocks the queue of the machine for good.** `agent/internal/daemon/daemon.go:289-311`, `agent/internal/inventory/inventory.go:69`, `:77`, `backend/internal/agents/channel/reports.go:68`
   - Ran: own tests on the head, with a mount table as input. A `fuse.` type of 155 characters goes into the report and Ark answers `validation_failed`. 93 mounts with 980 `&` in each path give a body of 552,958 bytes against the limit of 262,144. With a stand-in for Ark that refuses one report: 5 batches refused in 10 s, only `agent.started` arrived, 2 reports kept waiting, local state `connected`.
   - Scenario: a local user without privileges who can mount FUSE chooses the subtype and the path. After the next scan the agent sends the same first batch again and again. Later reports never arrive, the heartbeat in the batch is refused with it, and the scan stays open, so new scans get `scan_running`. Only root on the machine ends it by deleting the file.
   - Fix: limit the type to 100 characters in the agent and measure the encoded size instead of `200 + 2*len(path)`. When Ark answers 413 or 422, replace the first report with `order.failed` and the reason `report_refused`, count it as lost and go on. Add both cases as tests.

2. **Medium: report numbers are used twice after a failed save, and the new reports are dropped without a count.** `agent/internal/queue/queue.go:251-264`, `backend/internal/agents/channel/reports.go:117`
   - Ran: own test. `Received(3)` with `queue.json` not writable returns no error and deletes the three files. After a restart the next report gets number 1. Ark has counted 3, skips it and answers `last_report = 3`, and the agent then forgets the report. Zero reports left, `lost_reports` unchanged.
   - Scenario: the disk is full while Ark confirms reports, then the agent restarts. Every report up to the old count is lost silently, against "each report arrives once".
   - Fix: return the error of `save` and keep the files until the state is stored. Never number below the count of Ark: when Ark answers a higher `last_report` than the agent knows, continue from that number instead of `min` at line 254.

3. **Medium: `TestG3/agent-lost-answers` fails at random under load.** `backend/internal/httpapi/agentlink/agentlink_test.go:217-222`
   - Ran: the full `go test -race ./...` of the head failed on this test. Repeated alone: 0 of 30. With six busy loops on 4 vCPUs: 2 of 30, and 1 of 6 runs of the whole `TestG3`, always this test. The log of Ark for the failing request says `wait for an order: canceled` after 198 ms.
   - Cause, checked in the Go 1.27.5 source: at the 200 ms limit the client sends the TLS close message and only then closes the socket (`crypto/tls/conn.go`, `Close`). Ark answers 499 in between, and `net/http` hands out an answer that races the close (`transport.go:2774`). The test accepts only `no_answer`.
   - Fix: count `client_closed_request` as a lost answer too. No effect on the product: by reading, the agent treats 499 as a failed request and sends the same pair again.

4. **Medium: three claims have no test that fails when they break.** `agent/cmd/ark-agent/uses_test.go:11`, `docs/security/threat-model.md:1859`, `agent/internal/daemon/daemon.go:163`
   - Ran: planted faults. A `net.Dial` to another address in the agent: `TestThreat17` passes. Listening through `unix.Socket`, `Bind`, `Listen`: passes. The queue check at `daemon.go:163` removed: every agent test passes, because the folder without room in `TestADiskWithoutRoomTakesNoOrder` also stops the order from being stored.
   - Scenario: the row `agent-order-list` says the agent "opens no connection except the one to Ark". A later change can add one and stay green.
   - Fix: add `golang.org/x/sys/unix.(Socket|Bind|Listen|Connect)` to the list, and reword the row to what a symbol test can prove, naming `SocketBindDeny=any` and the listener rows of the drill for the rest. Add a daemon test with 1000 waiting reports and room on disk that expects no orders request.

## Can follow, before G3 opens

1. **Medium: setting the database of Ark back stops every machine that has moved since.** `backend/internal/agents/channel/channel.go:209-213`, `docs/operations/agents.md:108`, `:114`
   - Ran: own test, database set back two moves. The only holder gets 403 `machine_stopped`, state `stopped`, one `agent.stop` event. By reading, one move is enough.
   - Scenario: a restore of Ark, or a failover to a copy that is behind. Each machine then needs a new token, root on the machine and a new comparison.
   - Fix: write it into the guide now. Before G3 opens the owner decides the way back, for example an audited operator command that accepts the next value once after a restore.

2. **Low: an expired certificate keeps working on an open connection.** `backend/internal/agents/authority/authority.go:179-185`, `backend/internal/agents/channel/channel.go:193`
   - Ran: own test, 90 days later on the kept connection: report 200, orders 200 with one order. A new connection fails with `tls: expired certificate`.
   - Fix: return `NotAfter` from `Holder` and refuse in `Authenticate` when it has passed.

3. **Low: a machine can make its own row impossible to order.** `backend/internal/agents/channel/orders.go:51-57`, `backend/internal/agents/registry/orders.go:68`
   - Ran: own test. One poll with `after = 9223372036854775807`, then every scan fails with SQLSTATE 22003, also after a new enrollment of the same machine.
   - Fix: refuse `after` above a limit far below the maximum, for example 2^53.

4. **Low: a clock that jumps ahead ends the service until a person starts it.** `agent/internal/daemon/daemon.go:140-148`, `deploy/systemd/agent/ark-agent.service:4`, `:13`
   - Read only. A failed request plus a local clock after `NotAfter` gives exit 78, and the unit does not restart on 78. The unit waits for the network, not for the clock.
   - Fix: `After=time-sync.target`, and keep trying slowly when only the local clock says expired.

5. **Low: the room check writes and syncs 512 KiB two to three times a minute.** `agent/internal/disk/disk.go:57-64`, called from `daemon.go:163` and `:296`
   - Read only. That is 1.4 to 2.1 GiB of writes a day on every machine.
   - Fix: ask the file system with `syscall.Statfs`.

Notes, read only and not reproduced:
- `threat-model.md:1260` says Ark does not work on a request older than ten seconds. The ten seconds are the limit of the authentication step; an idle connection is accepted for two minutes.
- A copy that only sends reports is found after at most two polls of the real machine. This matters when orders carry more than a scan (#31).
- A stall of Ark longer than 30 s with a late request behind two moves can stop a real machine.
- The PR text says 58 rows; the evidence of the head has 61.

## Checked and sound

- Token: single use, 1 h, newer token wins, other machine and other organization refused, two enrollments at once (row lock plus trigger), stored only as a hash.
- No order, report or renewal before the fingerprint is confirmed, in the code and in the constraints of the database. Ark never returns its own value.
- Pin: checked on every connection, no redirect, no proxy, no fallback. An agent certificate does not pass as a server.
- Copy detection in every tested order of events. Revocation ends a waiting request and refuses everything after.
- An order is a number and a kind, one kind, read again from the local policy for each order. The gate is checked before the body. The agent runs without capabilities and binds no port. The 409 `project_has_machines` is accurate. Commits and comments follow the house rules.

## Acceptance criteria

1. Threat model first: yes, with the reservation of finding 4.
2. Four distributions, no open port: read in the evidence (8 files, 0 differences), not run again.
3. Token refused when used twice, late, for another machine or organization, and never shown: holds, four planted faults found.
4. No order without a confirmed fingerprint: holds, three planted faults found.
5. Lost answers go on, a copy stops: holds; the test is finding 3, the restore case is follow item 1.
6. Revoked while waiting: holds, planted fault found.
7. Each report once and in order, a full queue says so: holds in the tested cases; findings 1, 2 and 4 are the gaps.
8. Outside the policy refused and reported: holds, four planted faults found.
9. A new kind fails a test, no command in an order: holds, planted fault found.
10. Nothing about another machine: holds, two planted faults found.
11. Idle below 40 MiB: read in the evidence, not measured again.

## Time of `internal/app`

Same free sandbox with 4 vCPUs, `-race`, PostgreSQL 18.7. Alone: main 297.1 s and 285.9 s, this PR 300.3 s and 300.5 s. In the full suite: main 284.6 s, this PR 302.0 s. The PR adds about 12 s (4 %). The 782 s is 2.6 times these numbers, so that sandbox was slower or busy, and main would have needed about 750 s there. The margin to the 900 s of CI is a problem of the package, not of this PR.

## What ran

All in Boat sandboxes on the head `e3545ec`, PostgreSQL 18.7.

- The agent, `agents` and `agentlink` packages and the G3 gate tests: pass without `-race`.
- `go test -race ./...`: main passes. The head fails once, on finding 3.
- 28 planted faults: 24 found, 3 not found (finding 4), 1 without effect (a token as an argument is still refused without being shown).
- 7 own tests for the findings above. All confirmed.
- The four timing runs and the two full-suite runs.

## Read only

The drill on four distributions and its evidence, lint, the race suite on PostgreSQL 16, the migration alone (every test applies 0008 on PostgreSQL 18; the functional review ran 0007 to 0008 on 16 and 18), follow items 4 and 5 and the notes.
