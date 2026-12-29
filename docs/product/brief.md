# Ark — Open-Source Backup & Disaster Recovery Platform

## 1. Product mission

Build Ark, a production-grade, free and open-source backup, disaster recovery and infrastructure protection platform.

Ark should provide a unified experience for protecting, monitoring, managing, downloading and restoring data across personal systems, enterprise infrastructure, virtualization platforms, Kubernetes clusters, databases and cloud environments.

Take functional inspiration from Veeam, Proxmox Backup Server, Restic, Kopia, Backrest, Velero, BorgBackup and Synology Active Backup.

Ark must not be another basic backup script with a web dashboard. It should become a serious infrastructure product suitable for production environments.

**Product name:** Ark

**Tagline:** Preserve what matters.

**Core principles:**

- Recovery first.
- Secure by default.
- Open-source and self-hostable.
- Infrastructure agnostic.
- Reliable and verifiable backups.
- Simple administration.
- Premium UI/UX.
- No unnecessary vendor lock-in.

Inspect the surrounding workspace to determine the correct organization ownership and existing engineering conventions.

## 2. AI model collaboration

### UI/UX working group

The following models must collaboratively own Ark's product design:

- Astra 6.3 — xhigh
- Opus 5.6 — xhigh
- Fable 5.2 — xhigh

Fable should focus on creative direction, branding, visual identity, information architecture and interaction design.

Astra should focus on design exploration, high-fidelity frontend implementation, responsive layouts, animation and visual quality assurance.

Opus should focus on technical feasibility, frontend architecture, security-sensitive workflows, performance and collaborative design reviews.

All three must work together, critique each other's designs and review actual screenshots of the running application.

### Engineering

Opus owns architecture, backend development, storage integrations, security, backup orchestration, recovery mechanisms, infrastructure, testing and CI/CD.

### Documentation

- Sonnet: Technical documentation, architecture, API references and deployment guides.
- Haiku: Routine documentation, changelogs and release notes.

Persist these requirements in CLAUDE.md and AGENTS.md.

Verify actual model availability. Never claim that a model participated if it was not invoked.

## 3. Branding

Use the existing `/skill:scala-branding` skill to establish Ark's complete visual identity, adapting it to the actual owning organization.

Ark represents preservation, protection, continuity and recovery.

Create an original brand that communicates these qualities without relying on clichés.

Explore concepts involving:

- Protected structures.
- Preservation of information.
- Layered storage.
- Continuity.
- Restoration.
- Resilience.

Avoid generic clouds, shields, cardboard boxes, database cylinders and literal boats as the primary logo concept.

Create:

- Original logo and wordmark.
- Standalone brand mark.
- Light and dark variants.
- Monochrome variants.
- SVG assets.
- Favicon and application icons.
- Typography.
- Brand palette.
- Design tokens.
- Brand guidelines.

Use our licensed Iconsax Premium icons throughout the application.

Verify licensing and redistribution rights for public open-source builds. Provide an open-source fallback icon set if necessary.

## 4. Architecture

Use a modular monorepo.

Suggested structure:

- `web/` — Premium web dashboard.
- `backend/` — API and orchestration control plane.
- `agent/` — Lightweight backup agent.
- `worker/` — Backup and restoration workers.
- `cli/` — Ark command-line interface.
- `integrations/` — Platform-specific integrations.
- `sdk/` — Developer SDKs.
- `packages/` — Shared contracts, configuration and UI components.
- `deploy/` — Docker, Compose, Kubernetes and Helm.
- `docs/` — Documentation.
- `tests/` — Integration, security and recovery tests.

Evaluate Rust or Go for the backend and backup agents, TypeScript for the web application, PostgreSQL for metadata and established backup engines such as Restic or Kopia.

Do not invent a new cryptographic backup format without compelling justification.

Ark should provide a unified orchestration and recovery experience while relying on mature, thoroughly tested backup technologies where appropriate.

Support lightweight single-server deployments and scalable distributed deployments.

## 5. S3-compatible storage

Support S3-compatible storage providers as first-class backup destinations.

Include:

- Parcel.
- Amazon S3.
- Cloudflare R2.
- Ceph RGW.
- MinIO.
- Backblaze B2 through its S3-compatible API.
- Wasabi.
- Other compatible providers.

Support:

- Custom endpoints.
- Custom regions.
- Path-style and virtual-host-style addressing.
- Access keys and secret keys.
- Supported temporary credentials.
- Multipart uploads.
- Resumable transfers.
- Configurable transfer concurrency.
- Bandwidth throttling.
- Integrity checks.
- Repository encryption.
- Storage usage metrics.
- Connection testing.
- Credential rotation.
- Multiple backup repositories.
- Supported storage classes.
- Offsite replication.

Create a repository setup wizard that makes connecting S3 storage exceptionally easy.

Do not assume that every provider implements every S3 feature. Detect capabilities and maintain a compatibility matrix.

## 6. Parcel integration

Provide first-class integration with Parcel, our object storage and distribution platform.

Inspect Parcel's existing implementation and documented APIs.

Support:

- Connecting Parcel as a backup storage provider.
- Dedicated backup buckets.
- Scoped service account credentials.
- Storage quotas.
- Repository health monitoring.
- Usage tracking.
- Secure credential rotation.
- Optional automatic bucket provisioning where authorized.
- Object Lock support where genuinely implemented and compatible.

Ark must also work independently without Parcel.

Never expose backup repositories through public CDN delivery zones by default.

## 7. Proxmox VE and Proxmox Backup Server

Proxmox integration is a core requirement.

### Proxmox Backup Server integration

Allow users to connect multiple PBS instances using supported APIs and scoped API tokens.

Support:

- PBS server discovery.
- Datastore discovery.
- Namespace browsing.
- Backup group discovery.
- Snapshot browsing.
- VM and container backup inventories.
- File backup inventories.
- Snapshot timestamps.
- Backup sizes where available.
- Encryption status where available.
- Verification status.
- Datastore capacity.
- PBS task history.
- Backup health monitoring.
- Snapshot protection status.
- Prune job management.
- Verification job management.
- Garbage collection monitoring.
- Sync job management.
- Remote configuration management where authorized.

Default connections to read-only permissions.

Require explicit privileged authorization before performing destructive or configuration-changing operations.

### Backup downloads

Provide an intuitive experience for downloading supported PBS backup contents.

Support where available:

- Individual file downloads.
- Directory downloads.
- Filesystem archive restoration.
- VM disk image restoration.
- Backup configuration downloads.
- Supported snapshot exports.
- Downloading or transferring restored data to another repository.

Use official PBS APIs, supported client tooling and documented restoration workflows.

Do not treat PBS deduplicated snapshots as conventional standalone ZIP files.

Do not directly manipulate datastore chunks or indexes.

Clearly explain encryption-key requirements, export formats and what can actually be restored.

### Proxmox VE integration

Support connecting standalone Proxmox servers and clusters.

Discover:

- Cluster nodes.
- QEMU virtual machines.
- LXC containers.
- Storage pools.
- Backup schedules.
- Connected backup servers.
- Existing backup jobs.
- Guest metadata.
- Task history.
- Cluster health relevant to backups.

Support:

- Triggering authorized VM and container backups.
- Scheduled backup management.
- Restoring to supported target nodes.
- Restoring as a new guest.
- Selecting destination storage.
- Selecting new VM or container IDs.
- Restore progress monitoring.
- Configuration conflict detection.
- Supported cross-node restoration.
- File-level restoration where supported.

Default to restoring as a new guest instead of overwriting production machines.

Require explicit confirmation for destructive restoration.

### PBS version support

Maintain a tested compatibility matrix across supported PBS and PVE versions.

Evaluate native PBS S3-backed datastores and expose configuration or monitoring capabilities where supported.

Never modify PBS-managed S3 objects using generic Ark retention or cleanup jobs.

## 8. Bare-metal and server backups

Build a lightweight Ark agent for infrastructure workloads.

Prioritize:

- Linux.
- Debian.
- Ubuntu.
- Arch Linux.
- EndeavourOS.
- Fedora.
- RHEL-compatible distributions.

Evaluate Windows and macOS support for later releases.

Support:

- Filesystem backups.
- Directory selection.
- Configuration backups.
- Application data backups.
- Exclusion patterns.
- Incremental backups.
- Deduplication.
- Compression.
- Client-side encryption.
- Extended attributes.
- Ownership and permissions.
- Symbolic links.
- File integrity verification.
- Large file handling.

Support bare-metal disaster recovery through validated platform-specific recovery mechanisms.

Evaluate bootable recovery media and system-image backups as advanced functionality.

Do not advertise full bare-metal restoration until recovery has been tested on real systems.

## 9. Kubernetes, K3s and Talos

Provide first-class support for cloud-native infrastructure, especially Talos Linux and K3s.

Support:

- Kubernetes cluster discovery.
- Multiple cluster connections.
- Namespace backups.
- Kubernetes resource backups.
- Persistent volume backups.
- CSI volume snapshots.
- Application-aware backup hooks.
- Scheduled backups.
- Namespace restoration.
- Cross-cluster restoration where compatible.
- Configurable resource inclusion and exclusion.
- Kubernetes Secrets handling with encryption.
- Backup and restore of CRDs where supported.

Evaluate integration with Velero and established Kubernetes backup operators.

For Talos, use Kubernetes-native mechanisms and supported Talos APIs rather than assuming that traditional host agents or SSH access are available.

Support etcd snapshot workflows for compatible Kubernetes control planes.

Document the distinction between cluster-state backups and persistent application data backups.

## 10. Database backups

Provide application-consistent database integration.

Prioritize the technologies already used throughout our infrastructure:

- PostgreSQL.
- MongoDB.
- MariaDB.
- MySQL.
- Redis.
- DragonflyDB.
- Valkey.
- SQLite.

Support where appropriate:

- Logical backups.
- Native physical backup tooling.
- Compression.
- Encrypted backups.
- Scheduled backups.
- Database discovery.
- Point-in-time recovery.
- PostgreSQL WAL archiving.
- MySQL binary log retention.
- MongoDB replica-set-aware backups.
- Database-specific restore workflows.
- Backup verification.
- Restore testing.

Never create a supposedly reliable database backup by blindly copying active database files.

Use supported database-native mechanisms and document consistency guarantees.

## 11. Container and application backups

Support:

- Docker.
- Docker Compose.
- Podman where appropriate.
- Container volumes.
- Bind-mounted data.
- Application configuration.
- Compose manifests.
- Container metadata.
- Application-aware backup hooks.

Provide application templates for common self-hosted workloads.

Consider integrations for:

- Forgejo and GitLab.
- Jenkins.
- Grafana.
- Prometheus.
- Caddy.
- Obsidian.
- Halo.
- Astra.
- Parcel.

Inspect existing product repositories before implementing ecosystem-specific integrations.

Provide configurable pre-backup and post-backup hooks.

Treat arbitrary execution hooks as privileged functionality with strict authorization and auditing.

## 12. Backup agents and remote management

Create a lightweight agent that communicates securely with Ark's control plane.

Support:

- Secure device enrollment.
- Unique agent identities.
- Mutual TLS or equivalent authenticated transport.
- Revocable credentials.
- Agent health.
- Heartbeats.
- Version reporting.
- Job execution.
- Local job queues.
- Automatic reconnection.
- Configurable resource limits.
- Scheduled backup execution.
- Transfer progress.
- Backup logs.
- Controlled agent updates.
- Signed agent releases.

Prefer outbound connections so infrastructure behind NAT or private networks does not require exposing inbound management ports.

Support private networking through Tailscale, Headscale, NetBird and similar environments.

Agents should continue executing eligible pre-authorized schedules during temporary control-plane outages.

Never turn the agent into an unrestricted remote shell.

## 13. Backup policies and scheduling

Implement reusable backup policies assignable to individual sources, organizations, groups or infrastructure environments.

Support:

- Manual backups.
- Scheduled backups.
- Cron expressions.
- Time zone-aware scheduling.
- Hourly, daily, weekly and monthly backups.
- Continuous protection where supported.
- Maintenance windows.
- Retry policies.
- Job timeouts.
- Maximum concurrency.
- Bandwidth limits.
- Retention policies.
- Backup priorities.
- Offsite replication.
- Backup verification.
- Automatic restore testing.

Support grandfather-father-son retention.

Example:

- Hourly backups retained for 48 hours.
- Daily backups retained for 30 days.
- Weekly backups retained for 12 weeks.
- Monthly backups retained for 12 months.

Support organization-level policy enforcement and resource-specific overrides where authorized.

## 14. Restore experience

Restoration should be one of Ark's strongest features.

Create a premium, guided recovery experience.

A user should be able to:

1. Select a protected resource.
2. Browse available recovery points.
3. Select a snapshot.
4. Browse its files or resources.
5. Choose a restoration destination.
6. Review conflicts and expected changes.
7. Confirm and monitor the restoration.

Support:

- Individual file restoration.
- Directory restoration.
- Full snapshot restoration.
- Alternate destinations.
- Downloadable restored files.
- Archive downloads.
- Database restoration.
- Kubernetes restoration.
- VM and container restoration through supported integrations.
- Cross-server restoration.
- Restoration to a temporary environment.
- Recovery to staging environments.
- Restore previews.
- Progress reporting.
- Detailed recovery reports.

Provide a recovery timeline with searchable and filterable snapshots.

Show differences between recovery points where technically feasible.

Do not default to overwriting existing production data.

Require explicit confirmation for destructive actions.

## 15. Disaster recovery

Provide a dedicated disaster recovery center.

Support:

- Recovery plans.
- Resource dependency mapping.
- Recovery order.
- Recovery Point Objectives (RPO).
- Recovery Time Objectives (RTO).
- Offsite backup health.
- Recovery readiness assessments.
- Restore testing schedules.
- Documented recovery runbooks.
- Recovery drills.
- Recovery reports.
- Infrastructure-wide backup coverage.

Allow administrators to define recovery plans for entire applications.

For example, restoring an application might require its PostgreSQL database, Redis instance, configuration files, Kubernetes resources and application volumes in a specific order.

Support the 3-2-1-1-0 backup strategy:

- Three copies of data.
- Two different storage media or systems.
- One offsite copy.
- One offline or immutable copy.
- Zero errors in verified recovery checks.

Report which requirements have actually been met rather than claiming compliance automatically.

## 16. Ransomware protection

Implement defense-in-depth protection against compromised sources, accounts and backup administrators.

Evaluate and support:

- Immutable backups.
- S3 Object Lock where compatible.
- Append-only repositories.
- Separate backup and deletion identities.
- Retention enforcement.
- Protected recovery points.
- Multi-person approval for destructive operations.
- Mass deletion detection.
- Abnormal backup size detection.
- Unexpected file change alerts.
- Backup repository access monitoring.
- Suspicious credential activity.
- Offline and isolated backup repositories.

Ensure immutability features are compatible with the selected backup engine's pruning and maintenance mechanisms.

Never claim backups are immutable merely because a delete button is hidden.

## 17. Verification and automated recovery testing

A completed backup is not sufficient proof of recoverability.

Implement:

- Checksum verification.
- Repository integrity checks.
- Snapshot verification.
- Missing object detection.
- Corruption detection.
- Scheduled verification jobs.
- Automated file restoration tests.
- Database restoration tests.
- Isolated VM recovery tests where supported.
- Kubernetes recovery tests where supported.
- Recovery time measurement.

Clearly distinguish:

- Backup created.
- Backup integrity verified.
- Restore successfully tested.

The dashboard must never display a failed or untested recovery as verified.

## 18. Repositories and storage management

Create a comprehensive repository management experience.

Support:

- Multiple repositories.
- S3-compatible repositories.
- Local storage.
- Remote filesystem repositories where supported.
- PBS datastores.
- Repository grouping.
- Offsite destinations.
- Repository encryption.
- Retention.
- Capacity monitoring.
- Storage quotas.
- Deduplication statistics.
- Compression statistics.
- Repository health.
- Storage migration.
- Supported replication.
- Repository credential management.

Provide alerts for insufficient capacity, inaccessible repositories and inconsistent backup metadata.

Never delete backups automatically solely because capacity is low.

## 19. Organizations and access control

Support:

- Personal workspaces.
- Organizations.
- Infrastructure groups.
- Projects.
- Teams.
- Custom roles.
- Service accounts.
- Scoped API keys.
- Project-scoped members.
- Team-level permissions.
- Granular resource authorization.
- Administrative audit logs.

Separate permissions for:

- Viewing backup metadata.
- Creating backups.
- Downloading backup contents.
- Restoring backups.
- Managing repositories.
- Deleting backups.
- Changing retention policies.
- Managing encryption material.
- Managing agents.

Backup download and restoration permissions must be treated as sensitive access, since backups may contain credentials and confidential production data.

Integrate optional Halo SSO, Astra MFA and other existing identity integrations through verified interfaces.

Support standalone authentication, passkeys and MFA.

## 20. Premium UI/UX

UI/UX is a core requirement.

Create an original Apple-quality product experience combining exceptional visual craftsmanship with the practical information density required by infrastructure administrators.

Take inspiration from:

- Apple's visual refinement and interaction quality.
- Vercel's infrastructure management experience.
- Linear's responsiveness and typography.
- Modern enterprise backup platforms.
- The organization of professional operating system interfaces.

Do not copy proprietary interfaces, assets or branding.

### Design principles

- Exceptionally clean typography.
- Thoughtful spacing.
- Refined visual hierarchy.
- Consistent iconography.
- Beautiful charts and data visualization.
- Smooth, subtle animations.
- Premium light and dark themes.
- Excellent keyboard navigation.
- Responsive layouts.
- Fast interactions.
- Clear system feedback.

Avoid generic AI-generated dashboards, excessive cards, unnecessary gradients, decorative badges, oversized headings and useless filler text.

### Main navigation

Suggested navigation:

- Overview
- Protected Resources
- Backups
- Recovery
- Policies
- Repositories
- Agents
- Integrations
- Disaster Recovery
- Activity
- Settings
- Administration

### Overview dashboard

Provide actionable information:

- Protected infrastructure.
- Resources missing backups.
- Failed backup jobs.
- Upcoming schedules.
- Last successful backups.
- Backup freshness.
- Recovery verification status.
- Repository capacity.
- Storage growth.
- RPO violations.
- Active operations.

Do not fill the dashboard with meaningless statistics.

### Required interface designs

Design:

- First-launch onboarding.
- Backup source connection wizard.
- S3 repository setup.
- PBS connection setup.
- Proxmox cluster view.
- Kubernetes cluster view.
- Database integration setup.
- Backup inventory.
- Snapshot timeline.
- File browser.
- Recovery wizard.
- Restore preview.
- Live transfer progress.
- Repository management.
- Disaster recovery plans.
- Infrastructure health.
- Organization management.
- Instance administration.
- Security audit logs.

Use clear loading, empty, failure, partial success and permission-denied states.

Every implemented interface must connect to actual backend functionality.

## 21. Notifications and observability

Support notifications through:

- Email.
- Discord.
- Slack.
- Microsoft Teams.
- Webhooks.
- ntfy.
- Gotify.

Provide:

- Failed backup alerts.
- Missed schedule alerts.
- Failed verification alerts.
- Repository capacity alerts.
- Agent offline alerts.
- Credential expiration alerts.
- Recovery completion notifications.
- RPO violation alerts.
- Backup digest reports.

Integrate infrastructure monitoring through:

- Prometheus.
- Grafana.
- OpenTelemetry.
- Structured logs.
- Distributed tracing.
- Health and readiness endpoints.

Never transmit backup contents, secrets or encryption keys into logs or telemetry.

## 22. API and CLI

Provide a versioned REST API documented through OpenAPI.

Build an Ark CLI supporting:

- Authentication.
- Agent enrollment.
- Repository setup.
- Resource discovery.
- Backup creation.
- Snapshot listing.
- File downloads.
- Restoration.
- Job monitoring.
- Verification.
- Machine-readable JSON output.
- Non-interactive automation.

Provide practical integrations for Jenkins, GitHub Actions, Forgejo Actions, Kubernetes and infrastructure automation.

## 23. Security architecture

Produce a formal threat model before implementing sensitive functionality.

Cover:

- Compromised agents.
- Compromised backup servers.
- Malicious administrators.
- Repository credential theft.
- Ransomware.
- Backup tampering.
- Unauthorized restoration.
- Sensitive data exposure.
- Cross-tenant access.
- Supply chain attacks.
- Malicious backup contents.
- Unsafe archive extraction.
- SSRF through custom storage and integration endpoints.
- Retention policy abuse.
- Resource exhaustion.

Implement:

- Encryption in transit.
- Client-side repository encryption where supported.
- Secure key storage.
- Scoped credentials.
- Credential rotation.
- Strong tenant isolation.
- Audit logging.
- Least privilege.
- Secure recovery key export.
- Signed agents.
- Signed updates.
- Dependency scanning.
- Secret scanning.

Do not invent custom cryptographic primitives.

Ensure administrators understand which keys are necessary for restoration and the consequences of losing them.

## 24. Deployment

Support:

- Docker Compose.
- Kubernetes.
- Helm.
- PostgreSQL.
- External S3 storage.
- External PBS instances.
- Distributed workers.
- Reverse proxies.
- Horizontal scaling where supported.

Provide a simple installation experience for small self-hosted deployments.

Do not require Kubernetes or numerous microservices for a basic installation.

Include disaster recovery procedures for Ark itself.

Ark's metadata database, configuration, repository credentials and encryption recovery material must have documented backup and recovery procedures.

## 25. Engineering and testing

Enforce:

- Strict linting.
- Type checking.
- Automated formatting.
- Dependency locking.
- Unit tests.
- Integration tests.
- End-to-end tests.
- Security regression tests.
- Recovery tests.
- Load testing.
- Signed releases.
- Software bills of materials.

Test interrupted uploads, network failures, agent disconnections, corrupted objects, lost credentials, concurrent backup jobs, storage exhaustion and partially completed restores.

Where possible, use actual temporary S3-compatible repositories, PBS instances, Proxmox environments, Kubernetes clusters and databases for integration testing.

Never invent successful test results.

Never describe unsupported restoration functionality as production-ready.

## 26. Development phases

### Phase 0 — Discovery and design

- Inspect existing repositories.
- Verify model availability.
- Run the branding skill.
- Establish the collaborative UI/UX working group.
- Research official backup and integration APIs.
- Produce the threat model.
- Evaluate backup engines.
- Establish the architecture and roadmap.

### Phase 1 — Core platform

- Backend.
- Web dashboard.
- Authentication.
- Organizations.
- Permissions.
- Repositories.
- S3 connections.
- Design system.

### Phase 2 — Backups and restores

- Linux agent.
- Filesystem backups.
- Encryption.
- Incremental backups.
- Scheduling.
- Snapshot browsing.
- File-level restoration.
- Repository verification.

### Phase 3 — Proxmox

- PBS integration.
- PVE integration.
- Backup inventory.
- Supported backup downloads.
- Backup task monitoring.
- VM and container restoration.
- PBS administration.

### Phase 4 — Infrastructure integrations

- Kubernetes.
- Talos.
- K3s.
- Databases.
- Containers.
- Parcel.
- Halo.

### Phase 5 — Disaster recovery

- Offsite replication.
- Immutable backups.
- Recovery plans.
- RPO/RTO tracking.
- Automated restoration tests.
- Ransomware protection.

### Phase 6 — Production readiness

- Security review.
- Performance benchmarking.
- Accessibility review.
- Collaborative visual quality assurance.
- Integration testing.
- Recovery drills.
- Packaging.
- Documentation.
- Release preparation.

## 27. Autonomous execution

Begin immediately.

Do not stop after creating a generic dashboard, wireframes or documentation.

Work toward functioning, tested implementations.

Make reasonable and reversible engineering decisions independently.

Ask for approval before irreversible architectural changes, weakening security controls, destructive operations, final licensing decisions, paid services or production deployments.

Maintain accurate documentation and feature readiness tracking.

The objective is to make Ark an exceptionally reliable, beautifully designed, open-source backup and disaster recovery platform that can protect our own infrastructure and eventually serve other organizations.

Recovery reliability is more important than the number of features implemented. Never compromise backup integrity for development speed.

## 28. Project management, Plane and GitHub Issues

Ark must use our existing project management infrastructure throughout its entire development lifecycle.

### Authentication and workspace

- Credentials live in the maintainer's local environment file, never in this repository.
- The Plane workspace is named **Scala Suite**.
- Inspect the available credentials and API configuration securely.
- Never print, expose, commit or include credentials in logs, documentation or agent responses.
- Verify API access before performing operations.

### Plane

Locate or create the Ark project within the Scala Suite workspace.

Use Plane as the source of truth for:

- Product roadmap.
- Development phases.
- Milestones and cycles.
- Feature planning.
- Engineering priorities.
- Design requirements.
- Security reviews.
- Dependencies.
- Release readiness.
- Known limitations.
- Agent assignments.

Create organized modules for:

- Core platform.
- Branding and UI/UX.
- Backup engine.
- Storage and S3.
- Parcel integration.
- Proxmox VE.
- Proxmox Backup Server.
- Kubernetes and Talos.
- Database backups.
- Agents and workers.
- Recovery and disaster recovery.
- Security and compliance.
- Observability.
- Testing.
- Documentation.
- Release engineering.

### GitHub Issues

Use GitHub Issues for actionable engineering tasks, bugs, enhancements, security remediation and implementation tracking.

Every substantial issue must include:

- Clear description.
- Scope.
- Acceptance criteria.
- Priority.
- Dependencies.
- Relevant Plane work item.
- Testing requirements.
- Assigned agent where supported.

Create suitable labels, milestones and issue templates.

### Synchronization

Establish a reliable relationship between Plane work items and GitHub Issues.

- Cross-reference corresponding work items.
- Prevent duplicate issues.
- Update progress as implementation advances.
- Link relevant commits and pull requests.
- Keep statuses consistent.
- Do not mark work complete until acceptance criteria and tests have passed.

### Agent workflow

Each development agent must:

1. Review existing Plane work items and GitHub Issues.
2. Select or receive an assigned task.
3. Mark the task as in progress.
4. Implement and test the requested functionality.
5. Document relevant decisions.
6. Link implementation evidence.
7. Submit the work for review.
8. Update both project management systems.

Agents must coordinate dependencies and avoid working on conflicting changes simultaneously.

Security-related issues containing sensitive vulnerability details must remain private.

Do not flood either platform with unnecessary microtasks or create duplicate planning artifacts.

Maintain Plane and GitHub continuously throughout development, rather than creating the initial roadmap and abandoning it.

The Scala Suite workspace should accurately reflect Ark's actual engineering progress, outstanding work, blockers and release readiness at all times.


