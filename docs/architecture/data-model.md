# Data model

The PostgreSQL schema of **Phase 1**: accounts, organizations, audit, and the storages an organization registers. It shows what has to be stored and which rules the database itself enforces. The words are explained in the [architecture overview](overview.md#repositories-and-credentials).

- State: draft, 2026-12-29, for the [Phase 1 baseline](../security/threat-model.md#phase-1-baseline). #7 made the first migration, with `keep_history` alone. #8 made the second, [`0002_accounts.sql`](../../backend/internal/platform/database/migrations/0002_accounts.sql), with the tables of accounts and organizations. #9 writes the rest
- **Agents, jobs, repositories, recovery points, approvals, integrations and deletion are not here.** They have no table, no route and no job in Phase 1. A [sketch for later phases](data-model-later.md) collects ideas for them and binds nobody
- The statements in the two blocks marked `sql` were run on PostgreSQL 16 and 18, together with [checks of the rules](#checked). The [replay](replay/run.sh) takes them from this page, so page and test cannot differ
- **One function of that draft must not go into a migration as it stands.** [Rights of the database users](#rights-of-the-database-users) has the `open_credential` that #9 writes. That version has not run anywhere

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
- **Not stored:** the user agent of a browser, and whether an account is disabled. Phase 1 has no page and no route for either.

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

- **`bucket_owners` is the record of the operator.** One row for each real bucket, for the whole instance. Only the operator writes it, from the server configuration or on the server, never over the API of an organization. A row is either for one organization or reserved for PBS. Two foreign keys of `storages` make the rest impossible: a storage cannot use a bucket of another organization or of PBS, and its address must lead to the provider that the bucket is recorded for.
- **A bucket belongs to its owner for good.** The row cannot be changed to another owner. It cannot be deleted once a storage has named it, because storages are never deleted, only `removed`. There is no column and no route to release or reassign a bucket. A record with a typing mistake that no storage has used can be deleted. **Changing the owner is a [gate](../security/threat-model.md#g3-agents-and-their-access) of a later phase,** because it is safe only when every access that was ever issued has provably ended.
- **A conflict stops everything.** When the operator or the configuration says that PBS uses a bucket of Ark, `conflict_since` is set. From then on `open_credential` returns nothing, and [every request asks it again](../security/threat-model.md#a6-one-owner-for-each-bucket).
- **`open_credential` is the only way to a sealed credential.** It checks the organization, the storage, the end of the credential and the owner, and holds these rows until the transaction ends. One transaction covers **one request**, from opening to the answer. A conflict or a removal is stored after the request that is running, and the next request gets nothing. The function does not decide who may use a storage, the [authorizer](../security/threat-model.md#a1-deny-by-default) does.
- `provider_addresses` says which provider is behind an address. An unknown address or bucket has no row, so the storage cannot be saved, and without a storage Ark sends no request. An access point alias is such an unknown bucket. A provider that allows the same bucket name in several regions or accounts gets one name for each, such as `spaces-fra1`.
- **One storage for each bucket.** Its prefix ends with `/`, because S3 compares prefixes as text and `a` would also open `ab/`. With one storage there is no question whether two prefixes lie inside each other.
- **Both credentials of a storage stay on Ark's side.** A credential that can delete versions is never accepted, and neither is a reader that can delete. A provider with only one key for everything cannot be used. The columns hold the result of the [registration test](../security/threat-model.md#a7-registering-a-storage), and an untested credential never becomes `current`. **`can_delete_versions` is false only after a refusal for a version that is known to have no lock,** and true when the deletion worked. In every other case it stays empty, and an empty value never passes. A reader that can write is refused too. The draft has no column for that: #9 adds `can_write` and asks for `false` for a reader in `storage_credentials_bounds`. The third identity, which gives machines their access, does not exist before [its gate](../security/threat-model.md#g3-agents-and-their-access).
- `abilities` is the result of the same test: versioning, multipart, addressing style. **None of it is a statement about a backup.**
- `maintenance` can delete. Phase 1 uses it only in the registration test, on objects that this test has just made.

### Rights of the database users

**For the tables of #8 this is built.** The operator makes two users in PostgreSQL. `ark-server migrate` signs in with `ARK_MIGRATION_DATABASE_URL_FILE`, applies the migrations, and gives the user of `ARK_DATABASE_URL_FILE` its rights in the same transaction:

| Tables | Rights of the application |
| --- | --- |
| `audit_events` | Reads, adds |
| `users`, `organizations`, `projects`, `api_keys` | Reads, adds, changes. **Never deletes** |
| `instance` | Reads, changes |
| `team_members` | Reads, adds, deletes |
| `schema_migrations`, `project_permissions` | Reads |
| All others of #8 | Reads, adds, changes, deletes |

`ark-server serve` does not start when its user can change the audit log, owns a table or may create objects in the schema `public`. It does not start either when a migration is missing. The test `audit-change-as-application` runs as this user.

**For the tables of #9 it has not run.** The replay works as the superuser of the database, so it shows nothing about rights. #9 gives the rights of these tables, and [`credential-as-application`, `operator-record-as-application` and `credential-ends-while-waiting`](../security/threat-model.md#which-issue-writes-which-test) prove them with the real users.

| | User of the migrations | User of the application | Owner of `open_credential` |
| --- | --- | --- | --- |
| Signs in | For migrations and to take over the configuration before the server serves, and for the operator command, which is a separate process and may run while the server serves. The serving process never signs in with it | The server, always | Never, `NOLOGIN` |
| `provider_addresses`, `bucket_owners` | Owns and writes them | Reads | Reads `bucket_owners`, may change only its `recorded_at` |
| `storages` | Owns | Reads, adds, changes `name`, `address`, `settings`, `abilities`, `abilities_tested_at`, `removed_at` | Reads, may change only `created_at` |
| `storage_credentials` | Owns | Adds. Reads all columns **except `sealed_secret`**. Changes `state`, `can_write`, `can_delete`, `can_delete_versions`, `tested_at` | Reads, may change only `created_at` |
| `open_credential` | – | Runs it. Nobody else does, `PUBLIC` neither | Owns it |

- **Why the function has an owner of its own.** A function runs with the rights of whoever calls it, unless it is `SECURITY DEFINER` ([PostgreSQL](https://www.postgresql.org/docs/18/sql-createfunction.html)). The caller would then need the right to read the sealed column, and for `FOR SHARE` also the right to change [at least one column](https://www.postgresql.org/docs/18/sql-select.html) of each locked table, `bucket_owners` among them. That is what the application must not have.
- The owner has the right to change one harmless column of each table for this lock. The function changes nothing, and no user may become its owner except the one of the migrations.
- Only the user of the migrations may create objects in the schema `public`. The search path of the function names this schema, and `pg_temp` last, so that a temporary table [cannot take the place](https://www.postgresql.org/docs/18/sql-createfunction.html#SQL-CREATEFUNCTION-SECURITY) of a real one.
- The application cannot change the owner of a storage or the end of a credential. It can change `address` only to one that the operator has recorded for the same provider, because the foreign key refuses every other. The storage then has to be tested again.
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
    WHERE c.id = credential AND c.organization_id = tenant AND c.state <> 'failed'
      AND num_nonnulls(s.removed_at, b.conflict_since) = 0
    FOR SHARE OF c, s, b;
    IF ends_at <= clock_timestamp() THEN
        RETURN NULL;
    END IF;
    RETURN secret;
END $$;
```

Besides its rights, two things differ from the draft above. The credential is locked too, so a change of its state during a wait is seen. And its end is compared with [`clock_timestamp()`](https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT) **after** the locks are held. `now()` is the start of the transaction, so a credential that ended during the wait would still open.

## What is not here

<a id="contacts-approvals-and-grants"></a><a id="machines"></a><a id="evidence-for-recovery"></a><a id="what-is-protected"></a><a id="policies"></a><a id="jobs"></a><a id="recovery-points"></a><a id="alerts"></a><a id="removing"></a><a id="taking-a-job"></a><a id="restores-and-recovery-plans"></a>

No table, migration, route or task kind of Phase 1 touches one of these. A test compares the real schema and the route table with [this list](../security/threat-model.md#a10-nothing-else-exists-and-everything-has-a-limit). Older pages link here for them:

| Part | Sketch | Gate that decides |
| --- | --- | --- |
| Recovery kit, repositories, evidence for recovery | [Storage](data-model-later.md#storage), [Evidence](data-model-later.md#evidence-for-recovery) | [G1](../security/threat-model.md#g1-first-repository-and-recovery-kit), [G10](../security/threat-model.md#g10-recovery-called-proven) |
| Contacts, approvals, grants | [Contacts, approvals and grants](data-model-later.md#contacts-approvals-and-grants) | [G2](../security/threat-model.md#g2-approvals-contacts-and-grants) |
| Agents, workers, access of machines | [Machines](data-model-later.md#machines), [Storage](data-model-later.md#storage) | [G3](../security/threat-model.md#g3-agents-and-their-access), [G4](../security/threat-model.md#g4-programs-that-ark-starts) |
| Policies, jobs, giving out a job | [Policies](data-model-later.md#policies), [Jobs](data-model-later.md#jobs), [Taking a job](data-model-later.md#taking-a-job) | The gate of the operation that the job runs |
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

**What this does not show:** that Ark keeps these rules. The tables from Parcel are short stand-ins here. Their real rules are in `0002_accounts.sql` and are tested there. The code has no rule for storages yet. The [rights of the database users](#rights-of-the-database-users) and the `open_credential` written there, a conflict between two requests, the audit log, sealing, the API and the network are not part of it. Those are the [tests of the baseline](../security/threat-model.md#phase-1-baseline), and #7 to #9 write them against the real migrations.

## Left open

| Question | Phase |
| --- | --- |
| Row-level security of PostgreSQL as a second wall between organizations. #8 did not build it: one place in the code decides about access, and `authz-every-route-as-outsider` asks every route as a stranger | Not decided |
