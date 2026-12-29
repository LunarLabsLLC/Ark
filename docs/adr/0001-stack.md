# ADR 0001: Technology stack

- Status: accepted by the owner on 2026-12-29
- Date: 2026-12-29
- Issue: #1

## Context

Ark plans backups, starts them on many machines, watches them, and restores. The heavy work, such as reading files, encrypting and uploading, is done by an engine process ([ADR 0002](0002-backup-engines.md)). Ark's own code is a control plane with permissions and audit, an agent that must survive on machines nobody looks at, and many calls to other products.

Parcel solves the same problems for accounts, organizations, roles, service accounts, audit, sealed secrets, blocked internal addresses and configuration, in Go. Its [stack](https://github.com/LunarLabsLLC/Parcel/blob/main/docs/adr/0001-stack.md) is the default here. This record names what is the same, what is added and why the agent is not written in Rust.

## Decision

| Part | Choice | Compared with Parcel |
| --- | --- | --- |
| Control plane | Go, one binary `ark-server` | Same |
| Agent | Go, one static binary `ark-agent` | New |
| Worker | Go, inside `ark-server` or as its own binary `ark-worker` | New |
| Command line | Go, one binary `ark` | Same |
| Backup engine | restic, a separate program in a pinned version beside `ark-server`, `ark-worker` and `ark-agent` | New |
| Web app | React, Vite, TypeScript, React Aria Components, built to static files inside `ark-server` | Same |
| Routes, server data and tables in the web app | TanStack Router, TanStack Query and TanStack Table | Router and Query same, Table is new |
| JavaScript tooling | Bun, Biome, the official TypeScript 7 compiler | Same |
| Metadata, job queue | PostgreSQL 16 or newer | Same, the queue is new |
| Shared limits | Valkey, optional; in-process on a single node | Same |
| API contract | OpenAPI 3.1 in `packages/contracts/openapi.yaml`, a second file for agents | Same |
| Tasks | Maid | Same |

All Go code lives in one module. `backend/internal` holds the control plane, and Go refuses to compile an import of it from `agent/`, `worker/` or `cli/`. So an agent can never contain code that knows the database.

### What is one binary, and what is not

A small installation from the system package runs **one Ark process, PostgreSQL and a disk**. With Compose it is **two Ark containers:** the worker gets its own with a restricted profile, as [decided in ADR 0002](0002-backup-engines.md#open-conflicts), and only after this profile has passed its tests. Until then the worker is offered only as a system package, on systems where its isolation test passes. **The same condition holds for a distributed installation with Compose or Helm:** no container of a worker is offered before its profile, its proxy and the real job have passed [together](../security/threat-model.md#g4-programs-that-ark-starts) on that platform. Phase 1 has no worker of this kind. restic is a second file in the same package or container image. Ark starts it for each job and it ends with the job. It cannot be compiled in: all of restic's code except its main program is in Go `internal` packages, which other modules cannot import.

### No separate queue

Jobs wait in PostgreSQL and are taken with `FOR UPDATE SKIP LOCKED`. The order, its permission check and its audit event are then one transaction. A message broker would be one more service for every self-hoster and would split that transaction. Look at this again when a measurement shows that the queue limits throughput.

### TanStack in the web app

The [feasibility review of the design](../design/reviews/opus-design-feasibility-review-1.md) asked for this to be written down.

- **Router and Query** are what Parcel's web app already uses. Search parameters are typed and hold filters, sorting and pages, so a view can be shared as a link.
- **Table** describes columns, sorting and visible columns. It draws nothing.
- **React Aria stays the owner of behaviour:** focus, keyboard, selection, screen readers, and the virtualization of long lists. TanStack Table never sets focus or selection by itself, and TanStack Virtual is not used, so no list has two owners.
- Large lists are sorted, filtered and paged by the API. The browser never loads all recovery points to sort them.

### Workers and agents from outside

A worker or an agent gets a job only when the control plane has checked who it is: organization or allowed shared pool, zone, ability, and for an agent the machine itself ([threat model](../security/threat-model.md#2-compromised-backup-servers)). This holds also for the worker inside `ark-server`.

## The agent: Go or Rust

| | Go | Rust |
| --- | --- | --- |
| Shared code with the server | Contract types, restic wrapper, policy and schedule logic, tests | None, or a second copy of each |
| Memory of the agent itself | Higher, with a garbage collector | Lower |
| Memory during a backup | Decided by restic: 307 to 336 MiB in the [spike](spikes/0002-engine-spike.md#1-time-memory-and-size), for 1 GB in 15,577 files. Larger machines are measured in Phase 2 | The same with restic |
| One static binary for each platform | Yes, without cgo | Yes, with musl |
| Memory safety | Yes | Yes |
| Engine as a library | None. restic has no public Go packages | `rustic_core` reads restic repositories. Its README says "early development stage" and that the API can change |
| Review and builds | One language, one toolchain, one set of checks | Two |

**The agent is written in Go.** It waits for orders, starts restic, reads its JSON output and reports. Rust would save memory while the agent is idle and nothing where the work happens. It would cost a second implementation of the code that decides what an agent may do, and that is the code that must not differ between two copies.

Look at this again if one of these becomes true:

- `rustic_core` has a stable release, and an own spike shows that it keeps metadata and locks as well as restic.
- The idle agent uses more memory than small machines can give. The budget is 40 MiB of resident memory, to be measured in Phase 2.
- An integration needs parsers for hostile binary formats inside the agent. Such code runs in a separate process in any case, so its language is its own decision.

## Rejected

| Option | Reason |
| --- | --- |
| Rust for everything | Parcel's code for identity, permissions, audit and storage would be written again |
| Separate services for scheduler, API and workers | Turns one transaction into several, and a small installation into many processes |
| SQLite for small installations | Two dialects to keep correct, as in Parcel. The queue and tenant isolation also use row locks and partial indexes |
| A plugin system for integrations | Integrations need review and tested versions. They are packages in this repository |
| gRPC for agents | See [agent protocol](../architecture/overview.md#why-this-protocol) |

## Consequences

- Code is taken over from Parcel by copying and adapting, not as a shared module. A fix for a security problem in one product must be checked in the other. A shared module is worth its cost when the third product needs the same code.
- Ark must follow restic releases, and a new version goes through the recovery tests before it is shipped.
- Every package contains the license texts of restic and of the Go modules it includes.
- The stack is fixed. Anything outside the table needs a new ADR.
