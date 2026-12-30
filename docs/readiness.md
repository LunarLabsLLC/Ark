# Feature readiness

This page is the source of truth for what works. A mark needs evidence: code for "implemented", a passing automated test for "tested", a written security review by someone who did not write the code for "security-reviewed", and a production installation for "production-ready".

- Last updated: 2026-12-29
- **Ark cannot store, back up or restore anything yet.** The server has accounts, organizations, permissions and the registration of S3 storages, over the API only. The web app for them is #10

✅ yes, ◐ in part, – no

| Feature | Implemented | Tested | Security-reviewed | Production-ready | Notes |
| --- | --- | --- | --- | --- | --- |
| Control plane | ◐ | ◐ | – | – | #7, skeleton only: configuration, migrations, health, metrics, logs, contract, access rules, headers and limits. Of its five [baseline tests](security/threat-model.md#which-issue-writes-which-test), the four in Go passed in the sandbox on PostgreSQL 16 and 18. The fifth, `ci-finding-stops-build`, needs no database and passed there too. CI has not run yet. A [review](design/reviews/astra-review-7-server-skeleton.md) asked for changes, and its author has not checked them yet |
| Accounts, organizations, permissions | ✅ | ✅ | – | – | #8, API only: setup by the operator, passwords, passkeys, authenticator apps with recovery codes, sign-in providers, organizations, projects, teams, roles, service accounts, API keys and the audit log. Its 31 [baseline tests](security/threat-model.md#which-issue-writes-which-test) passed in the sandbox on PostgreSQL 16 and 18. CI has not run yet. An [independent review](design/reviews/astra-review-8-accounts.md) asked for changes four times. All are made and answered there, but its author has not checked the last one. Passkeys and providers were tested with programs that imitate them, not with a real device or a real provider. #22 added two-step sign-in for a whole organization, deleting a project, the own rights in a project, and what the dashboard shows of sessions and users. It passed in the sandbox on PostgreSQL 16 and 18, and its [independent review](design/reviews/fable-review-22.md) approved it without a blocking finding. The rights to download, restore, delete and the others of later phases exist and can be given, but no route uses them yet |
| S3 repositories | ◐ | ◐ | – | – | #9, API only: an organization registers a bucket that the operator has recorded, and Ark tests its two credentials, versions, multipart, Object Lock and expiration. **No repository and no backup exists.** Its 20 [baseline tests](security/threat-model.md#which-issue-writes-which-test) passed in the sandbox on PostgreSQL 16 and 18. The same test ran against real [MinIO, VersityGW and Ceph RGW](integrations/s3.md#what-was-tried) (#18) servers in containers, and against Floci, an AWS emulator (#23). An emulator is not Amazon S3, so Amazon S3 is not tested. An opt-in test passed against a real IDrive e2 bucket without Object Lock; IDrive is not a supported kind yet. [Reviewed](design/reviews/fable-review-9-storages.md) by someone who did not write it: approved. The fixes for N1, N2, N3, N5, N7 and N9 came afterwards and are not reviewed again. CI has not run yet |
| Web dashboard | – | – | – | – | #10 |
| Linux agent and file restore | – | – | – | – | #12 |
| Proxmox VE and Backup Server | – | – | – | – | #13 |
| Kubernetes, databases, containers | – | – | – | – | #14 |
| Disaster recovery | – | – | – | – | #15 |
