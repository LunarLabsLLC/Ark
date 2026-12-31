ALTER TABLE audit_events
    DROP CONSTRAINT audit_events_actor_type,
    ADD CONSTRAINT audit_events_actor_type CHECK (actor_type IN ('user', 'service_account', 'operator', 'agent', 'unknown'));

CREATE TABLE agents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    project_id uuid NOT NULL,
    name text NOT NULL,
    state text NOT NULL DEFAULT 'created',
    key_sha256 bytea,
    certificate_expires_at timestamptz,
    connection_sha256 bytea,
    previous_connection_sha256 bytea,
    confirmed_by uuid REFERENCES users (id),
    confirmed_at timestamptz,
    last_order bigint NOT NULL DEFAULT 0,
    last_report bigint NOT NULL DEFAULT 0,
    heartbeat jsonb,
    inventory jsonb,
    inventory_at timestamptz,
    last_seen_at timestamptz,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agents_name CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT agents_state CHECK (state IN ('created', 'waiting', 'active', 'stopped', 'revoked')),
    CONSTRAINT agents_enrolled CHECK (state IN ('created', 'revoked') OR num_nonnulls(key_sha256, certificate_expires_at, connection_sha256) = 3),
    CONSTRAINT agents_confirmed CHECK (num_nonnulls(confirmed_by, confirmed_at) <> 1 AND (confirmed_by IS NULL AND state <> 'active' OR confirmed_by IS NOT NULL AND state NOT IN ('created', 'waiting'))),
    CONSTRAINT agents_inventory CHECK ((inventory IS NULL) = (inventory_at IS NULL)),
    FOREIGN KEY (project_id, organization_id) REFERENCES projects (id, organization_id),
    UNIQUE (id, organization_id)
);
CREATE UNIQUE INDEX agents_name_key ON agents (project_id, name) WHERE state <> 'revoked';
CREATE INDEX agents_organization_idx ON agents (organization_id, created_at, id);
CREATE TRIGGER agents_stay BEFORE UPDATE ON agents FOR EACH ROW
    WHEN (OLD.state = 'revoked'
        OR (OLD.state = 'stopped' AND NEW.state NOT IN ('stopped', 'revoked') AND NEW.key_sha256 = OLD.key_sha256)
        OR (NEW.key_sha256 IS DISTINCT FROM OLD.key_sha256 AND NEW.state <> 'waiting')
        OR (NEW.state = 'created' AND OLD.state <> 'created')
        OR NEW.last_order < OLD.last_order OR NEW.last_report < OLD.last_report
        OR (NEW.id, NEW.organization_id, NEW.project_id, NEW.name, NEW.created_by, NEW.created_at)
            IS DISTINCT FROM (OLD.id, OLD.organization_id, OLD.project_id, OLD.name, OLD.created_by, OLD.created_at))
    EXECUTE FUNCTION keep_history();
CREATE TRIGGER agents_never_deleted BEFORE DELETE OR TRUNCATE ON agents
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();

CREATE TABLE agent_enrollments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    ended_at timestamptz,
    CONSTRAINT agent_enrollments_token CHECK (octet_length(token_hash) = 32),
    CONSTRAINT agent_enrollments_short CHECK (expires_at <= created_at + interval '1 hour'),
    CONSTRAINT agent_enrollments_one_end CHECK (num_nonnulls(used_at, ended_at) < 2),
    FOREIGN KEY (agent_id, organization_id) REFERENCES agents (id, organization_id)
);
CREATE UNIQUE INDEX agent_enrollments_one_open ON agent_enrollments (agent_id) WHERE used_at IS NULL AND ended_at IS NULL;
CREATE TRIGGER agent_enrollments_stay BEFORE UPDATE ON agent_enrollments FOR EACH ROW
    WHEN (num_nonnulls(OLD.used_at, OLD.ended_at) > 0
        OR (NEW.id, NEW.agent_id, NEW.organization_id, NEW.token_hash, NEW.created_by, NEW.created_at, NEW.expires_at)
            IS DISTINCT FROM (OLD.id, OLD.agent_id, OLD.organization_id, OLD.token_hash, OLD.created_by, OLD.created_at, OLD.expires_at))
    EXECUTE FUNCTION keep_history();
CREATE TRIGGER agent_enrollments_never_deleted BEFORE DELETE OR TRUNCATE ON agent_enrollments
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();

CREATE TABLE agent_orders (
    agent_id uuid NOT NULL,
    organization_id uuid NOT NULL,
    number bigint NOT NULL,
    kind text NOT NULL,
    ordered_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '1 day',
    confirmed_at timestamptz,
    outcome text,
    reason text,
    ended_at timestamptz,
    PRIMARY KEY (agent_id, number),
    CONSTRAINT agent_orders_kind CHECK (kind IN ('inventory.scan')),
    CONSTRAINT agent_orders_number CHECK (number > 0),
    CONSTRAINT agent_orders_outcome CHECK (outcome IN ('done', 'refused', 'failed', 'cancelled', 'expired')),
    CONSTRAINT agent_orders_ended CHECK ((outcome IS NULL) = (ended_at IS NULL)),
    CONSTRAINT agent_orders_reason CHECK (reason IS NULL OR outcome IN ('refused', 'failed')),
    FOREIGN KEY (agent_id, organization_id) REFERENCES agents (id, organization_id)
);
CREATE UNIQUE INDEX agent_orders_one_scan ON agent_orders (agent_id) WHERE kind = 'inventory.scan' AND outcome IS NULL;
CREATE INDEX agent_orders_expires_idx ON agent_orders (expires_at) WHERE outcome IS NULL AND confirmed_at IS NULL;
CREATE TRIGGER agent_orders_stay BEFORE UPDATE ON agent_orders FOR EACH ROW
    WHEN (OLD.outcome IS NOT NULL
        OR (NEW.agent_id, NEW.organization_id, NEW.number, NEW.kind, NEW.ordered_by, NEW.created_at, NEW.expires_at)
            IS DISTINCT FROM (OLD.agent_id, OLD.organization_id, OLD.number, OLD.kind, OLD.ordered_by, OLD.created_at, OLD.expires_at))
    EXECUTE FUNCTION keep_history();
CREATE TRIGGER agent_orders_never_deleted BEFORE DELETE OR TRUNCATE ON agent_orders
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();
