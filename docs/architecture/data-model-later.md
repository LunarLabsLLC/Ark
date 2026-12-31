# Data model for later phases

**This page is a sketch. Nothing on it is accepted, and nothing in Phase 1 depends on it.** The binding schema is the [data model of Phase 1](data-model.md). The tables here do not exist in Phase 1: no migration creates them, and no route or job uses them.

- State: sketch, 2026-12-29
- **What decides is the [gate](../security/threat-model.md#later-phase-gates),** not this SQL. The phase that builds a part writes its own migration, starts from the tests of the gate, and may throw this away. Where sketch and gate differ, the gate is right
- [Review 3](../design/reviews/astra-threat-model-review-3.md) found 17 wrong answers in an earlier version. They are corrected, and each is now a [case of the replay](#checked). That says nothing about the wrong answers nobody has looked for yet
- The [rules for every table](data-model.md#rules-for-every-table) hold here too
- `recovery_kits`, `repositories` and `repository_keys` [exist since #28](data-model.md#kits-and-repositories-in-the-migration), smaller than here. What this page has beyond them is still a sketch
- `agents`, `agent_enrollments` and `agent_orders` [exist since #29](data-model.md#machines-in-the-migration), with other columns than here. The agent makes the connection value itself, so the paragraph about it [is replaced](overview.md#enrollment)

## Contacts, approvals and grants

```sql
CREATE TABLE notification_channels (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    kind text NOT NULL,
    name text NOT NULL,
    sealed_settings bytea NOT NULL,
    alert_kinds text[] NOT NULL DEFAULT '{}',
    minimum_severity text NOT NULL DEFAULT 'warning',
    is_contact boolean NOT NULL DEFAULT false,
    independent boolean NOT NULL DEFAULT false,
    confirmed_at timestamptz,
    proven_contact boolean GENERATED ALWAYS AS (is_contact AND independent AND confirmed_at IS NOT NULL) STORED,
    last_error text,
    CONSTRAINT notification_channels_kind CHECK (kind IN (
        'email', 'webhook', 'discord', 'slack', 'teams', 'ntfy', 'gotify')),
    UNIQUE (id, organization_id),
    UNIQUE (id, organization_id, proven_contact)
);

CREATE FUNCTION edited_contact_is_unconfirmed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.confirmed_at := NULL;
    RETURN NEW;
END $$;
CREATE TRIGGER notification_channels_edited BEFORE UPDATE OF kind, sealed_settings ON notification_channels
    FOR EACH ROW EXECUTE FUNCTION edited_contact_is_unconfirmed();

CREATE TABLE approval_rules (
    organization_id uuid NOT NULL REFERENCES organizations (id),
    revision integer NOT NULL,
    mode text NOT NULL,
    wait_hours integer NOT NULL DEFAULT 72,
    independent_contact_id uuid,
    contact_is_proven boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    replaced_at timestamptz,
    bound_contact_id uuid GENERATED ALWAYS AS (CASE WHEN replaced_at IS NULL THEN independent_contact_id END) STORED,
    PRIMARY KEY (organization_id, revision),
    CONSTRAINT approval_rules_mode CHECK (mode IN ('second_person', 'single_owner')),
    CONSTRAINT approval_rules_wait CHECK (wait_hours >= 24),
    CONSTRAINT approval_rules_contact CHECK ((mode = 'single_owner') = (independent_contact_id IS NOT NULL)),
    CONSTRAINT approval_rules_proven CHECK (contact_is_proven),
    CONSTRAINT approval_rules_proven_contact FOREIGN KEY (bound_contact_id, organization_id, contact_is_proven)
        REFERENCES notification_channels (id, organization_id, proven_contact) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (organization_id, revision, mode, wait_hours)
);
CREATE UNIQUE INDEX approval_rules_current_key ON approval_rules (organization_id) WHERE replaced_at IS NULL;
CREATE TRIGGER approval_rules_stay BEFORE UPDATE ON approval_rules FOR EACH ROW
    WHEN (OLD.replaced_at IS NOT NULL OR (NEW.organization_id, NEW.revision, NEW.mode, NEW.wait_hours, NEW.independent_contact_id)
        IS DISTINCT FROM (OLD.organization_id, OLD.revision, OLD.mode, OLD.wait_hours, OLD.independent_contact_id))
    EXECUTE FUNCTION keep_history();

CREATE TABLE approvers (
    organization_id uuid NOT NULL REFERENCES organizations (id),
    user_id uuid NOT NULL REFERENCES users (id),
    granted_at timestamptz NOT NULL DEFAULT now(),
    may_approve_from timestamptz NOT NULL,
    frozen_at timestamptz,
    removed_at timestamptz,
    PRIMARY KEY (organization_id, user_id),
    CONSTRAINT approvers_wait CHECK (may_approve_from > granted_at)
);

CREATE TABLE approvals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    rule_revision integer NOT NULL,
    mode text NOT NULL,
    wait_hours integer NOT NULL,
    action text NOT NULL,
    change jsonb NOT NULL,
    change_sha256 bytea NOT NULL,
    requested_by uuid NOT NULL REFERENCES users (id),
    requested_at timestamptz NOT NULL DEFAULT now(),
    decided_by uuid,
    decided_at timestamptz,
    approved boolean,
    cancelled_at timestamptz,
    used_at timestamptz,
    CONSTRAINT approvals_rule FOREIGN KEY (organization_id, rule_revision, mode, wait_hours)
        REFERENCES approval_rules (organization_id, revision, mode, wait_hours),
    CONSTRAINT approvals_second_person CHECK (decided_by IS DISTINCT FROM requested_by),
    CONSTRAINT approvals_decided CHECK (num_nonnulls(decided_by, decided_at, approved) IN (0, 3)
        AND coalesce(decided_at >= requested_at, true)),
    CONSTRAINT approvals_single_owner CHECK (mode <> 'single_owner' OR decided_by IS NULL),
    CONSTRAINT approvals_used CHECK (num_nonnulls(used_at, cancelled_at) <= 1),
    FOREIGN KEY (organization_id, decided_by) REFERENCES approvers (organization_id, user_id),
    UNIQUE (id, organization_id),
    UNIQUE (id, organization_id, change_sha256)
);

CREATE TABLE approval_notices (
    approval_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    channel_id uuid NOT NULL,
    sealed_settings bytea NOT NULL,
    cancel_token_sha256 bytea NOT NULL UNIQUE,
    accepted_at timestamptz,
    PRIMARY KEY (approval_id, channel_id),
    FOREIGN KEY (approval_id, organization_id) REFERENCES approvals (id, organization_id),
    FOREIGN KEY (channel_id, organization_id) REFERENCES notification_channels (id, organization_id)
);

CREATE FUNCTION approval_opens(a approvals) RETURNS timestamptz LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN a.mode = 'second_person' THEN CASE WHEN a.approved THEN a.decided_at END ELSE (
        SELECT n.accepted_at + make_interval(hours => a.wait_hours)
        FROM approval_rules r
        JOIN approval_notices n ON n.channel_id = r.independent_contact_id AND n.approval_id = a.id
        WHERE r.organization_id = a.organization_id AND r.revision = a.rule_revision) END
$$;

CREATE FUNCTION use_approval(approval uuid, digest bytea) RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE
    a approvals;
    moment timestamptz;
BEGIN
    PERFORM 1 FROM organizations o
    WHERE o.id = (SELECT x.organization_id FROM approvals x WHERE x.id = approval) FOR NO KEY UPDATE;
    SELECT * INTO a FROM approvals x WHERE x.id = approval FOR UPDATE;
    moment := clock_timestamp();
    IF a.change_sha256 = digest AND a.used_at IS NULL AND a.cancelled_at IS NULL
        AND moment BETWEEN approval_opens(a) AND approval_opens(a) + interval '24 hours'
        AND EXISTS (SELECT 1 FROM approval_rules r WHERE r.organization_id = a.organization_id
            AND r.revision = a.rule_revision AND r.replaced_at IS NULL)
        AND (a.mode = 'single_owner' OR (
            SELECT count(*) >= 2 AND bool_or(p.user_id = a.decided_by AND p.may_approve_from <= a.decided_at)
            FROM approvers p WHERE p.organization_id = a.organization_id AND p.may_approve_from <= moment
                AND num_nonnulls(p.removed_at, p.frozen_at) = 0)) THEN
        UPDATE approvals SET used_at = moment WHERE id = a.id;
        RETURN true;
    END IF;
    RETURN false;
END $$;

CREATE TABLE planned_changes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    approval_id uuid NOT NULL UNIQUE,
    change_sha256 bytea NOT NULL,
    planned_at timestamptz NOT NULL DEFAULT now(),
    takes_effect_at timestamptz NOT NULL,
    lapses_at timestamptz NOT NULL,
    done_at timestamptz,
    stopped_at timestamptz,
    stopped_because text,
    CONSTRAINT planned_changes_window CHECK (takes_effect_at >= planned_at + interval '72 hours'
        AND lapses_at > takes_effect_at AND lapses_at <= takes_effect_at + interval '24 hours'),
    CONSTRAINT planned_changes_done CHECK (done_at IS NULL OR (stopped_at IS NULL
        AND done_at BETWEEN takes_effect_at AND lapses_at)),
    CONSTRAINT planned_changes_stopped CHECK ((stopped_at IS NULL) = (stopped_because IS NULL)),
    CONSTRAINT planned_changes_approved FOREIGN KEY (approval_id, organization_id, change_sha256)
        REFERENCES approvals (id, organization_id, change_sha256)
);

CREATE TABLE unattended_grants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    api_key_id uuid NOT NULL,
    operation text NOT NULL,
    sources uuid[] NOT NULL,
    destinations jsonb NOT NULL DEFAULT '[]',
    uses_left integer NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id),
    approval_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    CONSTRAINT unattended_grants_operation CHECK (operation IN ('release_contents', 'restore_new', 'enroll')),
    CONSTRAINT unattended_grants_sources CHECK (cardinality(sources) > 0),
    CONSTRAINT unattended_grants_destinations CHECK (operation = 'enroll' OR jsonb_array_length(destinations) > 0),
    CONSTRAINT unattended_grants_uses CHECK (uses_left >= 0),
    CONSTRAINT unattended_grants_approval CHECK (operation = 'enroll' OR approval_id IS NOT NULL),
    CONSTRAINT unattended_grants_end CHECK (expires_at <= created_at + interval '2160 hours'),
    FOREIGN KEY (api_key_id, organization_id) REFERENCES api_keys (id, organization_id),
    FOREIGN KEY (approval_id, organization_id) REFERENCES approvals (id, organization_id),
    UNIQUE (id, organization_id)
);

CREATE FUNCTION use_grant(permit uuid, key uuid, wanted text, source uuid, destination jsonb) RETURNS boolean
LANGUAGE sql AS $$
    WITH used AS (
        UPDATE unattended_grants g SET uses_left = g.uses_left - 1
        WHERE g.id = permit AND g.api_key_id = key AND g.operation = wanted AND source = ANY (g.sources)
          AND (wanted = 'enroll' OR g.destinations @> jsonb_build_array(destination))
          AND g.uses_left > 0 AND g.revoked_at IS NULL AND g.expires_at > clock_timestamp()
        RETURNING 1)
    SELECT EXISTS (SELECT 1 FROM used);
$$;
```

- **Approvers are a list of people**, not a role. `may_approve_from` is 72 hours after the latest grant, account recovery or reset of a sign-in method, and the code moves it forward each time. Nobody is deleted from the list: `removed_at` ends the right and keeps the history. A user who is on it cannot be deleted. `frozen_at` takes someone out of the count without removing them.
- **The rule decides the wait, never the approval.** `approval_rules` has numbered revisions that do not change. An approval points to the revision of its request with mode and hours together, so it cannot bring its own. A revision that was replaced ends every approval made under it.
- **An approval stores no window.** `approval_opens` calculates the beginning from the decision, or in single-owner mode from the moment when the channel of the contact **of that revision** accepted the notice, plus the hours of the rule. The end is 24 hours later. There is no column that someone could move.
- **`use_approval` is the only way to use one.** It locks the organization first, then reads the clock. Every change of approvers, members, rights, rules, contacts and frozen accounts takes the same lock, so it lies before or after the use and never beside it. In the same transaction the code checks the rights of both people, which are in Parcel's tables, and calculates the digest again from the locked rows. A digest that comes with a request is never compared with the stored one.
- **Single-owner mode needs a contact that is a contact, independent and confirmed.** The generated column `proven_contact` and the foreign key of the current revision keep it that way. Editing the address clears the confirmation, so the edit fails at commit while the mode is on.
- **Notices stay with the contacts of the moment of the request.** `approval_notices` has a copy of each address and its own cancel token.
- **A change that waits**, such as a shorter retention, uses its approval when it is planned and lies in `planned_changes` with the same digest for at least 72 hours. It may happen in the 24 hours after that, after both people and the change were checked again.
- **A grant is used up by `use_grant`,** in the transaction that starts the work: this key, this operation, this source, this destination, one use less. A grant for enrollment opens no download, and one without uses left opens nothing. `sources` are resources, or agents for `enroll`.

## Machines

```sql
CREATE TABLE agents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    name text NOT NULL,
    hostname text,
    platform text,
    version text,
    engine_version text,
    state text NOT NULL DEFAULT 'created',
    key_sha256 bytea,
    expected_key_sha256 bytea,
    certificate_sha256 bytea,
    certificate_expires_at timestamptz,
    connection_value_sha256 bytea,
    connection_value_shown_at timestamptz,
    previous_connection_value_sha256 bytea,
    fingerprint_confirmed_at timestamptz,
    fingerprint_confirmed_by uuid REFERENCES users (id) ON DELETE SET NULL,
    fingerprint_grant_id uuid,
    local_policy jsonb NOT NULL DEFAULT '{}',
    last_order_sent bigint NOT NULL DEFAULT 0,
    last_order_confirmed bigint NOT NULL DEFAULT 0,
    last_report bigint NOT NULL DEFAULT 0,
    last_seen_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agents_state CHECK (state IN ('created', 'waiting', 'active', 'stopped', 'revoked')),
    CONSTRAINT agents_active CHECK (state <> 'active' OR num_nonnulls(
        key_sha256, certificate_sha256, certificate_expires_at, fingerprint_confirmed_at) = 4),
    CONSTRAINT agents_expected CHECK (fingerprint_confirmed_at IS NULL OR fingerprint_grant_id IS NULL
        OR coalesce(key_sha256 = expected_key_sha256, false)),
    CONSTRAINT agents_revoked CHECK ((state = 'revoked') = (revoked_at IS NOT NULL)),
    CONSTRAINT agents_orders CHECK (last_order_confirmed <= last_order_sent),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    FOREIGN KEY (fingerprint_grant_id, organization_id) REFERENCES unattended_grants (id, organization_id),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX agents_certificate_key ON agents (certificate_sha256);

CREATE TABLE agent_enrollments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    token_sha256 bytea NOT NULL UNIQUE,
    created_by uuid REFERENCES users (id) ON DELETE SET NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    FOREIGN KEY (agent_id, organization_id) REFERENCES agents (id, organization_id)
);

CREATE TABLE agent_orders (
    agent_id uuid NOT NULL REFERENCES agents (id) ON DELETE CASCADE,
    number bigint NOT NULL,
    kind text NOT NULL,
    sealed_payload bytea NOT NULL,
    expires_at timestamptz,
    confirmed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_id, number),
    CONSTRAINT agent_orders_kind CHECK (kind IN (
        'schedule.set', 'schedule.remove', 'repository.set', 'repository.remove',
        'backup.run', 'restore.run', 'job.cancel', 'inventory.scan', 'update.offer'))
);

CREATE TABLE workers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    pool text NOT NULL DEFAULT 'own',
    organization_id uuid REFERENCES organizations (id),
    name text NOT NULL,
    zone text NOT NULL,
    abilities text[] NOT NULL DEFAULT '{}',
    engine_version text,
    certificate_sha256 bytea UNIQUE,
    isolation_tested_at timestamptz,
    last_seen_at timestamptz,
    revoked_at timestamptz,
    CONSTRAINT workers_pool CHECK (pool IN ('own', 'shared') AND (pool = 'own') = (organization_id IS NOT NULL)),
    UNIQUE (id, pool),
    UNIQUE (id, organization_id)
);

CREATE TABLE shared_pool_members (
    organization_id uuid PRIMARY KEY REFERENCES organizations (id),
    allowed_by uuid NOT NULL REFERENCES users (id),
    allowed_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz
);
```

- **The machine exists before its token,** and a token belongs to one machine. `created` has no key yet, `waiting` has a certificate and gets no orders, `active` needs the comparison of `key_sha256` by a person or a grant. `stopped` means that a copied certificate was seen. A new enrollment clears the confirmation.
- **A grant confirms only the expected key.** The tool that installs the machine reports its fingerprint for this one row, `expected_key_sha256`, over its own access and not through the agent. Any other key stays "waiting".
- **Two connection values, because an answer can get lost.** The agent shows the last value it received. The current one is normal. The previous one is accepted only while the current one was never shown, `connection_value_shown_at` empty, and then the agent gets a new one. The previous one after the current one was shown means two holders, and the identity stops.
- `agents.last_report` makes a repeated report harmless: a number that is not larger is ignored.
- The list of orders in the database is the complete list. A new kind needs a migration, which nobody overlooks in a review. Payloads are sealed, because `repository.set` contains secrets, and only kind and number go to a log.
- **A worker belongs to one organization or to the shared pool, and says which.** An organization uses the shared pool only when the operator has entered it in `shared_pool_members`. A worker whose isolation has not been tested since its start gets no job.

## Storage

```sql
ALTER TABLE storages
    ADD COLUMN zone text NOT NULL DEFAULT 'default',
    ADD COLUMN account_access text,
    ADD COLUMN account_revision integer NOT NULL DEFAULT 1,
    ADD COLUMN offsite boolean NOT NULL DEFAULT false,
    ADD COLUMN quota_bytes bigint,
    ADD COLUMN used_bytes bigint,
    ADD COLUMN agent_path text NOT NULL DEFAULT 'none',
    ADD COLUMN writer_end_tested_at timestamptz,
    ADD COLUMN overwrite_protection text NOT NULL DEFAULT 'none',
    ADD COLUMN lock_mode text NOT NULL DEFAULT 'none',
    ADD COLUMN lock_days integer,
    ADD COLUMN lock_tested_at timestamptz,
    ADD COLUMN lock_claims boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT storages_agent_path CHECK (agent_path IN ('none', 'gateway', 'direct')),
    ADD CONSTRAINT storages_overwrite CHECK (overwrite_protection IN ('none', 'versioning', 'denied')),
    ADD CONSTRAINT storages_direct CHECK (agent_path <> 'direct'
        OR (overwrite_protection <> 'none' AND writer_end_tested_at IS NOT NULL)),
    ADD CONSTRAINT storages_lock_mode CHECK (lock_mode IN ('none', 'governance', 'compliance')),
    ADD CONSTRAINT storages_lock CHECK ((lock_mode = 'none') = (lock_days IS NULL)),
    ADD CONSTRAINT storages_lock_test CHECK (lock_mode <> 'none' OR lock_tested_at IS NULL),
    ADD CONSTRAINT storages_lock_claims CHECK (NOT lock_claims OR lock_mode = 'compliance');
ALTER TABLE storage_credentials
    DROP CONSTRAINT storage_credentials_identity,
    ADD CONSTRAINT storage_credentials_identity CHECK (identity IN ('reader', 'maintenance', 'issuer'));

CREATE TABLE recovery_kits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    generation integer NOT NULL,
    previous_generation integer GENERATED ALWAYS AS (CASE WHEN generation > 1 THEN generation - 1 END) STORED,
    sealed_password bytea NOT NULL,
    bootstrap boolean NOT NULL DEFAULT false,
    approval_id uuid,
    custodian_id uuid NOT NULL REFERENCES users (id),
    delivered_at timestamptz,
    stored_at timestamptz,
    custodian_accepted_at timestamptz,
    accepted boolean GENERATED ALWAYS AS (num_nonnulls(delivered_at, stored_at, custodian_accepted_at) = 3) STORED,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT recovery_kits_generation CHECK (generation > 0),
    CONSTRAINT recovery_kits_bootstrap CHECK (bootstrap = (generation = 1)),
    CONSTRAINT recovery_kits_approval CHECK (bootstrap = (approval_id IS NULL)),
    CONSTRAINT recovery_kits_in_order FOREIGN KEY (organization_id, previous_generation)
        REFERENCES recovery_kits (organization_id, generation),
    FOREIGN KEY (approval_id, organization_id) REFERENCES approvals (id, organization_id),
    UNIQUE (organization_id, generation),
    UNIQUE (id, organization_id, accepted)
);
CREATE TRIGGER recovery_kits_stay BEFORE UPDATE ON recovery_kits FOR EACH ROW
    WHEN ((NEW.organization_id, NEW.generation, NEW.sealed_password, NEW.custodian_id, NEW.approval_id)
            IS DISTINCT FROM (OLD.organization_id, OLD.generation, OLD.sealed_password, OLD.custodian_id, OLD.approval_id)
        OR (OLD.delivered_at IS NOT NULL AND NEW.delivered_at IS DISTINCT FROM OLD.delivered_at)
        OR (OLD.stored_at IS NOT NULL AND NEW.stored_at IS DISTINCT FROM OLD.stored_at)
        OR (OLD.custodian_accepted_at IS NOT NULL AND NEW.custodian_accepted_at IS DISTINCT FROM OLD.custodian_accepted_at))
    EXECUTE FUNCTION keep_history();
CREATE TRIGGER recovery_kits_never_deleted BEFORE DELETE ON recovery_kits
    FOR EACH ROW EXECUTE FUNCTION keep_history();

CREATE TABLE repositories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    storage_id uuid NOT NULL,
    recovery_kit_id uuid NOT NULL,
    kit_accepted boolean NOT NULL DEFAULT true,
    prefix text NOT NULL,
    shared boolean NOT NULL DEFAULT false,
    sharing_accepted_by uuid REFERENCES users (id),
    sharing_accepted_at timestamptz,
    engine text NOT NULL DEFAULT 'restic',
    format_version integer NOT NULL DEFAULT 2,
    engine_id text,
    sealed_password bytea NOT NULL,
    source_keys text[] NOT NULL DEFAULT '{}',
    state text NOT NULL DEFAULT 'creating',
    stored_bytes bigint,
    original_bytes bigint,
    rewritten_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT repositories_engine CHECK (engine = 'restic'),
    CONSTRAINT repositories_kit CHECK (kit_accepted),
    CONSTRAINT repositories_shared CHECK (num_nonnulls(sharing_accepted_by, sharing_accepted_at)
        = CASE WHEN shared THEN 2 ELSE 0 END),
    CONSTRAINT repositories_state CHECK (state IN (
        'creating', 'ready', 'unreachable', 'damaged', 'retired', 'removed')),
    CONSTRAINT repositories_engine_id CHECK (state = 'creating' OR engine_id IS NOT NULL),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    FOREIGN KEY (storage_id, organization_id) REFERENCES storages (id, organization_id),
    FOREIGN KEY (recovery_kit_id, organization_id, kit_accepted)
        REFERENCES recovery_kits (id, organization_id, accepted),
    UNIQUE (storage_id, prefix),
    UNIQUE (id, organization_id),
    UNIQUE (id, organization_id, shared),
    UNIQUE (id, engine_id)
);
CREATE TRIGGER repositories_stay BEFORE UPDATE ON repositories FOR EACH ROW
    WHEN ((NEW.organization_id, NEW.storage_id, NEW.prefix) IS DISTINCT FROM (OLD.organization_id, OLD.storage_id, OLD.prefix)
        OR (OLD.engine_id IS NOT NULL AND NEW.engine_id IS DISTINCT FROM OLD.engine_id))
    EXECUTE FUNCTION keep_history();

CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE writer_accesses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    bucket_owner_id uuid NOT NULL REFERENCES bucket_owners (id),
    prefix text NOT NULL,
    account_revision integer NOT NULL,
    shared boolean NOT NULL DEFAULT false,
    agent_id uuid NOT NULL,
    path text NOT NULL,
    state text NOT NULL DEFAULT 'testing',
    sealed_secret bytea,
    issued_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    other_prefix_refused_at timestamptz,
    deletion_refused_at timestamptz,
    end_seen_at timestamptz,
    ended_at timestamptz,
    CONSTRAINT writer_accesses_path CHECK (path IN ('gateway', 'direct')
        AND (path = 'direct') = (sealed_secret IS NOT NULL)),
    CONSTRAINT writer_accesses_state CHECK (state IN ('testing', 'current', 'ending', 'ended')),
    CONSTRAINT writer_accesses_life CHECK (expires_at > issued_at AND expires_at <= issued_at + interval '336 hours'),
    CONSTRAINT writer_accesses_bounded CHECK (state <> 'current'
        OR num_nonnulls(other_prefix_refused_at, deletion_refused_at) = 2),
    CONSTRAINT writer_accesses_ended CHECK ((state = 'ended') = (ended_at IS NOT NULL)
        AND (ended_at IS NULL OR ended_at >= expires_at OR end_seen_at IS NOT NULL)),
    FOREIGN KEY (repository_id, organization_id, shared) REFERENCES repositories (id, organization_id, shared),
    FOREIGN KEY (agent_id, organization_id) REFERENCES agents (id, organization_id),
    CONSTRAINT writer_accesses_one_machine EXCLUDE USING gist (repository_id WITH =, agent_id WITH <>)
        WHERE (state <> 'ended' AND NOT shared)
);
CREATE UNIQUE INDEX writer_accesses_current_key ON writer_accesses (repository_id, agent_id) WHERE state = 'current';

CREATE FUNCTION writer_fits_storage() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND (NEW.repository_id, NEW.agent_id, NEW.bucket_owner_id, NEW.prefix, NEW.account_revision, NEW.path)
        IS DISTINCT FROM (OLD.repository_id, OLD.agent_id, OLD.bucket_owner_id, OLD.prefix, OLD.account_revision, OLD.path) THEN
        RAISE EXCEPTION 'an access keeps its place' USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.state IN ('testing', 'current') THEN
        PERFORM 1 FROM repositories r
        JOIN storages s ON s.id = r.storage_id
        JOIN bucket_owners b ON b.id = s.bucket_owner_id
        WHERE r.id = NEW.repository_id AND b.id = NEW.bucket_owner_id AND s.prefix || r.prefix = NEW.prefix
          AND s.account_revision = NEW.account_revision AND s.agent_path = NEW.path
          AND num_nonnulls(b.conflict_since, s.removed_at) = 0
        FOR SHARE;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'this storage gives no such access' USING ERRCODE = 'restrict_violation';
        END IF;
        IF EXISTS (SELECT 1 FROM reservations v WHERE v.subject = NEW.repository_id::text
            AND v.mode = 'exclusive' AND v.released_at IS NULL) THEN
            RAISE EXCEPTION 'this repository is closed for writers' USING ERRCODE = 'restrict_violation';
        END IF;
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER writer_accesses_fit BEFORE INSERT OR UPDATE ON writer_accesses
    FOR EACH ROW EXECUTE FUNCTION writer_fits_storage();

CREATE VIEW residual_writer_access AS
SELECT a.bucket_owner_id, a.prefix, a.id, a.repository_id, a.agent_id, a.expires_at
FROM writer_accesses a
WHERE a.path = 'direct' AND a.state <> 'ended';
```

- The tables `bucket_owners`, `storages` and `storage_credentials` are [binding and belong to Phase 1](data-model.md#storage). The columns and the identity `issuer` that are added here do not exist there. **A bucket still never changes its owner.** Giving one to PBS or to another organization is a [gate of its own](../security/threat-model.md#g3-agents-and-their-access), and this sketch has no way to do it.
- `account_access` names who can sign in to the provider account when Ark is gone. `account_revision` rises when the account changes.
- **A writer is a row in `writer_accesses`: one machine, one repository, one end.** `path` is the gateway, or a direct credential that the provider limits to this prefix. Neither becomes `current` before the storage has refused a foreign prefix and a deletion. A direct one also needs a storage with versioning or refused overwriting, and one where a test credential really stopped at its end, `writer_end_tested_at`. It counts as ended only when the storage was seen to refuse it, or after its end.
- **An access remembers where it leads:** the record of the bucket, the full prefix and the revision of the account, as they were when it was issued. They never change, so nothing that happens to a storage or repository later can hide a credential from `residual_writer_access`. The list has no condition on the time: an access leaves it only as `ended`.
- **Issuing locks the repository and the record of the bucket.** Setting `conflict_since` or closing the repository for a removal waits for it, or it waits for them and is then refused. While an access has not ended, no **other** machine gets one for a repository that is not shared.
- **A repository never moves.** Another storage means a new repository.
- **A shared repository is a decision with a name.** Without `sharing_accepted_by` a repository has one writing machine.
- **`lock_tested_at` proves nothing about a recovery point.** It says that a locked test object could not be deleted. `lock_claims` is set by Ark from the list of providers that have [passed every test](../security/threat-model.md#when-ark-may-say-immutable). That list is empty today.
- **No repository before the kit is accepted.** Its custodian has received the recovery password, typed it again and accepted the duty. `bootstrap` is the first delivery without a second person. It is generation 1 and nothing else is: each generation needs the one before it, so generation 2 cannot come first and leave room for a bootstrap later. Before generation 1 there can be no repository, so it never opens existing data. What was delivered, typed again and accepted is never changed or deleted. That the acceptance came from the account of the custodian is a check of the code.
- `source_keys` names keys of the source that the data needs, such as LUKS or etcd encryption. A repository that is `retired` still holds data, `removed` does not.
- `stored_bytes` and `original_bytes` give the numbers for compression and deduplication.

## Evidence for recovery

```sql
CREATE TABLE repository_keys (
    repository_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    key_file text NOT NULL,
    role text NOT NULL,
    recovery_kit_id uuid,
    kit_accepted boolean NOT NULL DEFAULT true,
    contents bytea NOT NULL,
    opened_at timestamptz NOT NULL,
    removed_at timestamptz,
    PRIMARY KEY (repository_id, key_file),
    CONSTRAINT repository_keys_name CHECK (key_file = encode(sha256(contents), 'hex')),
    CONSTRAINT repository_keys_role CHECK (role IN ('daily', 'recovery')
        AND (role = 'recovery') = (recovery_kit_id IS NOT NULL)),
    CONSTRAINT repository_keys_kit CHECK (kit_accepted),
    FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id),
    FOREIGN KEY (recovery_kit_id, organization_id, kit_accepted)
        REFERENCES recovery_kits (id, organization_id, accepted),
    UNIQUE (repository_id, key_file, recovery_kit_id)
);
CREATE UNIQUE INDEX repository_keys_kit_key ON repository_keys (repository_id, recovery_kit_id)
    WHERE recovery_kit_id IS NOT NULL AND removed_at IS NULL;

CREATE TABLE inventory_generations (
    repository_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    number integer NOT NULL,
    state text NOT NULL DEFAULT 'listing',
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    objects bigint,
    packs_in_indexes bigint,
    manifest_sha256 bytea,
    published_at timestamptz,
    receipt text,
    receipt_read_at timestamptz,
    PRIMARY KEY (repository_id, number),
    CONSTRAINT inventory_generations_state CHECK (state IN ('listing', 'complete', 'published', 'failed')),
    CONSTRAINT inventory_generations_complete CHECK (state NOT IN ('complete', 'published')
        OR num_nonnulls(finished_at, objects, packs_in_indexes, manifest_sha256) = 4),
    CONSTRAINT inventory_generations_published CHECK ((state = 'published')
        = (num_nonnulls(published_at, receipt, receipt_read_at) = 3)),
    FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id)
);

CREATE TABLE repository_objects (
    repository_id uuid NOT NULL,
    name text NOT NULL,
    version_id text NOT NULL,
    kind text GENERATED ALWAYS AS (split_part(name, '/', 1)) STORED,
    size_bytes bigint NOT NULL,
    contents_sha256 text NOT NULL,
    contents_read_at timestamptz NOT NULL,
    first_generation integer NOT NULL,
    last_generation integer,
    lock_mode text,
    locked_until timestamptz,
    lock_read_at timestamptz,
    missing_at timestamptz,
    PRIMARY KEY (repository_id, name, version_id),
    CONSTRAINT repository_objects_kind CHECK (kind IN ('config', 'keys', 'snapshots', 'index', 'data')),
    CONSTRAINT repository_objects_contents CHECK (name = 'config' OR right(name, 64) = contents_sha256),
    CONSTRAINT repository_objects_generations CHECK (last_generation >= first_generation),
    CONSTRAINT repository_objects_lock_mode CHECK (lock_mode IN ('governance', 'compliance')),
    CONSTRAINT repository_objects_lock CHECK (num_nonnulls(lock_mode, locked_until) IN (0, 2)),
    CONSTRAINT repository_objects_lock_read CHECK (lock_mode IS NULL OR lock_read_at IS NOT NULL),
    FOREIGN KEY (repository_id, first_generation) REFERENCES inventory_generations (repository_id, number),
    FOREIGN KEY (repository_id, last_generation) REFERENCES inventory_generations (repository_id, number)
);
CREATE UNIQUE INDEX repository_objects_current_key ON repository_objects (repository_id, name)
    WHERE last_generation IS NULL;

CREATE TABLE cold_restores (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    recovery_kit_id uuid NOT NULL,
    key_file text NOT NULL,
    storage_id uuid NOT NULL,
    account_revision integer NOT NULL,
    format_version integer NOT NULL,
    engine_version text NOT NULL,
    source_keys text[] NOT NULL DEFAULT '{}',
    checkpoint_generation integer,
    items_expected bigint NOT NULL,
    items_equal bigint NOT NULL,
    passed boolean NOT NULL,
    restored_by uuid REFERENCES users (id),
    restored_at timestamptz NOT NULL,
    CONSTRAINT cold_restores_passed CHECK (NOT passed OR (items_expected > 0 AND items_equal = items_expected)),
    FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id),
    FOREIGN KEY (repository_id, checkpoint_generation) REFERENCES inventory_generations (repository_id, number),
    FOREIGN KEY (repository_id, key_file, recovery_kit_id)
        REFERENCES repository_keys (repository_id, key_file, recovery_kit_id),
    FOREIGN KEY (storage_id, organization_id) REFERENCES storages (id, organization_id)
);
CREATE TRIGGER cold_restores_stay BEFORE UPDATE OR DELETE ON cold_restores
    FOR EACH ROW EXECUTE FUNCTION keep_history();

CREATE VIEW repository_recovery_evidence AS
SELECT
    r.id AS repository_id,
    r.organization_id,
    r.recovery_kit_id,
    k.key_file,
    coalesce(last.passed, false) AS proven,
    CASE WHEN last.passed THEN last.restored_at END AS proven_at
FROM repositories r
JOIN storages s ON s.id = r.storage_id
LEFT JOIN repository_keys k ON k.repository_id = r.id AND k.recovery_kit_id = r.recovery_kit_id
    AND k.removed_at IS NULL
LEFT JOIN LATERAL (
    SELECT c.passed, c.restored_at FROM cold_restores c
    WHERE c.repository_id = r.id AND c.recovery_kit_id = k.recovery_kit_id AND c.key_file = k.key_file
      AND c.storage_id = r.storage_id AND c.account_revision = s.account_revision
      AND c.format_version = r.format_version AND c.source_keys @> r.source_keys
      AND (c.checkpoint_generation IS NOT NULL OR s.lock_mode = 'none')
    ORDER BY c.restored_at DESC LIMIT 1
) last ON true
WHERE r.state <> 'removed';

CREATE VIEW recovery_kit_evidence AS
SELECT
    k.id,
    k.organization_id,
    k.generation,
    k.accepted,
    count(e.repository_id) AS repositories,
    count(e.repository_id) FILTER (WHERE e.proven) AS repositories_proven,
    count(e.repository_id) > 0 AND bool_and(coalesce(e.proven, false)) AS proven,
    min(e.proven_at) AS oldest_proof,
    EXISTS (
        SELECT 1 FROM repository_keys f JOIN repositories r ON r.id = f.repository_id
        WHERE f.recovery_kit_id = k.id AND f.removed_at IS NULL AND r.state <> 'removed'
    ) AS still_needed
FROM recovery_kits k
LEFT JOIN repository_recovery_evidence e ON e.recovery_kit_id = k.id
GROUP BY k.id;

CREATE VIEW organization_recovery_evidence AS
SELECT
    e.organization_id,
    count(*) AS repositories,
    count(*) FILTER (WHERE e.proven) AS repositories_proven,
    bool_and(e.proven) AS proven,
    min(e.proven_at) AS oldest_proof
FROM repository_recovery_evidence e
GROUP BY e.organization_id;

CREATE FUNCTION inventory_digest(repository uuid, generation integer) RETURNS bytea LANGUAGE sql STABLE AS $$
    SELECT sha256(convert_to(string_agg(concat_ws(' ', o.name, o.version_id, o.contents_sha256), E'\n'
        ORDER BY o.name COLLATE "C", o.version_id COLLATE "C"), 'UTF8'))
    FROM repository_objects o
    WHERE o.repository_id = repository AND o.first_generation <= generation
      AND (o.last_generation IS NULL OR o.last_generation >= generation)
$$;
```

- **One recovery kit for each organization, proof for each repository.** `cold_restores` keeps what was really used: repository, kit generation, key file, storage, revision of the account, format, source keys and the comparison. It is a copy, so a later change of the repository does not rewrite it. A restore of A says nothing about B.
- **"Proven" is said about the whole organization,** from `organization_recovery_evidence`: every repository that still holds data, also retired ones and those that already use another generation. Before that the interface shows `repositories_proven` of `repositories`, for example "1 of 2 tried without Ark". The numbers in `recovery_kit_evidence` belong to **one generation** and are always shown with its number. A new generation, storage, account, format or source key ends the proof of the repositories it touches, without any code.
- **A password works only with its own key file.** `repository_keys` holds the pairs that Ark has opened itself, `opened_at`, and a copy of each file for the inventory. The name of a key file is the SHA-256 of its contents, so a wrong copy is refused. A key file at the storage that is not here was not made by Ark.
- `still_needed` is true for every older generation that a repository with data still has a key file for. Ark does not call such a password old.
- **An inventory has numbered generations.** An object belongs to generation *n* when `first_generation ≤ n` and `last_generation` is empty or at least *n*. A generation is `complete` when the listing has ended and the worker has compared the packs named in the indexes with it. It is `published` when the list lies outside Ark and was read back from there.
- **First-seen versions are not trusted.** Before a version is recorded, a worker reads its contents. For everything except `config` the name has to be their SHA-256, and the database checks it. `config` is recorded by the worker that creates the repository, before any machine can write.
- Whether a recovery point is immutable is [calculated from the latest generation](#recovery-points).

## What is protected

```sql
CREATE TABLE operation_tests (
    product text NOT NULL,
    product_version text NOT NULL,
    operation text NOT NULL,
    passed_at timestamptz NOT NULL,
    evidence text NOT NULL,
    PRIMARY KEY (product, product_version, operation)
);

CREATE TABLE integration_servers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind text NOT NULL,
    name text NOT NULL,
    mode text NOT NULL,
    organization_id uuid REFERENCES organizations (id),
    product_version text,
    version_read_at timestamptz,
    buckets_stated_at timestamptz,
    buckets_stated_by uuid REFERENCES users (id),
    CONSTRAINT integration_servers_kind CHECK (kind IN ('pbs', 'pve', 'kubernetes', 'talos', 'docker', 'database')),
    CONSTRAINT integration_servers_mode CHECK (mode IN ('dedicated', 'shared')
        AND (mode = 'dedicated') = (organization_id IS NOT NULL)),
    CONSTRAINT integration_servers_shared CHECK (mode = 'dedicated'
        OR (kind = 'pbs' AND num_nonnulls(buckets_stated_at, buckets_stated_by) = 2)),
    UNIQUE (id, kind),
    UNIQUE (id, mode),
    UNIQUE (id, organization_id)
);

CREATE TABLE integration_addresses (
    endpoint text PRIMARY KEY,
    server_id uuid NOT NULL REFERENCES integration_servers (id),
    UNIQUE (endpoint, server_id)
);

CREATE TABLE integrations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    kind text NOT NULL,
    name text NOT NULL,
    zone text NOT NULL DEFAULT 'default',
    server_id uuid NOT NULL,
    server_mode text NOT NULL,
    dedicated_to uuid GENERATED ALWAYS AS (CASE WHEN server_mode = 'dedicated' THEN organization_id END) STORED,
    endpoint text NOT NULL,
    certificate_sha256 bytea,
    state text NOT NULL DEFAULT 'untested',
    last_seen_at timestamptz,
    CONSTRAINT integrations_state CHECK (state IN ('untested', 'ready', 'limited', 'unreachable', 'stopped')),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    FOREIGN KEY (server_id, kind) REFERENCES integration_servers (id, kind),
    FOREIGN KEY (server_id, server_mode) REFERENCES integration_servers (id, mode),
    CONSTRAINT integrations_dedicated FOREIGN KEY (server_id, dedicated_to)
        REFERENCES integration_servers (id, organization_id),
    CONSTRAINT integrations_address FOREIGN KEY (endpoint, server_id)
        REFERENCES integration_addresses (endpoint, server_id),
    UNIQUE (id, organization_id),
    UNIQUE (id, server_mode),
    UNIQUE (id, organization_id, server_id)
);

CREATE TABLE integration_scopes (
    server_id uuid NOT NULL,
    datastore text NOT NULL,
    namespace text NOT NULL DEFAULT '',
    integration_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    PRIMARY KEY (server_id, datastore, namespace),
    FOREIGN KEY (integration_id, organization_id, server_id)
        REFERENCES integrations (id, organization_id, server_id)
);

CREATE FUNCTION scopes_stay_apart() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    server_mode text;
BEGIN
    SELECT mode INTO server_mode FROM integration_servers WHERE id = NEW.server_id FOR UPDATE;
    IF server_mode = 'shared' AND NEW.namespace = '' THEN
        RAISE EXCEPTION 'the root namespace of a shared server belongs to nobody' USING ERRCODE = 'restrict_violation';
    END IF;
    IF EXISTS (
        SELECT 1 FROM integration_scopes s
        WHERE s.server_id = NEW.server_id AND s.datastore = NEW.datastore AND s.organization_id <> NEW.organization_id
          AND (starts_with(s.namespace || '/', NEW.namespace || '/')
            OR starts_with(NEW.namespace || '/', s.namespace || '/'))) THEN
        RAISE EXCEPTION 'namespaces of two organizations overlap' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER integration_scopes_apart BEFORE INSERT OR UPDATE ON integration_scopes
    FOR EACH ROW EXECUTE FUNCTION scopes_stay_apart();

CREATE TABLE integration_credentials (
    integration_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    server_mode text NOT NULL,
    mode text NOT NULL,
    sealed_secret bytea NOT NULL,
    enabled boolean NOT NULL DEFAULT false,
    enabled_by uuid REFERENCES users (id),
    token_rights jsonb NOT NULL DEFAULT '{}',
    token_rights_read_at timestamptz,
    user_rights_confirmed_at timestamptz,
    user_rights_confirmed_by uuid REFERENCES users (id),
    expires_at timestamptz,
    PRIMARY KEY (integration_id, mode),
    CONSTRAINT integration_credentials_mode CHECK (mode IN ('read', 'read_contents', 'verify', 'verify_jobs',
        'protect', 'collect_garbage', 'delete', 'pull_sync', 'back_up', 'restore')),
    CONSTRAINT integration_credentials_shared CHECK (server_mode = 'dedicated'
        OR mode IN ('read', 'read_contents', 'verify', 'protect', 'delete')),
    CONSTRAINT integration_credentials_enabled CHECK (NOT enabled OR num_nonnulls(
        enabled_by, token_rights_read_at, user_rights_confirmed_at, user_rights_confirmed_by) = 4),
    FOREIGN KEY (integration_id, organization_id) REFERENCES integrations (id, organization_id),
    FOREIGN KEY (integration_id, server_mode) REFERENCES integrations (id, server_mode)
);

CREATE TABLE resources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    agent_id uuid,
    integration_id uuid,
    kind text NOT NULL,
    external_id text NOT NULL,
    name text NOT NULL,
    selection jsonb NOT NULL DEFAULT '{}',
    minimum_good integer NOT NULL DEFAULT 1,
    state text NOT NULL DEFAULT 'found',
    found_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT resources_source CHECK (num_nonnulls(agent_id, integration_id) = 1),
    CONSTRAINT resources_minimum CHECK (minimum_good > 0),
    CONSTRAINT resources_state CHECK (state IN ('found', 'protected', 'ignored', 'gone')),
    CONSTRAINT resources_kind CHECK (kind IN (
        'files', 'vm', 'container', 'namespace', 'etcd', 'volume', 'database', 'compose')),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    FOREIGN KEY (agent_id, organization_id) REFERENCES agents (id, organization_id),
    FOREIGN KEY (integration_id, organization_id) REFERENCES integrations (id, organization_id),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX resources_agent_key ON resources (agent_id, kind, external_id) WHERE agent_id IS NOT NULL;
CREATE UNIQUE INDEX resources_integration_key
    ON resources (integration_id, kind, external_id) WHERE integration_id IS NOT NULL;
```

- **One real server is one row, recorded by the operator,** with every address that leads to it. Two organizations cannot attach the same PBS as their own under two names, and an address without a row is refused. A dedicated server belongs to one organization. Only PBS can be shared, and only after the operator has stated which buckets it uses.
- **Namespaces of two organizations never contain each other.** The comparison goes part by part, so `a/b` contains `a/b/c` and not `a/bc`. Nobody gets the root namespace of a shared server.
- **Each privileged mode is its own token with its own switch.** There is no general "administer". A switch goes on only when Ark has read the token's rights **and** an administrator of the product has confirmed the rights of the user behind it, which Ark cannot see. Garbage collection, verification jobs and pull sync do not exist on a shared server.
- **`operation_tests` comes with an Ark release and has no API.** A privileged operation runs only when its row exists for the version of the server at that moment. An upgrade to an unknown version therefore switches it off by itself, and no administrator can confirm it away.
- A resource with the state `found` has no backup. The page "resources missing backups" lists them.
- `token_rights` is what the product says the token may do. PVE and PBS give more or less than the role's name suggests.
- `selection` has paths and exclusions for files, or databases, or resource kinds in a cluster.

## Policies

```sql
CREATE TABLE policies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    project_id uuid,
    name text NOT NULL,
    schedules text[] NOT NULL,
    time_zone text NOT NULL DEFAULT 'UTC',
    windows jsonb NOT NULL DEFAULT '[]',
    keep_last integer NOT NULL DEFAULT 0,
    keep_hourly_hours integer NOT NULL DEFAULT 48,
    keep_daily_days integer NOT NULL DEFAULT 30,
    keep_weekly_weeks integer NOT NULL DEFAULT 12,
    keep_monthly_months integer NOT NULL DEFAULT 12,
    keep_yearly_years integer NOT NULL DEFAULT 0,
    minimum_good integer NOT NULL DEFAULT 1,
    rpo_seconds integer,
    timeout_seconds integer NOT NULL DEFAULT 86400,
    attempts integer NOT NULL DEFAULT 3,
    upload_bytes_per_second bigint,
    priority integer NOT NULL DEFAULT 50,
    hook_before text,
    hook_after text,
    data_check_days integer NOT NULL DEFAULT 30,
    restore_test_days integer,
    enforced boolean NOT NULL DEFAULT false,
    version integer NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT policies_keep_not_negative CHECK (least(keep_last, keep_hourly_hours, keep_daily_days,
        keep_weekly_weeks, keep_monthly_months, keep_yearly_years) >= 0),
    CONSTRAINT policies_keep_something CHECK (greatest(keep_last, keep_hourly_hours, keep_daily_days,
        keep_weekly_weeks, keep_monthly_months, keep_yearly_years) > 0),
    CONSTRAINT policies_minimum CHECK (minimum_good > 0),
    CONSTRAINT policies_enforced CHECK (NOT enforced OR project_id IS NULL),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    UNIQUE (id, organization_id)
);

CREATE TABLE policy_assignments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    policy_id uuid NOT NULL,
    project_id uuid,
    resource_id uuid,
    storage_id uuid NOT NULL,
    copy_number integer NOT NULL DEFAULT 1,
    CONSTRAINT policy_assignments_one_target CHECK (num_nonnulls(project_id, resource_id) <= 1),
    FOREIGN KEY (policy_id, organization_id) REFERENCES policies (id, organization_id),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    FOREIGN KEY (resource_id, organization_id) REFERENCES resources (id, organization_id),
    FOREIGN KEY (storage_id, organization_id) REFERENCES storages (id, organization_id)
);
CREATE UNIQUE INDEX policy_assignments_key ON policy_assignments
    (organization_id, project_id, resource_id, copy_number) NULLS NOT DISTINCT;
```

- The start values are the example of the brief: 48 hours, 30 days, 12 weeks, 12 months.
- An assignment counts for one resource, a project, or the whole organization when both are empty. The closest one wins. An **enforced** policy sets the minimum that no closer one may go below.
- `copy_number` 1 is the backup itself, higher numbers are replicas in other storages.
- `hook_before` and `hook_after` are names. The commands are only on the machine.
- `minimum_good` is the number of good copies that retention always leaves. Ark copies the value of the policy that counts to the resource, where [Removing](#removing) reads it. Lowering it is a shorter retention.
- Retention counts periods by `received_at`. An attacker can add recovery points, and cannot push out old ones with a forged time.

## Jobs

```sql
CREATE TABLE jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    project_id uuid,
    kind text NOT NULL,
    operation text NOT NULL,
    state text NOT NULL DEFAULT 'queued',
    runner text NOT NULL,
    agent_id uuid,
    zone text,
    storage_identity text,
    integration_mode text,
    resource_id uuid,
    recovery_point_id uuid,
    repository_id uuid,
    integration_id uuid,
    place_id uuid GENERATED ALWAYS AS (coalesce(repository_id, integration_id)) STORED,
    writes_to text,
    removal_plan_id uuid,
    policy_id uuid,
    policy_version integer,
    schedule_order bigint,
    run_key text NOT NULL,
    instructions jsonb NOT NULL,
    change_sha256 bytea,
    priority integer NOT NULL DEFAULT 50,
    planned_for timestamptz NOT NULL DEFAULT now(),
    not_after timestamptz,
    attempts_left integer NOT NULL DEFAULT 1,
    ordered_by_type text NOT NULL,
    ordered_by_id uuid,
    approval_id uuid,
    grant_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    CONSTRAINT jobs_kind CHECK (kind IN ('backup', 'restore', 'download', 'restore_test', 'create_repository',
        'inventory', 'forget', 'prune', 'check', 'extend_locks', 'replicate', 'discover', 'operate')),
    CONSTRAINT jobs_state CHECK (state IN ('planned', 'queued', 'running', 'unknown',
        'succeeded', 'partial', 'failed', 'cancelled', 'expired')),
    CONSTRAINT jobs_finished CHECK ((state IN ('succeeded', 'partial', 'failed', 'cancelled', 'expired'))
        = (finished_at IS NOT NULL)),
    CONSTRAINT jobs_runner CHECK (runner IN ('agent', 'worker')
        AND (runner = 'agent') = (agent_id IS NOT NULL) AND (runner = 'worker') = (zone IS NOT NULL)),
    CONSTRAINT jobs_agent_kinds CHECK (runner = 'worker' OR kind IN ('backup', 'restore', 'discover')),
    CONSTRAINT jobs_operation CHECK (split_part(operation, '.', 2) = kind
        AND (integration_id IS NOT NULL OR repository_id IS NULL OR split_part(operation, '.', 1) = 'restic')),
    CONSTRAINT jobs_fields CHECK ((repository_id IS NULL) = (storage_identity IS NULL)
        AND (integration_id IS NULL) = (integration_mode IS NULL)),
    CONSTRAINT jobs_place CHECK (num_nonnulls(repository_id, integration_id) >= 1 OR kind = 'discover'),
    CONSTRAINT jobs_restic_place CHECK (repository_id IS NOT NULL
        OR kind NOT IN ('create_repository', 'prune', 'extend_locks', 'replicate')),
    CONSTRAINT jobs_identity CHECK (coalesce(CASE
        WHEN kind IN ('check', 'inventory', 'download') THEN CASE WHEN repository_id IS NOT NULL
            THEN storage_identity = 'reader' ELSE integration_mode = CASE kind WHEN 'inventory' THEN 'read'
                WHEN 'check' THEN 'verify' ELSE 'read_contents' END END
        WHEN kind IN ('restore', 'restore_test') THEN CASE WHEN repository_id IS NOT NULL
            THEN storage_identity = CASE runner WHEN 'agent' THEN 'writer' ELSE 'reader' END
            ELSE integration_mode IN ('read_contents', 'restore') END
        WHEN kind = 'replicate' THEN storage_identity = 'writer'
        WHEN kind IN ('create_repository', 'prune', 'extend_locks') THEN storage_identity = 'maintenance'
        WHEN kind = 'forget' THEN CASE WHEN repository_id IS NOT NULL
            THEN storage_identity = 'maintenance' ELSE integration_mode = 'delete' END
        WHEN kind = 'backup' THEN storage_identity = 'writer' OR integration_mode = 'back_up'
        WHEN kind = 'operate' THEN integration_mode IN ('protect', 'verify_jobs', 'collect_garbage', 'pull_sync')
        ELSE storage_identity IS NULL AND coalesce(integration_mode, 'read') = 'read' END, false)),
    CONSTRAINT jobs_point CHECK (recovery_point_id IS NOT NULL
        OR kind NOT IN ('restore', 'download', 'restore_test')),
    CONSTRAINT jobs_removal CHECK (CASE WHEN kind IN ('forget', 'prune') THEN removal_plan_id IS NOT NULL
        ELSE removal_plan_id IS NULL OR kind IN ('inventory', 'check', 'extend_locks') END),
    CONSTRAINT jobs_writes_to CHECK (kind NOT IN ('restore', 'restore_test') OR writes_to IS NOT NULL),
    CONSTRAINT jobs_one_try CHECK (attempts_left <= 1 OR (approval_id IS NULL AND kind NOT IN ('forget', 'prune'))),
    CONSTRAINT jobs_approval CHECK (approval_id IS NULL OR change_sha256 IS NOT NULL),
    CONSTRAINT jobs_grant CHECK ((grant_id IS NOT NULL) = (ordered_by_type = 'api_key' AND kind IN ('restore', 'download'))
        AND (grant_id IS NULL OR ordered_by_id IS NOT NULL)),
    CONSTRAINT jobs_ordered_by CHECK (ordered_by_type IN ('user', 'api_key', 'planner', 'agent')
        AND (ordered_by_type <> 'agent' OR (kind = 'backup' AND schedule_order IS NOT NULL))),
    CONSTRAINT jobs_run_key UNIQUE (organization_id, run_key),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    FOREIGN KEY (resource_id, organization_id) REFERENCES resources (id, organization_id),
    FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id),
    FOREIGN KEY (integration_id, organization_id) REFERENCES integrations (id, organization_id),
    FOREIGN KEY (agent_id, organization_id) REFERENCES agents (id, organization_id),
    FOREIGN KEY (agent_id, schedule_order) REFERENCES agent_orders (agent_id, number),
    FOREIGN KEY (policy_id, organization_id) REFERENCES policies (id, organization_id),
    FOREIGN KEY (approval_id, organization_id) REFERENCES approvals (id, organization_id),
    FOREIGN KEY (grant_id, organization_id) REFERENCES unattended_grants (id, organization_id),
    UNIQUE (id, organization_id, kind, runner),
    UNIQUE (id, agent_id),
    UNIQUE (id, place_id),
    UNIQUE (id, organization_id, place_id),
    UNIQUE (id, recovery_point_id)
);
CREATE UNIQUE INDEX jobs_step_once_key ON jobs (removal_plan_id, kind) WHERE kind IN ('forget', 'prune');
CREATE INDEX jobs_queue_idx ON jobs (priority DESC, planned_for) WHERE state = 'queued';

CREATE TABLE job_attempts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    job_kind text NOT NULL,
    runner text NOT NULL,
    place_id uuid,
    number integer NOT NULL,
    agent_id uuid,
    worker_id uuid,
    worker_pool text,
    own_worker_of uuid GENERATED ALWAYS AS (CASE WHEN worker_pool = 'own' THEN organization_id END) STORED,
    shared_worker_for uuid GENERATED ALWAYS AS (CASE WHEN worker_pool = 'shared' THEN organization_id END) STORED,
    lease_until timestamptz NOT NULL,
    claimed_started_at timestamptz,
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    outcome text,
    exit_code integer,
    error_code text,
    progress jsonb NOT NULL DEFAULT '{}',
    statistics jsonb NOT NULL DEFAULT '{}',
    CONSTRAINT job_attempts_runner CHECK (CASE runner
        WHEN 'agent' THEN agent_id IS NOT NULL AND num_nonnulls(worker_id, worker_pool) = 0
        ELSE agent_id IS NULL AND num_nonnulls(worker_id, worker_pool) = 2 END),
    CONSTRAINT job_attempts_outcome CHECK (outcome IN ('succeeded', 'partial', 'failed', 'cancelled', 'lost')),
    CONSTRAINT job_attempts_finished CHECK ((outcome IS NULL) = (finished_at IS NULL)),
    FOREIGN KEY (job_id, organization_id, job_kind, runner) REFERENCES jobs (id, organization_id, kind, runner),
    CONSTRAINT job_attempts_assigned_agent FOREIGN KEY (job_id, agent_id) REFERENCES jobs (id, agent_id),
    FOREIGN KEY (job_id, place_id) REFERENCES jobs (id, place_id),
    FOREIGN KEY (worker_id, worker_pool) REFERENCES workers (id, pool),
    CONSTRAINT job_attempts_own_worker FOREIGN KEY (worker_id, own_worker_of)
        REFERENCES workers (id, organization_id),
    CONSTRAINT job_attempts_shared_worker FOREIGN KEY (shared_worker_for)
        REFERENCES shared_pool_members (organization_id),
    UNIQUE (job_id, number),
    UNIQUE (id, organization_id),
    UNIQUE (id, job_id, organization_id, job_kind, outcome, place_id)
);
CREATE UNIQUE INDEX job_attempts_open_key ON job_attempts (job_id) WHERE finished_at IS NULL;
CREATE TRIGGER job_attempts_stay BEFORE UPDATE OR DELETE ON job_attempts
    FOR EACH ROW WHEN (OLD.outcome IS NOT NULL) EXECUTE FUNCTION keep_history();

CREATE TABLE late_results (
    attempt_id uuid PRIMARY KEY REFERENCES job_attempts (id),
    received_at timestamptz NOT NULL DEFAULT now(),
    outcome text NOT NULL,
    fields jsonb NOT NULL DEFAULT '{}'
);

CREATE TABLE job_messages (
    attempt_id uuid NOT NULL REFERENCES job_attempts (id),
    number bigint NOT NULL,
    level text NOT NULL,
    code text NOT NULL,
    fields jsonb NOT NULL DEFAULT '{}',
    claimed_at timestamptz,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, number),
    CONSTRAINT job_messages_level CHECK (level IN ('info', 'warning', 'error')),
    CONSTRAINT job_messages_code CHECK (code ~ '^[a-z0-9_]+(\.[a-z0-9_]+)*$')
);

CREATE TABLE reservations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    subject text NOT NULL,
    mode text NOT NULL,
    attempt_id uuid,
    plan_id uuid,
    taken_at timestamptz NOT NULL DEFAULT now(),
    stopped_how text,
    reconciled_at timestamptz,
    released_at timestamptz,
    CONSTRAINT reservations_mode CHECK (mode IN ('shared', 'exclusive')),
    CONSTRAINT reservations_holder CHECK (num_nonnulls(attempt_id, plan_id) = 1),
    CONSTRAINT reservations_stopped CHECK (stopped_how IN ('reported', 'process_gone')),
    CONSTRAINT reservations_released CHECK (released_at IS NULL OR num_nonnulls(stopped_how, reconciled_at) = 2),
    FOREIGN KEY (attempt_id, organization_id) REFERENCES job_attempts (id, organization_id),
    CONSTRAINT reservations_no_mix EXCLUDE USING gist (subject WITH =, mode WITH <>) WHERE (released_at IS NULL)
);
CREATE UNIQUE INDEX reservations_exclusive_key ON reservations (subject)
    WHERE released_at IS NULL AND mode = 'exclusive';
```

- `run_key` is schedule and planned time, or a random value for a job that a person ordered. A run that agent and server both know is one row.
- **A job names its runner.** Either one agent or a zone of workers, never nothing. An agent can only back up, restore and look around on itself. Checks, inventories and restore tests always go to a worker, so a machine cannot attest to its own backup.
- **A job names its credentials, and nothing besides.** `storage_identity` belongs to a repository and `integration_mode` to an integration, and one without the other is refused. The word after the point in `operation` is the kind. So a job cannot look like something else to the check of its [gate](#taking-a-job). A check or a restore with the maintenance identity cannot be stored, and an agent restores with its own access, never with the reader.
- **Contents leave through an API key only with a grant.**
- **An attempt fits its job.** Foreign keys allow only the agent of the job, a worker of the same organization, or a worker of the shared pool when the organization uses it.
- **Ended attempts never change.** A result that comes after an attempt was closed goes to `late_results`. A person can read it there, and it raises no state.
- **A reservation is not a lease.** It says that something may still be running at this place. A lost lease makes the job `unknown` and releases nothing. The release needs both: evidence that the program has ended, and that the place was looked at afterwards. A refused credential is no such evidence, because a program can still write to a local target and an accepted task goes on in PBS. For an integration the place is the **real server**, so two connections, projects or organizations at one PBS meet at the same reservation.
- **A removal has its place for the whole plan,** not for one attempt. Its reservation belongs to the plan and stays until the plan has ended. The steps of the plan take none of their own.
- **A run that an agent started by itself** names the order with the schedule it followed, `schedule_order`, and has no reservation. What keeps such a run out of a deletion is the storage, because its writer has ended there.
- **Messages are a code and fields,** checked against the list of the contract. Text that a program printed is neither stored nor logged. A path of the source is a field that only people with "view backup metadata" for this resource see. Messages have a limit for each attempt and are deleted after 90 days *(proposed)*.
- `progress` is overwritten, not added to.

## Recovery points

```sql
CREATE TABLE recovery_points (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    resource_id uuid NOT NULL,
    repository_id uuid,
    integration_id uuid,
    place_id uuid GENERATED ALWAYS AS (coalesce(repository_id, integration_id)) STORED,
    job_id uuid,
    external_id text NOT NULL,
    copy_of uuid,
    state text NOT NULL DEFAULT 'reported',
    complete boolean NOT NULL,
    claimed_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    confirmed_at timestamptz,
    confirmed_by_job uuid,
    confirmed_by_attempt uuid,
    confirming_kind text GENERATED ALWAYS AS ('inventory') STORED,
    confirming_outcome text GENERATED ALWAYS AS ('succeeded') STORED,
    removed_at timestamptz,
    removed_by_plan uuid,
    original_bytes bigint,
    added_bytes bigint,
    files bigint,
    details jsonb NOT NULL DEFAULT '{}',
    CONSTRAINT recovery_points_place CHECK (num_nonnulls(repository_id, integration_id) = 1),
    CONSTRAINT recovery_points_state CHECK (state IN ('reported', 'present', 'missing', 'removed')),
    CONSTRAINT recovery_points_confirmed CHECK (state <> 'present' OR num_nonnulls(
        confirmed_at, confirmed_by_job, confirmed_by_attempt) = 3),
    CONSTRAINT recovery_points_removed CHECK (num_nonnulls(removed_at, removed_by_plan)
        = CASE WHEN state = 'removed' THEN 2 ELSE 0 END),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    FOREIGN KEY (resource_id, organization_id) REFERENCES resources (id, organization_id),
    FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id),
    FOREIGN KEY (integration_id, organization_id) REFERENCES integrations (id, organization_id),
    CONSTRAINT recovery_points_made_by FOREIGN KEY (job_id, organization_id, place_id)
        REFERENCES jobs (id, organization_id, place_id),
    CONSTRAINT recovery_points_confirming_worker FOREIGN KEY (
        confirmed_by_attempt, confirmed_by_job, organization_id, confirming_kind, confirming_outcome, place_id)
        REFERENCES job_attempts (id, job_id, organization_id, job_kind, outcome, place_id),
    UNIQUE (id, organization_id),
    UNIQUE (id, organization_id, place_id),
    UNIQUE (id, organization_id, place_id, received_at),
    UNIQUE (id, organization_id, place_id, resource_id, external_id, received_at),
    UNIQUE (place_id, external_id),
    FOREIGN KEY (copy_of, organization_id) REFERENCES recovery_points (id, organization_id)
);
CREATE INDEX recovery_points_timeline_idx ON recovery_points (resource_id, received_at DESC);
CREATE TRIGGER recovery_points_stay BEFORE UPDATE ON recovery_points FOR EACH ROW
    WHEN ((NEW.organization_id, NEW.resource_id, NEW.repository_id, NEW.integration_id, NEW.job_id, NEW.external_id, NEW.copy_of, NEW.complete, NEW.received_at)
        IS DISTINCT FROM (OLD.organization_id, OLD.resource_id, OLD.repository_id, OLD.integration_id, OLD.job_id, OLD.external_id, OLD.copy_of, OLD.complete, OLD.received_at))
    EXECUTE FUNCTION keep_history();
ALTER TABLE jobs ADD CONSTRAINT jobs_recovery_point FOREIGN KEY (recovery_point_id, organization_id, place_id)
    REFERENCES recovery_points (id, organization_id, place_id);

CREATE TABLE checks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    place_id uuid NOT NULL,
    job_id uuid NOT NULL,
    attempt_id uuid NOT NULL,
    job_kind text GENERATED ALWAYS AS (CASE WHEN level = 'restore' THEN 'restore_test' ELSE 'check' END) STORED,
    attempt_outcome text GENERATED ALWAYS AS ('succeeded') STORED,
    level text NOT NULL,
    tested_point_id uuid,
    method text NOT NULL,
    engine_version text NOT NULL,
    parts_expected bigint,
    parts_read bigint,
    items_expected bigint,
    items_equal bigint,
    passed boolean NOT NULL,
    started_at timestamptz NOT NULL,
    finished_at timestamptz NOT NULL,
    evidence jsonb NOT NULL DEFAULT '{}',
    CONSTRAINT checks_level CHECK (level IN ('structure', 'sample', 'data', 'restore')),
    CONSTRAINT checks_tested_point CHECK ((level = 'restore') = (tested_point_id IS NOT NULL)),
    CONSTRAINT checks_all_data CHECK (level <> 'data' OR NOT passed
        OR coalesce(parts_expected > 0 AND parts_read = parts_expected, false)),
    CONSTRAINT checks_all_equal CHECK (level <> 'restore' OR NOT passed
        OR coalesce(items_expected > 0 AND items_equal = items_expected, false)),
    CONSTRAINT checks_time CHECK (finished_at >= started_at),
    CONSTRAINT checks_worker_attempt FOREIGN KEY (
        attempt_id, job_id, organization_id, job_kind, attempt_outcome, place_id)
        REFERENCES job_attempts (id, job_id, organization_id, job_kind, outcome, place_id),
    CONSTRAINT checks_ordered_point FOREIGN KEY (job_id, tested_point_id) REFERENCES jobs (id, recovery_point_id),
    UNIQUE (id, organization_id, place_id, started_at),
    UNIQUE (id, level),
    UNIQUE (id, level, passed),
    UNIQUE (id, tested_point_id)
);
CREATE INDEX checks_place_idx ON checks (place_id, finished_at DESC);
CREATE TRIGGER checks_stay BEFORE UPDATE OR DELETE ON checks
    FOR EACH ROW EXECUTE FUNCTION keep_history();

CREATE FUNCTION check_in_its_attempt() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM job_attempts a WHERE a.id = NEW.attempt_id
        AND (NEW.started_at < a.started_at OR NEW.finished_at > a.finished_at)) THEN
        RAISE EXCEPTION 'a check lies inside its attempt' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER checks_in_their_attempt BEFORE INSERT ON checks
    FOR EACH ROW EXECUTE FUNCTION check_in_its_attempt();

CREATE TABLE check_subjects (
    check_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    place_id uuid NOT NULL,
    level text NOT NULL,
    recovery_point_id uuid NOT NULL,
    tested_point_id uuid GENERATED ALWAYS AS (CASE WHEN level = 'restore' THEN recovery_point_id END) STORED,
    received_at timestamptz NOT NULL,
    check_started_at timestamptz NOT NULL,
    PRIMARY KEY (check_id, recovery_point_id),
    CONSTRAINT check_subjects_existed CHECK (check_started_at >= received_at),
    FOREIGN KEY (check_id, organization_id, place_id, check_started_at)
        REFERENCES checks (id, organization_id, place_id, started_at),
    FOREIGN KEY (check_id, level) REFERENCES checks (id, level),
    CONSTRAINT check_subjects_tested_point FOREIGN KEY (check_id, tested_point_id)
        REFERENCES checks (id, tested_point_id),
    CONSTRAINT check_subjects_point FOREIGN KEY (recovery_point_id, organization_id, place_id, received_at)
        REFERENCES recovery_points (id, organization_id, place_id, received_at)
);
CREATE INDEX check_subjects_point_idx ON check_subjects (recovery_point_id);
CREATE TRIGGER check_subjects_stay BEFORE UPDATE OR DELETE ON check_subjects
    FOR EACH ROW EXECUTE FUNCTION keep_history();

CREATE FUNCTION verifier_is_another_worker() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM checks c
        JOIN job_attempts verifying ON verifying.id = c.attempt_id
        JOIN recovery_points p ON p.id = NEW.recovery_point_id
        JOIN job_attempts making ON making.job_id = p.job_id
        WHERE c.id = NEW.check_id AND making.worker_id = verifying.worker_id) THEN
        RAISE EXCEPTION 'the worker that made a backup does not verify it' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER check_subjects_independent BEFORE INSERT ON check_subjects
    FOR EACH ROW EXECUTE FUNCTION verifier_is_another_worker();

CREATE VIEW recovery_point_evidence AS
SELECT
    p.id,
    p.organization_id,
    p.resource_id,
    p.received_at,
    p.state = 'present' AS created,
    p.complete,
    p.state = 'present' AND coalesce(integrity.passed, false) AS integrity_verified,
    CASE WHEN integrity.passed THEN integrity.finished_at END AS integrity_at,
    p.state = 'present' AND coalesce(restore.passed AND coalesce(integrity.passed, true)
        AND (r.rewritten_at IS NULL OR restore.started_at >= r.rewritten_at), false) AS restore_tested,
    CASE WHEN restore.passed THEN restore.finished_at END AS restore_at
FROM recovery_points p
LEFT JOIN repositories r ON r.id = p.repository_id
LEFT JOIN LATERAL (
    SELECT c.passed, c.finished_at FROM checks c
    LEFT JOIN check_subjects s ON s.check_id = c.id AND s.recovery_point_id = p.id
    WHERE c.place_id = p.place_id AND c.level <> 'restore'
      AND (r.rewritten_at IS NULL OR c.started_at >= r.rewritten_at)
      AND CASE WHEN c.passed THEN c.level = 'data' AND s.check_id IS NOT NULL
          ELSE p.repository_id IS NOT NULL OR s.check_id IS NOT NULL END
    ORDER BY c.finished_at DESC LIMIT 1
) integrity ON true
LEFT JOIN LATERAL (
    SELECT c.passed, c.started_at, c.finished_at FROM checks c
    JOIN check_subjects s ON s.check_id = c.id AND s.recovery_point_id = p.id
    WHERE c.tested_point_id = p.id
    ORDER BY c.finished_at DESC LIMIT 1
) restore ON true;

CREATE VIEW recovery_point_locks AS
SELECT
    p.id,
    p.organization_id,
    g.number AS generation,
    g.objects,
    o.objects_read,
    o.first_end,
    coalesce(p.state = 'present' AND s.lock_claims
        AND g.started_at >= p.received_at
        AND (r.rewritten_at IS NULL OR g.started_at >= r.rewritten_at)
        AND o.objects = g.objects AND g.manifest_sha256 = inventory_digest(r.id, g.number) AND o.every_version
        AND o.packs >= g.packs_in_indexes AND o.packs > 0 AND o.indexes > 0
        AND o.has_config AND o.has_snapshot AND o.has_recovery_key, false) AS immutable
FROM recovery_points p
JOIN repositories r ON r.id = p.repository_id
JOIN storages s ON s.id = r.storage_id
LEFT JOIN LATERAL (
    SELECT i.* FROM inventory_generations i
    WHERE i.repository_id = r.id AND i.state = 'published'
    ORDER BY i.number DESC LIMIT 1
) g ON true
LEFT JOIN LATERAL (
    SELECT
        count(*) AS objects,
        count(v.lock_read_at) AS objects_read,
        min(v.locked_until) AS first_end,
        bool_and(coalesce(v.lock_mode = 'compliance' AND v.locked_until > now()
            AND v.missing_at IS NULL, false)) AS every_version,
        count(*) FILTER (WHERE v.kind = 'data') AS packs,
        count(*) FILTER (WHERE v.kind = 'index') AS indexes,
        bool_or(v.name = 'config') AS has_config,
        bool_or(v.name = 'snapshots/' || p.external_id) AS has_snapshot,
        bool_or(EXISTS (
            SELECT 1 FROM repository_keys k
            WHERE k.repository_id = r.id AND k.recovery_kit_id = r.recovery_kit_id
              AND v.name = 'keys/' || k.key_file)) AS has_recovery_key
    FROM repository_objects v
    WHERE v.repository_id = r.id AND v.first_generation <= g.number
      AND (v.last_generation IS NULL OR v.last_generation >= g.number)
) o ON true;
```

- **The three states are calculated, never stored.** No code can set "restore tested". It can only add a check, and the view decides.
- **A check hangs on the attempt that ran it:** a worker, the right kind of job, the same organization and place, ended successfully. An attempt that was lost, a backup job or an agent cannot carry one. `passed = false` is also a successful attempt: the check ran and found something.
- **A point stays what it was.** Its snapshot ID, source, producer, time of receipt and "partial" never change, so evidence cannot slip to something else.
- **The worker that made a backup does not verify it.** Another worker has to, and an agent never can. With only one worker, backups that this worker made itself, such as dumps, stay "not independently verified". Backups made by agents are not affected.
- **A check lies inside its attempt,** by Ark's time.
- **"Verified" needs all data and names what it covers.** `check_subjects` lists the recovery points that the worker found in the repository when it began. A point that came later cannot be entered, not even by hand. "Tested" needs the same entry. A sample is a sample, also when many samples add up to everything.
- **"Tested" needs an equal result** for the recovery point that the job named. No comparison, or one item that differs, does not pass.
- **A partial backup stays partial** beside every other word. `complete` is a column of the view, and only complete points count as good copies below.
- **A prune ends "verified" and "tested" for the whole repository,** because it writes packs anew. `rewritten_at` is set before the first deletion. Reading all data again brings back "verified" and nothing else. "Tested" needs a new comparison after the prune. The old one stays in the history with its date.
- **A failed check takes both words away** until a full one passes. For a repository it counts for all points, for PBS only for the snapshots it names.
- **"Immutable" is calculated from one published generation** that is newer than the recovery point and newer than the last rewriting. The rows must give the same checksum as the published list, over name, version and contents of each object, so a row that is lost, added or exchanged is noticed. The dates of the locks are not part of the list, because extending them changes nothing in it. Which provider may make this claim at all is `lock_claims`, and that is off everywhere. Every version must be locked in compliance mode, with the end in the future. Its config, snapshot, recovery key, indexes and all packs named in them must be there. In every other case, including a crash at any step, the word is gone. `first_end` is the date that belongs to it. `objects_read` of `objects` is what the interface may show as a sample.
- `received_at` is Ark's own time, and retention uses nothing else. `claimed_at` is only shown.
- `missing` means that Ark's list has it and the repository does not. This is an alert, not a clean-up.

## Alerts

```sql
CREATE TABLE alerts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    project_id uuid,
    kind text NOT NULL,
    severity text NOT NULL,
    subject_type text NOT NULL,
    subject_id uuid NOT NULL,
    details jsonb NOT NULL DEFAULT '{}',
    stops_retention boolean NOT NULL DEFAULT false,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    acknowledged_by uuid REFERENCES users (id) ON DELETE SET NULL,
    ended_at timestamptz,
    CONSTRAINT alerts_severity CHECK (severity IN ('notice', 'warning', 'critical')),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id)
);
CREATE UNIQUE INDEX alerts_open_key ON alerts (kind, subject_id) WHERE ended_at IS NULL;
```

An alert that continues stays one row. An anomaly sets `stops_retention`, and the planner removes nothing for that resource until a person ends it.

## Removing

```sql
CREATE TABLE holds (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    recovery_point_id uuid NOT NULL,
    reason text NOT NULL,
    placed_by uuid REFERENCES users (id) ON DELETE SET NULL,
    placed_at timestamptz NOT NULL DEFAULT now(),
    released_at timestamptz,
    FOREIGN KEY (recovery_point_id, organization_id) REFERENCES recovery_points (id, organization_id)
);

CREATE TABLE removal_plans (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    repository_id uuid,
    integration_id uuid,
    place_id uuid GENERATED ALWAYS AS (coalesce(repository_id, integration_id)) STORED,
    reason text NOT NULL,
    policy_id uuid,
    policy_version integer,
    approval_id uuid,
    ordered_by uuid REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    writers_ended_at timestamptz,
    generation_before integer,
    fallback text,
    fallback_tested_at timestamptz,
    started_at timestamptz,
    forgotten_at timestamptz,
    pruned_at timestamptz,
    generation_after integer,
    data_check_id uuid,
    data_check_started_at timestamptz,
    data_check_level text GENERATED ALWAYS AS ('data') STORED,
    data_check_passed boolean GENERATED ALWAYS AS (true) STORED,
    ended_at timestamptz,
    stopped_because text,
    CONSTRAINT removal_plans_place CHECK (num_nonnulls(repository_id, integration_id) = 1),
    CONSTRAINT removal_plans_reason CHECK (reason IN ('retention', 'selected', 'give_up')),
    CONSTRAINT removal_plans_ordered_by CHECK ((reason = 'retention') = (ordered_by IS NULL)),
    CONSTRAINT removal_plans_integration CHECK (integration_id IS NULL OR reason = 'selected'),
    CONSTRAINT removal_plans_policy CHECK (reason <> 'retention' OR num_nonnulls(policy_id, policy_version) = 2),
    CONSTRAINT removal_plans_give_up CHECK (reason <> 'give_up' OR approval_id IS NOT NULL),
    CONSTRAINT removal_plans_fallback CHECK (fallback IN ('recorded_versions', 'replica')
        AND (fallback IS NULL) = (fallback_tested_at IS NULL)),
    CONSTRAINT removal_plans_start CHECK (started_at IS NULL OR repository_id IS NULL
        OR num_nonnulls(writers_ended_at, generation_before, fallback_tested_at) = 3),
    CONSTRAINT removal_plans_order CHECK ((forgotten_at IS NULL OR coalesce(forgotten_at >= started_at, false))
        AND (pruned_at IS NULL OR coalesce(pruned_at >= forgotten_at, false))),
    CONSTRAINT removal_plans_end CHECK (ended_at IS NULL
        OR (started_at IS NULL AND stopped_because IS NOT NULL)
        OR (forgotten_at IS NOT NULL AND (repository_id IS NULL
            OR coalesce(data_check_started_at >= pruned_at AND generation_after > generation_before
                AND data_check_id IS NOT NULL, false)))),
    FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id),
    FOREIGN KEY (integration_id, organization_id) REFERENCES integrations (id, organization_id),
    FOREIGN KEY (policy_id, organization_id) REFERENCES policies (id, organization_id),
    FOREIGN KEY (approval_id, organization_id) REFERENCES approvals (id, organization_id),
    FOREIGN KEY (repository_id, generation_before) REFERENCES inventory_generations (repository_id, number),
    FOREIGN KEY (repository_id, generation_after) REFERENCES inventory_generations (repository_id, number),
    FOREIGN KEY (data_check_id, organization_id, place_id, data_check_started_at)
        REFERENCES checks (id, organization_id, place_id, started_at),
    CONSTRAINT removal_plans_full_check FOREIGN KEY (data_check_id, data_check_level, data_check_passed)
        REFERENCES checks (id, level, passed),
    UNIQUE (id, organization_id),
    UNIQUE (id, organization_id, place_id)
);
ALTER TABLE reservations ADD CONSTRAINT reservations_plan FOREIGN KEY (plan_id, organization_id)
    REFERENCES removal_plans (id, organization_id);
CREATE UNIQUE INDEX removal_plans_open_key ON removal_plans (place_id) WHERE ended_at IS NULL;
ALTER TABLE jobs ADD CONSTRAINT jobs_removal_plan FOREIGN KEY (removal_plan_id, organization_id, place_id)
    REFERENCES removal_plans (id, organization_id, place_id);

CREATE TABLE removal_items (
    plan_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    place_id uuid NOT NULL,
    recovery_point_id uuid NOT NULL,
    resource_id uuid NOT NULL,
    external_id text NOT NULL,
    received_at timestamptz NOT NULL,
    result text,
    PRIMARY KEY (plan_id, recovery_point_id),
    CONSTRAINT removal_items_result CHECK (result IN ('removed', 'kept')),
    FOREIGN KEY (plan_id, organization_id, place_id) REFERENCES removal_plans (id, organization_id, place_id),
    CONSTRAINT removal_items_point FOREIGN KEY (
        recovery_point_id, organization_id, place_id, resource_id, external_id, received_at)
        REFERENCES recovery_points (id, organization_id, place_id, resource_id, external_id, received_at)
);
CREATE UNIQUE INDEX removal_items_open_key ON removal_items (recovery_point_id)
    WHERE result IS DISTINCT FROM 'kept';
ALTER TABLE recovery_points ADD CONSTRAINT recovery_points_removal FOREIGN KEY (removed_by_plan, id)
    REFERENCES removal_items (plan_id, recovery_point_id);

CREATE FUNCTION plan_in_order() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.repository_id IS NOT NULL AND ((NEW.started_at IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM inventory_generations g WHERE g.repository_id = NEW.repository_id
          AND g.number = NEW.generation_before AND g.state = 'published'))
        OR (NEW.ended_at IS NOT NULL AND NEW.pruned_at IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM inventory_generations g WHERE g.repository_id = NEW.repository_id
          AND g.number = NEW.generation_after AND g.state = 'published' AND g.started_at >= NEW.pruned_at))) THEN
        RAISE EXCEPTION 'the inventory is not published' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER removal_plans_in_order BEFORE UPDATE ON removal_plans
    FOR EACH ROW EXECUTE FUNCTION plan_in_order();

CREATE FUNCTION plan_takes_its_place(plan uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    g removal_plans;
BEGIN
    SELECT * INTO STRICT g FROM removal_plans x WHERE x.id = plan AND x.ended_at IS NULL;
    PERFORM 1 FROM repositories r WHERE r.id = g.repository_id FOR NO KEY UPDATE;
    INSERT INTO reservations (organization_id, subject, mode, plan_id)
    VALUES (g.organization_id, coalesce(g.repository_id,
        (SELECT i.server_id FROM integrations i WHERE i.id = g.integration_id))::text, 'exclusive', g.id);
END $$;

CREATE FUNCTION plan_keeps_its_place() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM removal_plans g WHERE g.id = NEW.plan_id AND g.ended_at IS NULL) THEN
        RAISE EXCEPTION 'the plan has not ended' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER reservations_of_plans BEFORE UPDATE OF released_at ON reservations
    FOR EACH ROW WHEN (NEW.released_at IS NOT NULL) EXECUTE FUNCTION plan_keeps_its_place();

CREATE FUNCTION plan_digest(plan uuid) RETURNS bytea LANGUAGE sql STABLE AS $$
    SELECT sha256(convert_to(concat_ws(E'\n', g.id, g.reason, g.policy_id, g.policy_version,
        (SELECT string_agg(concat_ws(' ', i.recovery_point_id, i.external_id), E'\n' ORDER BY i.recovery_point_id)
         FROM removal_items i WHERE i.plan_id = g.id)), 'UTF8'))
    FROM removal_plans g WHERE g.id = plan
$$;

CREATE FUNCTION removal_problems(plan uuid) RETURNS TABLE (resource_id uuid, problem text)
LANGUAGE sql STABLE AS $$
    WITH affected AS (
        SELECT DISTINCT r.id, r.minimum_good FROM removal_items i JOIN resources r ON r.id = i.resource_id
        WHERE i.plan_id = plan
    ), points AS (
        SELECT e.*, i.recovery_point_id IS NULL AS stays
        FROM affected a
        JOIN recovery_point_evidence e ON e.resource_id = a.id AND e.created
        LEFT JOIN removal_items i ON i.recovery_point_id = e.id AND i.result IS DISTINCT FROM 'kept'
    )
    SELECT i.resource_id, 'hold' FROM removal_items i JOIN holds h ON h.recovery_point_id = i.recovery_point_id
    WHERE i.plan_id = plan AND h.released_at IS NULL
    UNION
    SELECT a.id, 'anomaly' FROM affected a JOIN alerts l ON l.subject_id = a.id
    WHERE l.stops_retention AND l.ended_at IS NULL
    UNION
    SELECT a.id, 'policy' FROM affected a, removal_plans g JOIN policies y ON y.id = g.policy_id
    WHERE g.id = plan AND y.version <> g.policy_version
    UNION
    SELECT a.id, 'batch' FROM affected a, removal_plans g
    WHERE g.id = plan AND g.integration_id IS NOT NULL
      AND (SELECT count(*) FROM removal_items i WHERE i.plan_id = plan) > 1
    UNION
    SELECT a.id, s.name
    FROM affected a
    CROSS JOIN (VALUES ('present', 1), ('successful', 1), ('verified', 1), ('tested', 0)) AS s (name, at_least)
    LEFT JOIN points p ON p.resource_id = a.id AND (s.name = 'present' OR p.complete)
        AND (s.name <> 'verified' OR p.integrity_verified) AND (s.name <> 'tested' OR p.restore_tested)
    WHERE NOT EXISTS (SELECT 1 FROM removal_plans g WHERE g.id = plan AND g.reason = 'give_up')
    GROUP BY a.id, a.minimum_good, s.name, s.at_least
    HAVING count(*) FILTER (WHERE p.stays) < greatest(s.at_least, least(a.minimum_good, count(p.id)))
        OR NOT coalesce((array_agg(p.stays ORDER BY p.received_at DESC NULLS LAST))[1], true)
$$;

CREATE FUNCTION lock_resources(ids uuid[]) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF current_setting('transaction_isolation') <> 'read committed' THEN
        RAISE EXCEPTION 'this change needs read committed' USING ERRCODE = 'invalid_transaction_state';
    END IF;
    PERFORM 1 FROM resources r WHERE r.id = ANY (ids) ORDER BY r.id FOR UPDATE;
END $$;

CREATE FUNCTION removal_keeps_good_copies() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    found_problem text;
BEGIN
    PERFORM lock_resources(ARRAY(SELECT resource_id FROM added));
    IF EXISTS (SELECT 1 FROM removal_plans g JOIN added a ON a.plan_id = g.id WHERE g.started_at IS NOT NULL) THEN
        RAISE EXCEPTION 'the removal has already begun' USING ERRCODE = 'restrict_violation';
    END IF;
    SELECT string_agg(DISTINCT p.problem, ', ') INTO found_problem
    FROM (SELECT DISTINCT plan_id FROM added) a CROSS JOIN LATERAL removal_problems(a.plan_id) p;
    IF found_problem IS NOT NULL THEN
        RAISE EXCEPTION 'removal refused: %', found_problem USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NULL;
END $$;
CREATE TRIGGER removal_items_checked AFTER INSERT ON removal_items REFERENCING NEW TABLE AS added
    FOR EACH STATEMENT EXECUTE FUNCTION removal_keeps_good_copies();

CREATE FUNCTION removal_item_stays() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' OR OLD.result IS NOT NULL OR (NEW.plan_id, NEW.recovery_point_id, NEW.external_id)
        IS DISTINCT FROM (OLD.plan_id, OLD.recovery_point_id, OLD.external_id) THEN
        RAISE EXCEPTION 'a removal never changes' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER removal_items_stay BEFORE UPDATE OR DELETE ON removal_items
    FOR EACH ROW EXECUTE FUNCTION removal_item_stays();

CREATE FUNCTION hold_in_time() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM lock_resources(ARRAY(SELECT resource_id FROM recovery_points WHERE id = NEW.recovery_point_id));
    IF EXISTS (
        SELECT 1 FROM removal_items i JOIN removal_plans g ON g.id = i.plan_id
        WHERE i.recovery_point_id = NEW.recovery_point_id AND i.result IS DISTINCT FROM 'kept'
          AND g.started_at IS NOT NULL) THEN
        RAISE EXCEPTION 'the removal has already begun' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER holds_in_time BEFORE INSERT ON holds FOR EACH ROW EXECUTE FUNCTION hold_in_time();
```

- **Nothing deletes a recovery point without a row in `removal_items`:** one click, retention, a machine that is given up, and a snapshot in PBS. A row has the full ID and the time of receipt, never a rule. A foreign key compares both with the recovery point.
- **The whole batch is judged, with everything that other plans will still remove.** The trigger locks the resources first, always in the same order. So of two plans that would each leave one good copy and together none, the second is refused, also when they run at the same time for different repositories.
- **Four sets are counted separately:** present, successful, verified and tested. In each, the newest stays, and so do at least `minimum_good`, or all when there are fewer. At least one successful and verified copy must stay, so nothing is removed while nothing has been verified. Only `give_up` with an approval can go below. Holds and open anomalies stop every plan.
- **A plan is one row from the first check to the last.** `forget` and `prune` are jobs of the same plan, each once. The order is part of the table: no start without ended writers, a **published** inventory and a fallback that was tested. No end without an inventory that began after the prune and was published and read back, and a check of all data that began after the prune and passed. Each place has one open plan.
- **A plan takes its place first and gives it back last.** `plan_takes_its_place` waits until nothing else runs there, closes the repository for new writers, and holds it between the steps too. Only then are the remaining accesses ended, and `writers_ended_at` is set when the last one has.
- **In PBS a plan is one snapshot that a person has chosen.** Retention and batches are refused there.
- **An approval names the plan by its digest,** calculated from the items, the reason and the version of the policy at the moment of the use.
- A plan that has started cannot be stopped as "nothing happened". It stays open, and its places stay reserved, until the result is known.
- A hold before the start wins, and the plan stops at the start. A hold after the start is refused with this message.

## Taking a job

```sql
CREATE FUNCTION job_places(j jobs) RETURNS TABLE (subject text, mode text) LANGUAGE sql STABLE AS $$
    SELECT x.subject, x.mode FROM (VALUES
        (CASE WHEN j.removal_plan_id IS NULL THEN j.repository_id::text END,
            CASE WHEN j.kind = 'create_repository' THEN 'exclusive' ELSE 'shared' END),
        (CASE WHEN j.removal_plan_id IS NULL THEN (
            SELECT i.server_id::text FROM integrations i WHERE i.id = j.integration_id) END, 'shared'),
        (j.writes_to, 'exclusive')) AS x (subject, mode)
    WHERE x.subject IS NOT NULL
$$;

CREATE FUNCTION claim_job(claiming_worker uuid, claiming_agent uuid, lease interval)
RETURNS TABLE (attempt_id uuid, job_id uuid, instructions jsonb) LANGUAGE plpgsql AS $$
DECLARE
    w workers;
    j jobs;
    attempt uuid;
    refused boolean := false;
BEGIN
    SELECT * INTO w FROM workers x
    WHERE x.id = claiming_worker AND x.revoked_at IS NULL AND x.isolation_tested_at IS NOT NULL;
    SELECT q.* INTO j FROM jobs q
    WHERE q.state = 'queued' AND q.attempts_left > 0
      AND q.planned_for <= now() AND coalesce(q.not_after > now(), true)
      AND CASE q.runner
          WHEN 'agent' THEN q.agent_id = claiming_agent
              AND EXISTS (SELECT 1 FROM agents a WHERE a.id = q.agent_id AND a.state = 'active')
          ELSE q.zone = w.zone AND q.operation = ANY (w.abilities)
              AND (w.organization_id = q.organization_id OR (w.pool = 'shared' AND EXISTS (
                  SELECT 1 FROM shared_pool_members m
                  WHERE m.organization_id = q.organization_id AND m.ended_at IS NULL))) END
      AND (q.storage_identity IS DISTINCT FROM 'writer' OR q.runner = 'worker' OR EXISTS (
          SELECT 1 FROM writer_accesses a WHERE a.repository_id = q.repository_id AND a.agent_id = q.agent_id
            AND a.state = 'current' AND a.expires_at > now()))
      AND NOT EXISTS (
          SELECT 1 FROM repositories r JOIN storages s ON s.id = r.storage_id
          JOIN bucket_owners b ON b.id = s.bucket_owner_id
          WHERE r.id = q.repository_id AND num_nonnulls(b.conflict_since, s.removed_at) > 0)
      AND (q.integration_id IS NULL OR EXISTS (
          SELECT 1 FROM integration_credentials c
          WHERE c.integration_id = q.integration_id AND c.mode = q.integration_mode AND c.enabled
            AND coalesce(c.expires_at > now(), true)))
      AND ((q.kind IN ('inventory', 'discover') AND coalesce(q.integration_mode, 'read') = 'read') OR EXISTS (
          SELECT 1 FROM operation_tests t
          LEFT JOIN integrations i ON i.id = q.integration_id
          LEFT JOIN integration_servers v ON v.id = i.server_id
          WHERE t.operation = q.operation AND (t.product, t.product_version) = (coalesce(v.kind, 'restic'),
              CASE WHEN i.id IS NOT NULL THEN v.product_version WHEN q.runner = 'worker' THEN w.engine_version
              ELSE (SELECT a.engine_version FROM agents a WHERE a.id = q.agent_id) END)))
      AND (q.removal_plan_id IS NULL OR (EXISTS (
          SELECT 1 FROM reservations v WHERE v.plan_id = q.removal_plan_id AND v.released_at IS NULL)
          AND NOT EXISTS (
          SELECT 1 FROM jobs k JOIN job_attempts a ON a.job_id = k.id
          WHERE k.removal_plan_id = q.removal_plan_id AND coalesce(a.outcome, 'lost') = 'lost')))
      AND (q.kind NOT IN ('forget', 'prune') OR q.repository_id IS NULL OR NOT EXISTS (
          SELECT 1 FROM writer_accesses a WHERE a.repository_id = q.repository_id AND a.state <> 'ended'))
      AND NOT EXISTS (
          SELECT 1 FROM job_places(q) x JOIN reservations v ON v.subject = x.subject
          WHERE v.released_at IS NULL AND 'exclusive' IN (x.mode, v.mode))
    ORDER BY q.priority DESC, q.planned_for
    LIMIT 1
    FOR UPDATE OF q SKIP LOCKED;
    IF NOT FOUND THEN
        RETURN;
    END IF;

    IF j.kind = 'forget' THEN
        PERFORM lock_resources(ARRAY(SELECT i.resource_id FROM removal_items i WHERE i.plan_id = j.removal_plan_id));
        refused := EXISTS (SELECT 1 FROM removal_problems(j.removal_plan_id)) OR EXISTS (
            SELECT 1 FROM removal_plans g WHERE g.id = j.removal_plan_id AND g.approval_id IS DISTINCT FROM j.approval_id);
    ELSIF j.kind = 'prune' THEN
        refused := NOT EXISTS (SELECT 1 FROM removal_plans g
            WHERE g.id = j.removal_plan_id AND g.forgotten_at IS NOT NULL AND g.pruned_at IS NULL);
    END IF;
    IF refused
        OR (j.grant_id IS NOT NULL AND NOT use_grant(j.grant_id, j.ordered_by_id,
            CASE j.kind WHEN 'download' THEN 'release_contents' ELSE 'restore_new' END,
            (SELECT p.resource_id FROM recovery_points p WHERE p.id = j.recovery_point_id),
            to_jsonb(coalesce(j.writes_to, j.kind))))
        OR (j.approval_id IS NOT NULL AND NOT use_approval(j.approval_id,
            CASE WHEN j.removal_plan_id IS NULL THEN j.change_sha256 ELSE plan_digest(j.removal_plan_id) END)) THEN
        UPDATE jobs SET state = 'failed', finished_at = now() WHERE id = j.id;
        RETURN;
    END IF;

    UPDATE jobs SET state = 'running', attempts_left = attempts_left - 1 WHERE id = j.id;
    INSERT INTO job_attempts (job_id, organization_id, job_kind, runner, place_id, number,
        agent_id, worker_id, worker_pool, lease_until)
    SELECT j.id, j.organization_id, j.kind, j.runner, j.place_id,
        1 + (SELECT count(*) FROM job_attempts a WHERE a.job_id = j.id),
        j.agent_id, w.id, w.pool, now() + lease
    RETURNING id INTO attempt;
    INSERT INTO reservations (organization_id, subject, mode, attempt_id)
    SELECT j.organization_id, x.subject, x.mode, attempt FROM job_places(j) x;
    IF j.kind IN ('forget', 'prune') THEN
        UPDATE repositories SET rewritten_at = clock_timestamp() WHERE id = j.repository_id;
    END IF;
    IF j.kind = 'forget' THEN
        UPDATE removal_plans SET started_at = clock_timestamp() WHERE id = j.removal_plan_id;
        j.instructions := jsonb_build_object('snapshots', (
            SELECT jsonb_agg(i.external_id ORDER BY i.external_id) FROM removal_items i WHERE i.plan_id = j.removal_plan_id));
    END IF;
    RETURN QUERY SELECT attempt, j.id, j.instructions;
END $$;
```

- **The caller is the certificate, not a value of the request.** Ark passes the ID that belongs to the certificate of the connection. An agent passes no worker and a worker no agent.
- **One transaction decides everything** and only then are the instructions sent: organization or allowed shared pool, zone, ability, the machine of the job, the writer credential, the switch and test of the operation, reservations, the approval and, before a removal, all rules of [Removing](#removing) again. The rights of the person or key that ordered the job are checked in the same transaction by the code, because they are in Parcel's tables.
- `abilities` of a worker and `operation` of a job use the same words, such as `restic.check` or `pbs.snapshot.delete`.
- **Everything except reading metadata runs only where its exact operation passed its tests** for this version of restic, PBS or PVE. Reading contents counts as an operation. The only jobs without this rule are inventories and discovery with the read-only token. `operation_tests` comes with a release of Ark. Today it has no row.
- **A job without attempts left is never given out,** and each step of a removal exists once. A step whose worker was lost stops its plan until a person has looked.
- **The IDs for `forget` come from the locked items of the plan,** not from the job.
- When two servers reserve the same place in the same moment, one insert fails and its whole transaction is undone. That server asks again.
- Results are accepted only from the runner of the attempt, over the same certificate, and only while the attempt is open.

## Restores and recovery plans

```sql
CREATE TABLE restores (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    job_id uuid NOT NULL UNIQUE,
    recovery_point_id uuid NOT NULL,
    selection jsonb NOT NULL DEFAULT '{}',
    destination_kind text NOT NULL,
    destination jsonb NOT NULL,
    replaces_existing boolean NOT NULL DEFAULT false,
    confirmed_text text,
    reviewed_by uuid REFERENCES users (id),
    reviewed_at timestamptz,
    preview jsonb,
    report jsonb,
    CONSTRAINT restores_destination CHECK (destination_kind IN (
        'new_directory', 'original_path', 'new_guest', 'replace_guest', 'new_namespace', 'replace_namespace',
        'new_database', 'replace_database', 'download', 'temporary')),
    CONSTRAINT restores_replacing CHECK (replaces_existing
        = (destination_kind IN ('original_path', 'replace_guest', 'replace_namespace', 'replace_database'))),
    CONSTRAINT restores_confirmed CHECK (NOT replaces_existing OR confirmed_text IS NOT NULL),
    CONSTRAINT restores_reviewed CHECK (num_nonnulls(reviewed_by, reviewed_at) = 2 OR destination_kind NOT IN (
        'new_namespace', 'replace_namespace', 'new_database', 'replace_database')),
    FOREIGN KEY (job_id, recovery_point_id) REFERENCES jobs (id, recovery_point_id),
    FOREIGN KEY (recovery_point_id, organization_id) REFERENCES recovery_points (id, organization_id)
);

CREATE TABLE recovery_plans (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    name text NOT NULL,
    rto_seconds integer,
    drill_days integer,
    runbook text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    UNIQUE (id, organization_id)
);

CREATE TABLE recovery_plan_steps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    plan_id uuid NOT NULL,
    resource_id uuid,
    title text NOT NULL,
    destination jsonb NOT NULL DEFAULT '{}',
    test jsonb NOT NULL DEFAULT '{}',
    after_steps uuid[] NOT NULL DEFAULT '{}',
    FOREIGN KEY (plan_id, organization_id) REFERENCES recovery_plans (id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (resource_id, organization_id) REFERENCES resources (id, organization_id)
);

CREATE TABLE recovery_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    plan_id uuid NOT NULL,
    plan_version integer NOT NULL,
    drill boolean NOT NULL,
    started_by uuid REFERENCES users (id) ON DELETE SET NULL,
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    outcome text,
    report jsonb NOT NULL DEFAULT '{}',
    CONSTRAINT recovery_runs_outcome CHECK (outcome IN ('succeeded', 'partial', 'failed', 'cancelled')),
    FOREIGN KEY (plan_id, organization_id) REFERENCES recovery_plans (id, organization_id)
);
```

- A destination that replaces something cannot be stored without the confirmation. The approval belongs to the job.
- **`temporary` is the default for databases and clusters:** a server or cluster of its own that is thrown away. A new database or namespace on an existing system is not isolated, so the database refuses it without a review. The row holds one recovery point and one destination, so the review is valid for exactly these.
- `after_steps` gives the order of a plan. The code refuses circles.

## Checked

The same run as for [Phase 1](data-model.md#checked), on PostgreSQL [16.16](replay/results/postgres-16.md) and [18.7](replay/results/postgres-18.md). The parts are named after the findings of the reviews.

| Part | Cases | Differences |
| --- | --- | --- |
| B1 Access of machines, buckets | 17 | 0 |
| B2 Evidence for a recovery point | 45 | 0 |
| B3 Removing | 57 | 0 |
| B4 Kit and locks | 28 | 0 |
| B5 Approvals and grants | 48 | 0 |
| B6 Proxmox | 17 | 0 |
| P1 to P16 of [review 3](../design/reviews/astra-threat-model-review-3.md#independent-database-checks) | 23 | 0 |
| Other | 4 | 0 |
| Two connections, P17 among them | 10 | 0 |

**The safe answer is the expected one.** Earlier versions had written the answer of the schema beside some cases, and so confirmed its mistakes. P10 was such a case: retention in a PBS was "accepted". It is now refused.

**What this does not show**

- That the list of wrong answers is complete. Three reviews found new ones each time.
- Anything about Ark, restic, a provider or a Proxmox. The rows are invented, and a row that says "tested" is not a test.
- Behaviour under many connections. Ten cases use two, the others one.

So it opens no [gate](../security/threat-model.md#later-phase-gates).

## Left open

| Question | Phase |
| --- | --- |
| Partitions for `job_messages`, `recovery_points` and `repository_objects`, when real numbers exist. The last one has about 65,500 rows for each TiB | 6 |
| Speed of the views for evidence and locks with real numbers. They calculate everything on each read | 2 and 5, with the parts that use them |
| File lists for search over all recovery points. Until then `restic ls` is asked for one at a time | 5 |
