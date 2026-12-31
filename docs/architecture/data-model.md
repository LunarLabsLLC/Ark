# Data model

The PostgreSQL schema of **Phase 1**: accounts, organizations, audit, and the storages an organization registers. It shows what has to be stored and which rules the database itself enforces. The words are explained in the [architecture overview](overview.md#repositories-and-credentials).

- State: draft, 2026-12-29, for the [Phase 1 baseline](../security/threat-model.md#phase-1-baseline). #7 made the first migration, with `keep_history` alone. #8 made the second, [`0002_accounts.sql`](../../backend/internal/platform/database/migrations/0002_accounts.sql), with the tables of accounts and organizations. #9 made the third, [`0003_storages.sql`](../../backend/internal/platform/database/migrations/0003_storages.sql), with the storages. [What it has beyond this page](#storages-in-the-migration) is listed below. #22 made the fourth, [`0004_dashboard.sql`](../../backend/internal/platform/database/migrations/0004_dashboard.sql), with two columns. #27 made the sixth, [`0006_jobs.sql`](../../backend/internal/platform/database/migrations/0006_jobs.sql), with the [job queue](#jobs-in-the-migration), and the fifth, which only adds the extension `btree_gist`. #28 made the seventh, [`0007_repositories.sql`](../../backend/internal/platform/database/migrations/0007_repositories.sql), with the [recovery kit and the repositories](#kits-and-repositories-in-the-migration). #29 made the eighth, [`0008_agents.sql`](../../backend/internal/platform/database/migrations/0008_agents.sql), with the [machines](#machines-in-the-migration)
- **Recovery points, approvals, integrations and deletion are not here.** They have no table, no route and no job. A [sketch for later phases](data-model-later.md) collects ideas for them and binds nobody
- The statements in the two blocks marked `sql` were run on PostgreSQL 16 and 18, together with [checks of the rules](#checked). The [replay](replay/run.sh) takes them from this page, so page and test cannot differ
- **One function of that draft is not in the migration as it stands here.** [Rights of the database users](#rights-of-the-database-users) has the `open_credential` that is

## Rules for every table

1. **Tenant in the key.** A table of an organization has `organization_id`, and points to its parent with both columns, `(id, organization_id)`. A row can then never belong to another organization than its parent, even when the code has a mistake.
2. **Secrets are sealed.** Columns with `sealed_` hold AES-256-GCM output, bound to table, column and row. Tokens are stored as SHA-256 only.
3. **States are checked.** Each has a `CHECK` with the allowed words.
4. **Time comes from Ark.** What someone else says about time decides nothing.
5. **History stays.** What must not change afterwards has a trigger that refuses it, `keep_history` below.
6. **A change and its audit event** are one transaction.
7. **An empty value never passes a rule.** PostgreSQL accepts a `CHECK` that gives `NULL`, and treats two empty keys as different. So conditions use `coalesce(…, false)` or `num_nonnulls`, and nothing that has to be unique can be empty.

```sql
CREATE FUNCTION keep_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% keeps its history', TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END $$;
```

## From Parcel

These tables are taken over with their rules: `users`, `user_identities`, `sessions`, `passkeys`, `authenticator_apps`, `recovery_codes`, `sign_in_attempts`, `identity_providers`, `organizations`, `roles`, `memberships`, `invitations`, `teams`, `team_members`, `service_accounts`, `projects`, `project_access`, `api_keys`, `audit_events`.

What differs from Parcel, all in `0002_accounts.sql`:

- **`instance` is new.** It has one row. The row says when the setup was closed and holds a sealed value that shows whether `ARK_SECRET_KEY_FILE` still fits this database. Neither can be changed once it is set.
- **`sign_in_method_setups` is new.** It holds a passkey or an authenticator app that someone is adding, until the first use has worked. It belongs to one session and has an end.
- **`sign_in_attempts` also keeps the request ID and the address** of the request that began the sign-in. When nobody finishes it, its last event names them. A sign-in with a passkey or at a provider also keeps which place it took in `sign_in_guesses`, and gives it back when its session begins.
- **`sign_in_guesses` is new.** It counts the wrong guesses at an account and from an address for 24 hours, for each kind of proof separately, and the sign-ins with a passkey or at a provider that an address has begun and not finished, so that a restart or a second server does not begin again. It holds a hash instead of the email address or the network address.
- **The view `project_permissions` is new.** It lists the rights in a project from all three ways: person, team and service account.
- **Built-in roles have no organization,** so a foreign key with both columns cannot protect them. The trigger `role_of_same_organization` refuses a role of another organization instead.
- **Every API key has an end and an issuer.** `expires_at` and `created_by` cannot be empty. The issuer matters for a key of a service account, whose owner is not a person.
- **`audit_events` can only grow.** A trigger refuses changing, deleting and emptying the table, and the application has no right to do it. `ark-server migrate` gives the application its rights on the tables of Ark only, and refuses a database user that owns them, is a superuser, or is a member of a role that can change them.
- **`idempotency_keys` is not taken over.** No route of Phase 1 accepts such a key.
- **`sessions.browser` and `organizations.two_step_required` came with `0004_dashboard.sql`.** The first is what the browser calls itself, at most 255 characters, and goes with the session. It proves nothing and is in no event.
- **Not stored:** whether an account is disabled. Phase 1 has no page and no route for it.

"Infrastructure groups" of the brief are projects: they already have members, roles and service accounts. The replay uses [short stand-ins](replay/stubs.sql) for the four tables that others point to.

## Storage

```sql
CREATE TABLE provider_addresses (
    address text PRIMARY KEY,
    provider text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (address, provider)
);

CREATE TABLE bucket_owners (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider text NOT NULL,
    bucket text NOT NULL,
    organization_id uuid REFERENCES organizations (id),
    reserved_for text,
    recorded_by uuid REFERENCES users (id) ON DELETE SET NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    conflict_since timestamptz,
    CONSTRAINT bucket_owners_one_owner CHECK (num_nonnulls(organization_id, reserved_for) = 1),
    CONSTRAINT bucket_owners_reserved_for CHECK (reserved_for IN ('pbs')),
    CONSTRAINT bucket_owners_bucket_key UNIQUE (provider, bucket),
    UNIQUE (id, organization_id, provider)
);
CREATE TRIGGER bucket_owners_stay BEFORE UPDATE ON bucket_owners FOR EACH ROW
    WHEN ((NEW.id, NEW.provider, NEW.bucket, NEW.organization_id, NEW.reserved_for)
        IS DISTINCT FROM (OLD.id, OLD.provider, OLD.bucket, OLD.organization_id, OLD.reserved_for))
    EXECUTE FUNCTION keep_history();

CREATE TABLE storages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    kind text NOT NULL DEFAULT 's3',
    address text NOT NULL,
    provider text NOT NULL,
    bucket_owner_id uuid NOT NULL,
    prefix text NOT NULL DEFAULT '',
    settings jsonb NOT NULL DEFAULT '{}',
    abilities jsonb NOT NULL DEFAULT '{}',
    abilities_tested_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    CONSTRAINT storages_kind CHECK (kind = 's3'),
    CONSTRAINT storages_prefix CHECK (prefix = '' OR (right(prefix, 1) = '/' AND left(prefix, 1) <> '/')),
    FOREIGN KEY (address, provider) REFERENCES provider_addresses (address, provider),
    FOREIGN KEY (bucket_owner_id, organization_id, provider)
        REFERENCES bucket_owners (id, organization_id, provider),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX storages_bucket_key ON storages (bucket_owner_id) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX storages_name_key ON storages (organization_id, lower(name)) WHERE removed_at IS NULL;
CREATE TRIGGER storages_stay BEFORE UPDATE ON storages FOR EACH ROW
    WHEN (OLD.removed_at IS NOT NULL OR (NEW.id, NEW.organization_id, NEW.provider, NEW.bucket_owner_id, NEW.prefix)
        IS DISTINCT FROM (OLD.id, OLD.organization_id, OLD.provider, OLD.bucket_owner_id, OLD.prefix))
    EXECUTE FUNCTION keep_history();
CREATE TRIGGER storages_never_deleted BEFORE DELETE ON storages
    FOR EACH ROW EXECUTE FUNCTION keep_history();

CREATE TABLE storage_credentials (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    storage_id uuid NOT NULL,
    identity text NOT NULL,
    state text NOT NULL DEFAULT 'untested',
    sealed_secret bytea NOT NULL,
    can_delete boolean,
    can_delete_versions boolean,
    tested_at timestamptz,
    expires_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT storage_credentials_identity CHECK (identity IN ('reader', 'maintenance')),
    CONSTRAINT storage_credentials_state CHECK (state IN ('untested', 'current', 'previous', 'failed')),
    CONSTRAINT storage_credentials_bounds CHECK (state NOT IN ('current', 'previous') OR (tested_at IS NOT NULL
        AND can_delete_versions IS FALSE AND (identity = 'maintenance' OR can_delete IS FALSE))),
    FOREIGN KEY (storage_id, organization_id) REFERENCES storages (id, organization_id)
);
CREATE UNIQUE INDEX storage_credentials_current_key
    ON storage_credentials (storage_id, identity) WHERE state = 'current';

CREATE FUNCTION open_credential(credential uuid, tenant uuid) RETURNS bytea LANGUAGE sql AS $$
    SELECT c.sealed_secret
    FROM storage_credentials c
    JOIN storages s ON s.id = c.storage_id
    JOIN bucket_owners b ON b.id = s.bucket_owner_id
    WHERE c.id = credential AND c.organization_id = tenant AND c.state <> 'failed'
      AND coalesce(c.expires_at > now(), true) AND num_nonnulls(s.removed_at, b.conflict_since) = 0
    FOR SHARE OF s, b
$$;
```

- **`bucket_owners` is the record of the operator.** One row for each real bucket, for the whole instance. Only the operator writes it, with a command on the server, never over the API of an organization. A row is either for one organization or reserved for PBS. Two foreign keys of `storages` make the rest impossible: a storage cannot use a bucket of another organization or of PBS, and its address must lead to the provider that the bucket is recorded for.
- **A bucket belongs to its owner for good.** The row cannot be changed to another owner. It cannot be deleted once a storage has named it, because storages are never deleted, only `removed`. There is no column and no route to release or reassign a bucket. A record with a typing mistake that no storage has used can be deleted. **Changing the owner is a [gate](../security/threat-model.md#g3-agents-and-their-access) of a later phase,** because it is safe only when every access that was ever issued has provably ended.
- **A conflict stops everything.** When the operator says that PBS uses a bucket of Ark, `conflict_since` is set. From then on `open_credential` returns nothing, and [every request asks it again](../security/threat-model.md#a6-one-owner-for-each-bucket).
- **`open_credential` is the only way to a sealed credential.** It checks the organization, the storage, the end of the credential and the owner, and holds these rows until the transaction ends. One transaction covers **one request**, from opening to the answer. A conflict or a removal is stored after the request that is running, and the next request gets nothing. The function does not decide who may use a storage, the [authorizer](../security/threat-model.md#a1-deny-by-default) does.
- `provider_addresses` says which provider is behind an address. An unknown address or bucket has no row, so the storage cannot be saved, and without a storage Ark sends no request. An access point alias is such an unknown bucket. A provider that allows the same bucket name in several regions or accounts gets one name for each, such as `spaces-fra1`.
- **One storage for each bucket.** Its prefix ends with `/`, because S3 compares prefixes as text and `a` would also open `ab/`. With one storage there is no question whether two prefixes lie inside each other.
- **Both credentials of a storage stay on Ark's side.** A credential that can delete versions is never accepted, and neither is a reader that can delete. A provider with only one key for everything cannot be used. The columns hold the result of the [registration test](../security/threat-model.md#a7-registering-a-storage), and an untested credential never becomes `current`. **`can_delete_versions` is false only after a refusal for a version that is known to have no lock,** and true when the deletion worked. In every other case it stays empty, and an empty value never passes. A reader that can write is refused too. The draft has no column for that. The migration has `can_write`, and `storage_credentials_bounds` asks for `false` for a reader. The third identity, which gives machines their access, does not exist before [its gate](../security/threat-model.md#g3-agents-and-their-access).
- `abilities` is the result of the same test: versioning, multipart, whether the bucket can lock objects, and whether a rule lets objects expire. **None of it is a statement about a backup.**
- `maintenance` can delete. Phase 1 uses it only in the registration test, on objects that this test has just made.

### Storages in the migration

`0003_storages.sql` keeps every table, foreign key and trigger of the draft. These parts are new or different:

| Part | Reason |
| --- | --- |
| `pbs_statement`, a table with at most one row | The [operator must answer](../security/threat-model.md#a6-one-owner-for-each-bucket) which buckets a PBS uses, or that none does. Without the row no storage can be saved |
| `storage_tests`, one row for each test | The steps and their outcome, what the test left at the storage, and the state `running`, `passed`, `failed`, `stopped` or `unknown`. A row that has ended cannot be changed. A unique index allows one running test for each storage |
| `can_write` in `storage_credentials` | A reader that can write is refused |
| At most one `untested` credential for each identity | A new one takes the place of an older one that was never tested |
| `created_by` in `storages` and `storage_credentials` | The page of the storage names the person |
| No `recorded_by` | The operator is a user of the server and not of Ark. The [audit log](../security/threat-model.md#a4-audit-log) has an event for each change, with the actor `operator` |
| `intent`, `failed` and `unknown` in `audit_events`, and the actors `operator` and `unknown` | A storage test writes its intent before the first request and its result afterwards. The result is `failed` when the test did not pass |

### Jobs in the migration

`0006_jobs.sql` takes five tables from the [sketch](data-model-later.md#jobs), with only the kinds and columns that something uses. The first kind was `storage_test`. `0007_repositories.sql` added `create_repository` and `check_key_files`.

| Table | One row for | What the database refuses |
| --- | --- | --- |
| `workers` | Each start of `ark-server serve`. `gone_at` is set when its process is known to have ended | Taking `gone_at` back |
| `jobs` | Each order. It points to its `storage_tests` row or its repository, and to its intent in `audit_events`. Who ordered it, from which session and for what stands only in that event | A job without an intent, a second job for one test, a change of one that has ended |
| `job_attempts` | The one time a job ran, with its server and the end of its lease | **A second attempt,** and a change of one that has ended |
| `reservations` | Each place that an attempt has. For every kind the place is the row in `bucket_owners` | Two jobs at one place, and **giving it back without both** `stopped_how` and what was found (`reconciled_at`, `real_state`) |
| `late_results` | A result that came after the lease of its attempt had ended | Every change |

- **`finished_at` stays empty while there is no result:** for `queued`, `running` and `unknown`. These are the open jobs.
- `partial` and shared places have a word in the checks and tests of the constraints, but no job makes them yet.
- **`btree_gist`** is what lets the database compare places and modes in one constraint. It is an extension that PostgreSQL ships in `contrib`, and the owner of a database [may create it](https://www.postgresql.org/docs/18/btree-gist.html). Where that is refused or the package is missing, `ark-server migrate` changes nothing and names the one command for an administrator.
- **The upgrade ends the storage tests that still run** as `unknown`, each with its event, because they have no job that could end them. Stop the old `ark-server serve` first.

### Kits and repositories in the migration

`0007_repositories.sql` takes three tables from the [sketch](data-model-later.md#storage), with only what generation 1 needs.

| Table | One row for | What the database refuses |
| --- | --- | --- |
| `recovery_kits` | Each delivery of a recovery password: the sealed password, the custodian, and how it ended, accepted or voided | A generation other than 1, **a second delivery beside one that is not voided,** a change of one that has ended, another password or custodian in the same row, and every deletion |
| `repositories` | Each repository, with its sealed daily password, its ID and a copy of `config` | **One without an accepted kit of its own organization,** a second one with the same name in a storage unless the first was cancelled, a state `ready` without ID and `config`, a move to another storage or kit, and every deletion |
| `repository_keys` | Each of the two key files, with its role and a copy | A name that is not the SHA-256 of the copy, a second file of one role, and every change |

- **`cancelled` means that restic never started.** Only then is the name free again. `failed` and `unknown` keep it for good, because something may be at that place.
- **`accepted` is a generated column,** and the foreign key of a repository names it. So "no repository before the acceptance" is a rule of the database and not only of the code.
- **The two sealed passwords** are bound to their table, column and row. The application may write them once and has no right to change them.
- `unknown_key_files` and `missing_key_files` are what the last check found. They are at most 21 names, and a name that is no key file is stored as `other`. **`other` also stands for what Ark could not see:** the storage has more than 100 names below `keys/`, or the list could not be read.
- **Not here:** a second generation, the approval of a delivery, shared repositories, objects and checkpoints. The sketch has ideas for them.

### Machines in the migration

`0008_agents.sql` takes three tables from the [sketch](data-model-later.md#machines), with only what the identity, the channel and one order need.

| Table | One row for | What the database refuses |
| --- | --- | --- |
| `agents` | Each machine: the hash of its key, the end of its certificate, the hashes of the last two [connection values](overview.md#enrollment), who confirmed it, its last heartbeat and its last inventory | **`active` without a person who confirmed it,** a new key without a new confirmation, every change after `revoked`, a stopped machine that goes on with the same key, smaller numbers of orders and reports, another project or name, and every deletion |
| `agent_enrollments` | Each token, as a hash, with its end | More than one hour, **a second open token of the same machine,** a change of one that was used or has ended, and every deletion |
| `agent_orders` | Each order: number, kind, the person who gave it and how it ended | **A kind that is not in the list,** a second scan beside an open one, a change of an order that has ended, and every deletion |

- **An order has no content.** The table has no column for one, because `inventory.scan` needs none. The first order with a secret brings its own sealed column.
- **No certificate is stored.** Ark finds the machine by the key in its certificate and compares the ID in it with the row.
- A report has no row of its own. Its number moves `last_report`, the end of an order is in `agent_orders` and in the audit log, and the log of the server has a line for each.
- **Not here:** the expected key of an installer and its grant, which wait for [G2](../security/threat-model.md#g2-approvals-contacts-and-grants), and workers of their own.

### Rights of the database users

The operator makes two users in PostgreSQL. `ark-server migrate` signs in with `ARK_MIGRATION_DATABASE_URL_FILE`, applies the migrations, and gives the user of `ARK_DATABASE_URL_FILE` its rights in the same transaction:

| Tables | Rights of the application |
| --- | --- |
| `audit_events` | Reads, adds |
| `users`, `organizations`, `api_keys` | Reads, adds, changes. **Never deletes** |
| `instance` | Reads, changes |
| `team_members` | Reads, adds, deletes |
| `schema_migrations`, `project_permissions` | Reads |
| `provider_addresses`, `bucket_owners`, `pbs_statement` | Reads |
| `storages`, `storage_credentials`, `storage_tests` | Only what the next table says. **Never deletes** |
| `late_results` | Reads, adds |
| `agents`, `agent_enrollments`, `agent_orders` | Reads, adds. Changes only the state, the key, the values of the connection, the confirmation, the counters and what the machine reported, the two ends of a token, and how an order ended. **Never deletes** |
| `workers`, `jobs`, `job_attempts`, `reservations` | Reads, adds. Changes only `gone_at` of a worker, `state` and `finished_at` of a job, `lease_until`, `outcome` and `finished_at` of an attempt, and the four columns that give a place back. **Never deletes** |
| All others | Reads, adds, changes, deletes |

Deleting a project takes its `project_access` and `api_keys` with it, through their foreign keys. A later table that points to a project must refuse this. `agents` does: a project that has or had a machine stays.

`ark-server serve` does not start when its user can change the audit log or a record of the operator, can read `sealed_secret`, is a member of the owner of `open_credential`, owns a table or may create objects in the schema `public`. It does not start either when a migration is missing. The test `audit-change-as-application` runs as this user.

Three users of the database work with the storages. [`credential-as-application`, `operator-record-as-application` and `credential-ends-while-waiting`](../security/threat-model.md#which-issue-writes-which-test) run with the real ones, because the replay works as the superuser of the database and shows nothing about rights.

| | User of the migrations | User of the application | Owner of `open_credential` |
| --- | --- | --- | --- |
| Signs in | For migrations and for the operator command, which is a separate process and may run while the server serves. The serving process never signs in with it | The server, always | Never, `NOLOGIN` |
| `provider_addresses`, `bucket_owners`, `pbs_statement` | Owns and writes them | Reads | Reads `bucket_owners`, may change only its `recorded_at` |
| `storages` | Owns | Reads, adds, changes `name`, `address`, `settings`, `abilities`, `abilities_tested_at`, `removed_at` | Reads, may change only `created_at` |
| `storage_credentials` | Owns | Adds. Reads all columns **except `sealed_secret`**. Changes `state`, `can_write`, `can_delete`, `can_delete_versions`, `tested_at` | Reads, may change only `created_at` |
| `storage_tests` | Owns | Reads, adds, changes `state`, `problem`, `steps`, `remains`, `abilities`, `ended_at` | Nothing |
| `open_credential` | – | Runs it. Nobody else does, `PUBLIC` neither | Owns it |

- **Why the function has an owner of its own.** A function runs with the rights of whoever calls it, unless it is `SECURITY DEFINER` ([PostgreSQL](https://www.postgresql.org/docs/18/sql-createfunction.html)). The caller would then need the right to read the sealed column, and for `FOR SHARE` also the right to change [at least one column](https://www.postgresql.org/docs/18/sql-select.html) of each locked table, `bucket_owners` among them. That is what the application must not have.
- The owner has the right to change one harmless column of each table for this lock. The function changes nothing, and no user may become its owner except the one of the migrations.
- Only the user of the migrations may create objects in the schema `public`. The search path of the function names this schema, and `pg_temp` last, so that a temporary table [cannot take the place](https://www.postgresql.org/docs/18/sql-createfunction.html#SQL-CREATEFUNCTION-SECURITY) of a real one.
- The application cannot change the owner of a storage or the end of a credential. It can change `address` only to one that the operator has recorded for the same provider, because the foreign key refuses every other. The storage then has to be tested again.
- **The name of this owner** is the name of the user of the migrations with `_opener` after it. `ark-server migrate` makes it when its user may make roles. Otherwise it stops and names the one command that an administrator of PostgreSQL has to run first. It also stops when that role can sign in or has a right of an administrator, is a member of another role, or has a member beside the user of the migrations. One member is allowed: a role with `CREATEROLE` that may only grant this role, and neither set nor inherit it. PostgreSQL [gives exactly that](https://www.postgresql.org/docs/18/role-attributes.html) to a role that made another and is not a superuser. Such an administrator could still grant itself the rest. The next `ark-server migrate` would then stop.
- The function, its owner and its rights are made in one transaction, so that `PUBLIC` never has the right to run it. A new owner [needs `CREATE` on the schema](https://www.postgresql.org/docs/18/sql-alterfunction.html) at that moment, so this right is given and taken back in the same transaction.

```postgresql
CREATE FUNCTION open_credential(credential uuid, tenant uuid) RETURNS bytea
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
    secret bytea;
    ends_at timestamptz;
BEGIN
    SELECT c.sealed_secret, c.expires_at INTO secret, ends_at
    FROM storage_credentials c
    JOIN storages s ON s.id = c.storage_id
    JOIN bucket_owners b ON b.id = s.bucket_owner_id
    WHERE c.id = credential AND c.organization_id = tenant AND c.state IN ('untested', 'current')
      AND num_nonnulls(s.removed_at, b.conflict_since) = 0
    FOR SHARE OF c, s, b;
    IF ends_at <= clock_timestamp() THEN
        RETURN NULL;
    END IF;
    RETURN secret;
END $$;
```

Besides its rights, three things differ from the draft above. A former credential does not open, because nothing in Phase 1 uses one. The credential is locked too, so a change of its state during a wait is seen. And its end is compared with [`clock_timestamp()`](https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT) **after** the locks are held. `now()` is the start of the transaction, so a credential that ended during the wait would still open.

## What is not here

<a id="contacts-approvals-and-grants"></a><a id="machines"></a><a id="evidence-for-recovery"></a><a id="what-is-protected"></a><a id="policies"></a><a id="jobs"></a><a id="recovery-points"></a><a id="alerts"></a><a id="removing"></a><a id="taking-a-job"></a><a id="restores-and-recovery-plans"></a>

No table, migration, route or kind of job touches one of these. A test compares the real schema and the route table with [this list](../security/threat-model.md#a10-nothing-else-exists-and-everything-has-a-limit). Older pages link here for them:

| Part | Sketch | Gate that decides |
| --- | --- | --- |
| A second generation of the kit, shared repositories, evidence for recovery | [Storage](data-model-later.md#storage), [Evidence](data-model-later.md#evidence-for-recovery) | [G1](../security/threat-model.md#g1-first-repository-and-recovery-kit), [G10](../security/threat-model.md#g10-recovery-called-proven) |
| Contacts, approvals, grants | [Contacts, approvals and grants](data-model-later.md#contacts-approvals-and-grants) | [G2](../security/threat-model.md#g2-approvals-contacts-and-grants) |
| Separate workers, access of machines | [Machines](data-model-later.md#machines), [Storage](data-model-later.md#storage) | [G3](../security/threat-model.md#g3-agents-and-their-access), [G4](../security/threat-model.md#g4-programs-that-ark-starts) |
| Policies, every other kind of job and what it needs | [Policies](data-model-later.md#policies), [Jobs](data-model-later.md#jobs), [Taking a job](data-model-later.md#taking-a-job) | The gate of the operation that the job runs |
| Recovery points, checks, locks | [Recovery points](data-model-later.md#recovery-points) | [G5](../security/threat-model.md#g5-verification-and-restore-tests), [G9](../security/threat-model.md#g9-immutability) |
| Removing | [Removing](data-model-later.md#removing) | [G7](../security/threat-model.md#g7-deletion), [G8](../security/threat-model.md#g8-retention-that-runs-by-itself) |
| Integrations | [What is protected](data-model-later.md#what-is-protected) | [G11](../security/threat-model.md#g11-proxmox-beyond-metadata) |
| Restores, recovery plans | [Restores and recovery plans](data-model-later.md#restores-and-recovery-plans) | [G6](../security/threat-model.md#g6-restores-and-downloads) |

## Checked

Run on 2026-12-29 in a sandbox with [`replay/run.sh`](replay/run.sh), on PostgreSQL [16.16](replay/results/postgres-16.md) and [18.7](replay/results/postgres-18.md), both images pinned by checksum. Each case has its **safe** answer written beside it. The runner compares, and ends with an error on any difference, SQL error or missing case.

| | Cases | Differences |
| --- | --- | --- |
| This page, one connection | 29 | 0 |
| This page, two connections: one bucket recorded for two organizations, and a PBS found while a credential is being opened | 2 | 0 |
| The [sketch](data-model-later.md#checked) | 249 | 0 |

Both result files begin with the versions and the SHA-256 of the statements of both pages and of the four fixture files, so an older result cannot pass for this one.

**What this does not show:** that Ark keeps these rules. The tables from Parcel are short stand-ins here. Their real rules are in `0002_accounts.sql` and are tested there. The [rights of the database users](#rights-of-the-database-users) and the `open_credential` written there, a conflict between two requests, the audit log, sealing, the API and the network are not part of it. Those are the [tests of the baseline](../security/threat-model.md#phase-1-baseline), and they run against the real migrations.

## Left open

| Question | Phase |
| --- | --- |
| Row-level security of PostgreSQL as a second wall between organizations. #8 did not build it: one place in the code decides about access, and `authz-every-route-as-outsider` asks every route as a stranger | Not decided |
