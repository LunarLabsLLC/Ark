CREATE TABLE recovery_kits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    generation integer NOT NULL DEFAULT 1,
    sealed_password bytea NOT NULL,
    custodian_id uuid NOT NULL REFERENCES users (id),
    delivered_at timestamptz NOT NULL DEFAULT now(),
    accepted_at timestamptz,
    account_holder text,
    voided_at timestamptz,
    voided_by uuid REFERENCES users (id),
    accepted boolean NOT NULL GENERATED ALWAYS AS (accepted_at IS NOT NULL) STORED,
    CONSTRAINT recovery_kits_first_generation CHECK (generation = 1),
    CONSTRAINT recovery_kits_accepted CHECK ((accepted_at IS NULL) = (account_holder IS NULL)),
    CONSTRAINT recovery_kits_voided CHECK ((voided_at IS NULL) = (voided_by IS NULL)),
    CONSTRAINT recovery_kits_one_end CHECK (num_nonnulls(accepted_at, voided_at) < 2),
    UNIQUE (id, organization_id, accepted)
);
CREATE UNIQUE INDEX recovery_kits_one_delivery ON recovery_kits (organization_id, generation) WHERE voided_at IS NULL;
CREATE TRIGGER recovery_kits_stay BEFORE UPDATE ON recovery_kits FOR EACH ROW
    WHEN (num_nonnulls(OLD.accepted_at, OLD.voided_at) > 0
        OR (NEW.id, NEW.organization_id, NEW.generation, NEW.sealed_password, NEW.custodian_id, NEW.delivered_at)
            IS DISTINCT FROM (OLD.id, OLD.organization_id, OLD.generation, OLD.sealed_password, OLD.custodian_id, OLD.delivered_at))
    EXECUTE FUNCTION keep_history();
CREATE TRIGGER recovery_kits_never_deleted BEFORE DELETE OR TRUNCATE ON recovery_kits
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();

CREATE TABLE repositories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    storage_id uuid NOT NULL,
    recovery_kit_id uuid NOT NULL,
    kit_accepted boolean NOT NULL DEFAULT true,
    name text NOT NULL,
    engine text NOT NULL,
    format_version integer NOT NULL DEFAULT 2,
    sealed_password bytea NOT NULL,
    state text NOT NULL DEFAULT 'creating',
    problem text,
    engine_id text,
    config bytea,
    unknown_key_files text[] NOT NULL DEFAULT '{}',
    missing_key_files text[] NOT NULL DEFAULT '{}',
    key_files_checked_at timestamptz,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT repositories_needs_accepted_kit CHECK (kit_accepted),
    CONSTRAINT repositories_format CHECK (format_version = 2),
    CONSTRAINT repositories_state CHECK (state IN ('creating', 'ready', 'failed', 'cancelled', 'unknown')),
    CONSTRAINT repositories_problem CHECK ((state IN ('failed', 'cancelled')) = (problem IS NOT NULL)),
    CONSTRAINT repositories_ready CHECK ((state = 'ready') = (engine_id IS NOT NULL) AND (state = 'ready') = (config IS NOT NULL)),
    FOREIGN KEY (storage_id, organization_id) REFERENCES storages (id, organization_id),
    FOREIGN KEY (recovery_kit_id, organization_id, kit_accepted) REFERENCES recovery_kits (id, organization_id, accepted),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX repositories_place_key ON repositories (storage_id, name) WHERE state <> 'cancelled';
CREATE INDEX repositories_organization_idx ON repositories (organization_id, created_at, id);
CREATE TRIGGER repositories_stay BEFORE UPDATE ON repositories FOR EACH ROW
    WHEN (OLD.state NOT IN ('creating', 'ready')
        OR (OLD.state = 'ready' AND (NEW.state, NEW.engine_id, NEW.config) IS DISTINCT FROM (OLD.state, OLD.engine_id, OLD.config))
        OR (NEW.id, NEW.organization_id, NEW.storage_id, NEW.recovery_kit_id, NEW.name, NEW.engine, NEW.format_version, NEW.sealed_password)
            IS DISTINCT FROM (OLD.id, OLD.organization_id, OLD.storage_id, OLD.recovery_kit_id, OLD.name, OLD.engine, OLD.format_version, OLD.sealed_password))
    EXECUTE FUNCTION keep_history();
CREATE TRIGGER repositories_never_deleted BEFORE DELETE OR TRUNCATE ON repositories
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();

CREATE TABLE repository_keys (
    repository_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    key_file text NOT NULL,
    role text NOT NULL,
    contents bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repository_id, key_file),
    CONSTRAINT repository_keys_name CHECK (key_file = encode(sha256(contents), 'hex')),
    CONSTRAINT repository_keys_role CHECK (role IN ('daily', 'recovery')),
    CONSTRAINT repository_keys_one_of_each UNIQUE (repository_id, role),
    FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id)
);
CREATE TRIGGER repository_keys_stay BEFORE UPDATE OR DELETE OR TRUNCATE ON repository_keys
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();

ALTER TABLE jobs
    ALTER COLUMN storage_test_id DROP NOT NULL,
    ADD COLUMN repository_id uuid,
    DROP CONSTRAINT jobs_kind,
    ADD CONSTRAINT jobs_kind CHECK (kind IN ('storage_test', 'create_repository', 'check_key_files')),
    ADD CONSTRAINT jobs_about CHECK (num_nonnulls(storage_test_id, repository_id) = 1 AND (kind = 'storage_test') = (storage_test_id IS NOT NULL)),
    ADD FOREIGN KEY (repository_id, organization_id) REFERENCES repositories (id, organization_id);
CREATE UNIQUE INDEX jobs_one_creation ON jobs (repository_id) WHERE kind = 'create_repository';
CREATE UNIQUE INDEX jobs_one_check ON jobs (repository_id) WHERE kind = 'check_key_files' AND state IN ('queued', 'running');
