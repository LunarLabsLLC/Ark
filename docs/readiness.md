# Feature readiness

This page is the source of truth for what works. A mark needs evidence: code for "implemented", a passing automated test for "tested", a written security review by someone who did not write the code for "security-reviewed", and a production installation for "production-ready".

- Last updated: 2026-12-29
- **Only the skeleton of the server exists.** Nobody can sign in, and Ark cannot store, back up or restore anything.

✅ yes, ◐ in part, – no

| Feature | Implemented | Tested | Security-reviewed | Production-ready | Notes |
| --- | --- | --- | --- | --- | --- |
| Control plane | ◐ | ◐ | – | – | #7, skeleton only: configuration, migrations, health, metrics, logs, contract, access rules, headers and limits. Of its five [baseline tests](security/threat-model.md#which-issue-writes-which-test), the four in Go passed in the sandbox on PostgreSQL 16 and 18. The fifth, `ci-finding-stops-build`, needs no database and passed there too. CI has not run yet. A [review](design/reviews/astra-review-7-server-skeleton.md) asked for changes, and its author has not checked them yet |
| Accounts, organizations, permissions | – | – | – | – | #8 |
| S3 repositories | – | – | – | – | #9 |
| Web dashboard | – | – | – | – | #10 |
| Linux agent and file restore | – | – | – | – | #12 |
| Proxmox VE and Backup Server | – | – | – | – | #13 |
| Kubernetes, databases, containers | – | – | – | – | #14 |
| Disaster recovery | – | – | – | – | #15 |
