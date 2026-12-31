CREATE TABLE workers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    started_at timestamptz NOT NULL DEFAULT now(),
    gone_at timestamptz
);
CREATE TRIGGER workers_stay BEFORE UPDATE OR DELETE ON workers FOR EACH ROW
    WHEN (OLD.gone_at IS NOT NULL) EXECUTE FUNCTION keep_history();

ALTER TABLE storage_tests ADD CONSTRAINT storage_tests_id_organization_key UNIQUE (id, organization_id);

CREATE TABLE jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    kind text NOT NULL,
    state text NOT NULL DEFAULT 'queued',
    priority integer NOT NULL,
    place text NOT NULL,
    storage_test_id uuid NOT NULL,
    intent_id uuid NOT NULL REFERENCES audit_events (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    not_after timestamptz NOT NULL,
    finished_at timestamptz,
    CONSTRAINT jobs_kind CHECK (kind = 'storage_test'),
    CONSTRAINT jobs_state CHECK (state IN ('queued', 'running', 'succeeded', 'partial', 'failed', 'cancelled', 'unknown', 'expired')),
    CONSTRAINT jobs_finished CHECK ((state IN ('queued', 'running', 'unknown')) = (finished_at IS NULL)),
    CONSTRAINT jobs_storage_test_key UNIQUE (storage_test_id),
    CONSTRAINT jobs_intent_key UNIQUE (intent_id),
    FOREIGN KEY (storage_test_id, organization_id) REFERENCES storage_tests (id, organization_id),
    UNIQUE (id, organization_id)
);
CREATE INDEX jobs_queue_idx ON jobs (priority DESC, created_at, id) WHERE state = 'queued';
CREATE INDEX jobs_running_idx ON jobs (organization_id) WHERE state = 'running';
CREATE INDEX jobs_created_idx ON jobs (organization_id, created_at DESC, id DESC);
CREATE TRIGGER jobs_stay BEFORE UPDATE OR DELETE ON jobs FOR EACH ROW
    WHEN (OLD.state NOT IN ('queued', 'running')) EXECUTE FUNCTION keep_history();

CREATE TABLE job_attempts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    worker_id uuid NOT NULL REFERENCES workers (id),
    lease_until timestamptz NOT NULL,
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    outcome text,
    CONSTRAINT job_attempts_outcome CHECK (outcome IN ('succeeded', 'partial', 'failed', 'cancelled', 'lost')),
    CONSTRAINT job_attempts_finished CHECK ((outcome IS NULL) = (finished_at IS NULL)),
    CONSTRAINT job_attempts_one_try UNIQUE (job_id),
    FOREIGN KEY (job_id, organization_id) REFERENCES jobs (id, organization_id),
    UNIQUE (id, organization_id)
);
CREATE INDEX job_attempts_lease_idx ON job_attempts (lease_until) WHERE outcome IS NULL;
CREATE TRIGGER job_attempts_stay BEFORE UPDATE OR DELETE ON job_attempts FOR EACH ROW
    WHEN (OLD.outcome IS NOT NULL) EXECUTE FUNCTION keep_history();

CREATE TABLE late_results (
    attempt_id uuid PRIMARY KEY REFERENCES job_attempts (id),
    received_at timestamptz NOT NULL DEFAULT now(),
    outcome text NOT NULL,
    fields jsonb NOT NULL,
    CONSTRAINT late_results_outcome CHECK (outcome IN ('succeeded', 'partial', 'failed', 'cancelled'))
);
CREATE TRIGGER late_results_stay BEFORE UPDATE OR DELETE OR TRUNCATE ON late_results
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();

CREATE TABLE reservations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    place text NOT NULL,
    mode text NOT NULL,
    attempt_id uuid NOT NULL,
    taken_at timestamptz NOT NULL DEFAULT now(),
    stopped_how text,
    reconciled_at timestamptz,
    real_state jsonb,
    released_at timestamptz,
    CONSTRAINT reservations_mode CHECK (mode IN ('shared', 'exclusive')),
    CONSTRAINT reservations_stopped CHECK (stopped_how IN ('reported', 'process_gone')),
    CONSTRAINT reservations_reconciled CHECK ((reconciled_at IS NULL) = (real_state IS NULL)),
    CONSTRAINT reservations_released CHECK (released_at IS NULL OR num_nonnulls(stopped_how, reconciled_at) = 2),
    CONSTRAINT reservations_attempt_place_key UNIQUE (attempt_id, place),
    CONSTRAINT reservations_no_mix EXCLUDE USING gist (place WITH =, mode WITH <>) WHERE (released_at IS NULL),
    FOREIGN KEY (attempt_id, organization_id) REFERENCES job_attempts (id, organization_id)
);
CREATE UNIQUE INDEX reservations_exclusive_key ON reservations (place) WHERE released_at IS NULL AND mode = 'exclusive';
CREATE TRIGGER reservations_stay BEFORE UPDATE OR DELETE ON reservations FOR EACH ROW
    WHEN (OLD.released_at IS NOT NULL) EXECUTE FUNCTION keep_history();

WITH ended AS (
    UPDATE storage_tests SET state = 'unknown', ended_at = clock_timestamp() WHERE state = 'running'
    RETURNING id, organization_id, storage_id, object, remains, request_id, ip
)
INSERT INTO audit_events (organization_id, action, result, actor_type, actor_name, target_type, target_id, target_name, details, ip, request_id)
SELECT e.organization_id, 'storage.test_result', 'unknown', 'unknown', '', 'storage', s.id, s.name,
    jsonb_build_object('test', e.id, 'state', 'unknown', 'problem', NULL, 'object', e.object, 'left', e.remains), e.ip, e.request_id
FROM ended e JOIN storages s ON s.id = e.storage_id;
