# Ark agent instructions

Ark is a free, self-hostable backup, disaster recovery and infrastructure protection platform. Tagline: Preserve what matters.

Owner: LunarLabs LLC. Canonical remote: `github.com/LunarLabsLLC/Ark`. Brand family: LunarLabs (`~/Projects/lunarlabs-site`), sibling of Parcel, Halo, Astra, Aether and Obsidian. Ark is not a Scala Studios product.

The full product brief is `docs/product/brief.md`. Read it before planning any work. Recovery reliability outranks feature count; never trade backup integrity for speed.

License: LunarLabs Open Source License (LOSL) 1.0, in `LICENSE`, as in every sibling product. Do not change its text.

## Precedence

1. Existing code and this file
2. `docs/design/DESIGN.md` for all UI work
3. `docs/adr/` accepted decisions
4. `docs/architecture/`, `docs/security/threat-model.md`
5. `docs/product/brief.md`

## Layout

`web/` dashboard, `backend/` control plane, `agent/` backup agent, `worker/` backup and restore workers, `cli/` the `ark` CLI, `integrations/` platform integrations, `sdk/`, `packages/` shared contracts, tokens, brand and UI kit, `deploy/` Compose, Kubernetes and Helm, `docs/` published documentation, `tests/` integration, security and recovery tests. The stack is fixed by `docs/adr/0001-stack.md`; nothing outside it without a new ADR.

Parcel (`~/Projects/Parcel`, `github.com/LunarLabsLLC/Parcel`) is the reference implementation for this family: Go control plane, React + Vite web app, auth, roles, service accounts, audit, storage drivers. Read and adapt its patterns before inventing new ones.

## Model working group

| Area | Model | Effort |
| --- | --- | --- |
| Creative direction, branding, visual identity, information architecture, interaction design | Claude Fable 5.2 | xhigh |
| Design exploration, high-fidelity frontend, responsive layouts, animation, visual QA | GPT-6.3 Astra (Codex) | xhigh |
| Technical feasibility, frontend architecture, security-sensitive workflows, performance, design reviews | Claude Opus 5.6 | xhigh |
| Architecture, backend, storage integrations, security, orchestration, recovery, infrastructure, tests, CI/CD | Claude Opus 5.6 | xhigh |
| Technical docs, architecture, API references, deployment guides | Claude Sonnet 5.6 | high |
| Routine docs, changelogs, release notes | Claude Haiku 5.5 | medium |

Fable, Astra and Opus own product design together: each critiques the others and reviews screenshots of the running app at desktop, tablet and phone widths, light and dark. Collaboration runs through T3 delegates (`delegate_task`). A review counts only when it ran and its output is in `docs/design/reviews/`. Never claim a model took part if it was not invoked.

## Engineering rules

- No code comments. Names carry meaning.
- Reuse before writing: search this tree, then Parcel, for an existing helper, component or type.
- Group files into topical subpackages; no flat piles.
- Never build, compile or run tests on the workstation. Use `scripts/boat.sh '<command>'` from the repository, for example `scripts/boat.sh 'maid services-up && maid ci'`. It pushes only the files git tracks or does not ignore into the boat sandbox `ark-build` (`ARK_BOAT_BOX=ark-web` for web work), which is created with `--no-env` and installs the same tool versions as CI. Never run `boat push` or any sandbox sync on another directory, and never use instabox for Ark. Run `boat delete --yes <id>` when the work is done. Never touch another project's sandbox.
- Rely on mature backup engines (restic, kopia, PBS client tooling, database-native tools). No custom cryptography, no custom backup format without an ADR that justifies it.
- Never manipulate PBS datastore chunks or indexes directly. Never modify PBS-managed S3 objects with Ark retention jobs.
- Never copy live database files as a backup. Use database-native mechanisms.
- Default to restoring as a new guest or to an alternate location. Destructive restores and deletions require explicit confirmation and the matching permission.
- Integrations connect read-only by default; write access needs explicit privileged authorization.
- The agent is never a remote shell. Hooks are privileged, authorized and audited.
- Never log or return credentials, encryption keys or backup contents.
- Every interface action must reach real backend functionality. No placeholder buttons, fabricated stats or invented test results.
- Every screen ships loading, empty, error, partial-success and permission-denied states.
- Backup created, integrity verified and restore tested are three distinct states. Never show an untested or failed recovery as verified.
- Icons: Iconsax through the Iconsax MCP. The open-source fallback is decided in `docs/design/icons.md`.

## Feature readiness

`docs/readiness.md` is the source of truth: implemented, tested, security-reviewed, production-ready. Never mark a column without evidence. Never describe unsupported restoration as production-ready.

## Project management

Plane workspace `scala-suite` at `plane.scala.gg`, project `ARK`, is the source of truth for roadmap, modules, cycles and release readiness. GitHub Issues on `LunarLabsLLC/Ark` track actionable engineering work. Each substantial issue links its Plane work item and the reverse. Workflow per task: review both systems, mark in progress, implement and test, record decisions, link evidence, submit for review, update both. Sensitive vulnerability details never go into public issues. No microtask floods, no duplicates.

The Plane token lives in the maintainer's local environment file as `PLANE_SCALA_TOKEN`. Never print it.

## Commits and boundaries

- Conventional Commits 1.0.0, header at most 72 characters. Branches `feat/`, `fix/`, `security/`, `refactor/`, `docs/`, `chore/`, `release/`.
- Commit only when asked. No AI attribution or co-author trailers.
- Ask before irreversible architecture changes, weakening security controls, destructive operations, final licensing, paid services and production deploys.
- Never push, publish, tag or release without explicit authorization.
