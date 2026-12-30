ALTER TABLE audit_events
    DROP CONSTRAINT audit_events_result,
    DROP CONSTRAINT audit_events_actor_type,
    DROP CONSTRAINT audit_events_actor,
    ADD CONSTRAINT audit_events_result CHECK (result IN ('done', 'refused', 'failed', 'intent', 'unknown')),
    ADD CONSTRAINT audit_events_actor_type CHECK (actor_type IN ('user', 'service_account', 'operator', 'unknown')),
    ADD CONSTRAINT audit_events_actor CHECK ((actor_type IN ('operator', 'unknown')) = (actor_id IS NULL));
CREATE INDEX audit_events_target_idx ON audit_events (target_id, created_at DESC, id DESC);

CREATE TABLE provider_addresses (
    address text PRIMARY KEY,
    provider text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (address, provider)
);

CREATE TABLE pbs_statement (
    only_row boolean PRIMARY KEY DEFAULT true,
    stated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pbs_statement_only_row CHECK (only_row)
);

CREATE TABLE bucket_owners (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider text NOT NULL,
    bucket text NOT NULL,
    organization_id uuid REFERENCES organizations (id),
    reserved_for text,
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
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    CONSTRAINT storages_name CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT storages_kind CHECK (kind = 's3'),
    CONSTRAINT storages_prefix CHECK (prefix = '' OR (right(prefix, 1) = '/' AND left(prefix, 1) <> '/')),
    FOREIGN KEY (address, provider) REFERENCES provider_addresses (address, provider),
    FOREIGN KEY (bucket_owner_id, organization_id, provider) REFERENCES bucket_owners (id, organization_id, provider),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX storages_bucket_key ON storages (bucket_owner_id) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX storages_name_key ON storages (organization_id, lower(name)) WHERE removed_at IS NULL;
CREATE INDEX storages_created_idx ON storages (organization_id, created_at, id);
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
    can_write boolean,
    can_delete boolean,
    can_delete_versions boolean,
    tested_at timestamptz,
    expires_at timestamptz,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT storage_credentials_identity CHECK (identity IN ('reader', 'maintenance')),
    CONSTRAINT storage_credentials_state CHECK (state IN ('untested', 'current', 'previous', 'failed')),
    CONSTRAINT storage_credentials_bounds CHECK (state NOT IN ('current', 'previous') OR (tested_at IS NOT NULL
        AND can_delete_versions IS FALSE AND (identity = 'maintenance' OR (can_write IS FALSE AND can_delete IS FALSE)))),
    FOREIGN KEY (storage_id, organization_id) REFERENCES storages (id, organization_id),
    UNIQUE (id, storage_id)
);
CREATE UNIQUE INDEX storage_credentials_current_key ON storage_credentials (storage_id, identity) WHERE state = 'current';
CREATE UNIQUE INDEX storage_credentials_untested_key ON storage_credentials (storage_id, identity) WHERE state = 'untested';
CREATE INDEX storage_credentials_created_idx ON storage_credentials (storage_id, created_at DESC, id DESC);

CREATE TABLE storage_tests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    storage_id uuid NOT NULL,
    reader_id uuid NOT NULL,
    maintenance_id uuid NOT NULL,
    address text NOT NULL,
    object text NOT NULL,
    state text NOT NULL DEFAULT 'running',
    problem text,
    steps jsonb NOT NULL DEFAULT '[]',
    remains jsonb NOT NULL DEFAULT '[]',
    abilities jsonb NOT NULL DEFAULT '{}',
    started_by uuid NOT NULL REFERENCES users (id),
    started_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    request_id text NOT NULL,
    ip inet,
    CONSTRAINT storage_tests_state CHECK (state IN ('running', 'passed', 'failed', 'stopped', 'unknown')),
    CONSTRAINT storage_tests_ended CHECK ((state = 'running') = (ended_at IS NULL)),
    CONSTRAINT storage_tests_problem CHECK ((state IN ('failed', 'stopped')) = (problem IS NOT NULL)),
    FOREIGN KEY (storage_id, organization_id) REFERENCES storages (id, organization_id),
    FOREIGN KEY (reader_id, storage_id) REFERENCES storage_credentials (id, storage_id),
    FOREIGN KEY (maintenance_id, storage_id) REFERENCES storage_credentials (id, storage_id)
);
CREATE UNIQUE INDEX storage_tests_running_key ON storage_tests (storage_id) WHERE state = 'running';
CREATE INDEX storage_tests_started_idx ON storage_tests (storage_id, started_at DESC, id DESC);
CREATE INDEX storage_tests_org_started_idx ON storage_tests (organization_id, started_at);
CREATE TRIGGER storage_tests_stay BEFORE UPDATE ON storage_tests FOR EACH ROW
    WHEN (OLD.state <> 'running') EXECUTE FUNCTION keep_history();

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
