CREATE FUNCTION u(name text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT md5(name)::uuid $$;
CREATE FUNCTION h(name text) RETURNS text LANGUAGE sql IMMUTABLE AS $$ SELECT encode(sha256(name::bytea), 'hex') $$;

CREATE FUNCTION ran(job text, kind text, place uuid, worker text, outcome text, point text DEFAULT NULL,
    age interval DEFAULT '0')
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    org uuid := coalesce((SELECT organization_id FROM repositories WHERE id = place),
        (SELECT organization_id FROM integrations WHERE id = place));
    repository boolean := EXISTS (SELECT 1 FROM repositories WHERE id = place);
BEGIN
    INSERT INTO jobs (id, organization_id, kind, operation, state, finished_at, runner, zone, storage_identity,
        integration_mode, recovery_point_id, repository_id, integration_id, writes_to, run_key, instructions, ordered_by_type)
    VALUES (u(job), org, kind, CASE WHEN repository THEN 'restic.' ELSE 'pbs.' END || kind, 'succeeded', now(), 'worker', 'default',
        CASE WHEN repository THEN CASE kind WHEN 'backup' THEN 'writer' ELSE 'reader' END END,
        CASE WHEN NOT repository THEN CASE kind WHEN 'inventory' THEN 'read' WHEN 'check' THEN 'verify' ELSE 'read_contents' END END, u(point),
        CASE WHEN repository THEN place END, CASE WHEN NOT repository THEN place END,
        CASE WHEN kind = 'restore_test' THEN 'scratch:' || job END, job, '{}', 'planner');
    INSERT INTO job_attempts (id, job_id, organization_id, job_kind, runner, place_id, number, worker_id,
        worker_pool, lease_until, started_at, finished_at, outcome)
    SELECT u(job || ' try'), u(job), org, kind, 'worker', place, 1, w.id, w.pool, now(), now() - age, greatest(now(), now() - age), outcome
    FROM workers w WHERE w.id = u(worker);
END $$;

CREATE FUNCTION point(label text, place uuid, resource text, age interval, complete boolean DEFAULT true)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO recovery_points (id, organization_id, project_id, resource_id, repository_id, integration_id,
        external_id, state, complete, claimed_at, received_at, confirmed_at, confirmed_by_job, confirmed_by_attempt)
    SELECT u(label), r.organization_id, r.project_id, r.id,
        (SELECT id FROM repositories WHERE id = place), (SELECT id FROM integrations WHERE id = place),
        h(label), 'present', complete, now(), now() - age, now(), u('listing ' || place), u('listing ' || place || ' try')
    FROM resources r WHERE r.id = u(resource);
$$;

CREATE FUNCTION checked(name text, place uuid, level text, passed boolean, age interval, points text[])
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    org uuid := coalesce((SELECT organization_id FROM repositories WHERE id = place),
        (SELECT organization_id FROM integrations WHERE id = place));
BEGIN
    PERFORM ran(name, CASE WHEN level = 'restore' THEN 'restore_test' ELSE 'check' END, place, 'worker a', 'succeeded',
        CASE WHEN level = 'restore' THEN points[1] END, age);
    INSERT INTO checks (id, organization_id, place_id, job_id, attempt_id, level, tested_point_id, method,
        engine_version, parts_expected, parts_read, items_expected, items_equal, passed, started_at, finished_at)
    VALUES (u(name), org, place, u(name), u(name || ' try'), level, CASE WHEN level = 'restore' THEN u(points[1]) END,
        'restic', '0.20.0', 10, 10, 5, 5, passed, now() - age, now() - age);
    INSERT INTO check_subjects (check_id, organization_id, place_id, level, recovery_point_id, received_at, check_started_at)
    SELECT u(name), org, place, level, p.id, p.received_at, now() - age
    FROM recovery_points p WHERE p.id IN (SELECT u(x) FROM unnest(points) x);
END $$;

CREATE FUNCTION plan(name text, place uuid, reason text, points text[]) RETURNS void LANGUAGE sql AS $$
    INSERT INTO removal_plans (id, organization_id, repository_id, integration_id, reason, policy_id, policy_version, approval_id, ordered_by)
    SELECT u(name), u('org a'), (SELECT id FROM repositories WHERE id = place), (SELECT id FROM integrations WHERE id = place),
        reason, CASE WHEN reason = 'retention' THEN u('policy a') END, CASE WHEN reason = 'retention' THEN 1 END,
        CASE WHEN reason = 'give_up' THEN u('approval') END, CASE WHEN reason <> 'retention' THEN u('requester') END;
    INSERT INTO removal_items (plan_id, organization_id, place_id, recovery_point_id, resource_id, external_id, received_at)
    SELECT u(name), p.organization_id, p.place_id, p.id, p.resource_id, p.external_id, p.received_at
    FROM recovery_points p WHERE p.id IN (SELECT u(x) FROM unnest(points) x);
$$;

CREATE FUNCTION queue(label text, wanted text, place uuid, plan text DEFAULT NULL, point text DEFAULT NULL)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO jobs (id, organization_id, kind, operation, runner, zone, storage_identity, integration_mode,
        recovery_point_id, repository_id, integration_id, writes_to, removal_plan_id, run_key, instructions, ordered_by_type)
    SELECT u(label), coalesce(r.organization_id, i.organization_id), wanted,
        CASE WHEN r.id IS NULL THEN 'pbs.' ELSE 'restic.' END || wanted, 'worker', 'default',
        CASE WHEN r.id IS NULL THEN NULL WHEN wanted IN ('forget', 'prune', 'create_repository') THEN 'maintenance' ELSE 'reader' END,
        CASE WHEN r.id IS NULL THEN CASE wanted WHEN 'forget' THEN 'delete' WHEN 'inventory' THEN 'read' WHEN 'check' THEN 'verify' ELSE 'read_contents' END END,
        u(point), r.id, i.id, CASE WHEN wanted IN ('restore', 'restore_test') THEN 'target:' || label END, u(plan), label, '{}', 'planner'
    FROM (SELECT place) x LEFT JOIN repositories r ON r.id = place LEFT JOIN integrations i ON i.id = place;
$$;

INSERT INTO users SELECT u(n), n FROM unnest(ARRAY['requester', 'approver', 'second approver', 'other', 'operator', 'custodian']) n;
INSERT INTO organizations SELECT u(n), n FROM unnest(ARRAY['org a', 'org b']) n;
INSERT INTO projects VALUES (u('project a'), u('org a'), 'a'), (u('project b'), u('org b'), 'b');
INSERT INTO api_keys VALUES (u('key a'), u('org a'));

INSERT INTO notification_channels (id, organization_id, kind, name, sealed_settings, is_contact, independent, confirmed_at) VALUES
    (u('contact'), u('org a'), 'email', 'contact', 'x', true, true, now()),
    (u('second contact'), u('org a'), 'email', 'second', 'x', true, true, now()),
    (u('unconfirmed'), u('org a'), 'email', 'unconfirmed', 'x', true, true, NULL),
    (u('own address'), u('org a'), 'email', 'own', 'x', true, false, now()),
    (u('alerts only'), u('org a'), 'webhook', 'alerts', 'x', false, true, now());
INSERT INTO approvers (organization_id, user_id, granted_at, may_approve_from)
SELECT u('org a'), u(n), now() - interval '9 days', now() - interval '6 days' FROM unnest(ARRAY['approver', 'second approver']) n;
INSERT INTO approval_rules (organization_id, revision, mode) VALUES (u('org a'), 1, 'second_person');
INSERT INTO approvals (id, organization_id, rule_revision, mode, wait_hours, action, change, change_sha256, requested_by, requested_at,
    decided_by, decided_at, approved)
VALUES (u('approval'), u('org a'), 1, 'second_person', 72, 'x', '{}', 'digest', u('requester'), now() - interval '2 hours',
    u('approver'), now() - interval '1 hour', true);

INSERT INTO agents (id, organization_id, project_id, name, state, key_sha256, certificate_sha256,
    certificate_expires_at, fingerprint_confirmed_at, engine_version)
SELECT u(n), u('org ' || o), u('project ' || o), n, 'active', sha256(n::bytea), sha256(n::bytea), now() + interval '30 days', now(), '0.20.0'
FROM (VALUES ('machine 1', 'a'), ('machine 2', 'a'), ('machine b', 'b')) v (n, o);
INSERT INTO agent_orders (agent_id, number, kind, sealed_payload) VALUES (u('machine 1'), 1, 'schedule.set', 'x');
INSERT INTO workers (id, pool, organization_id, name, zone, abilities, engine_version, isolation_tested_at)
SELECT u(n), CASE WHEN o IS NULL THEN 'shared' ELSE 'own' END, u('org ' || o), n, 'default',
    ARRAY['restic.check', 'restic.inventory', 'restic.restore_test', 'restic.restore', 'restic.download', 'restic.forget', 'restic.prune',
        'restic.create_repository', 'pbs.inventory', 'pbs.download', 'pbs.forget', 'pbs.verify'], '0.20.0', now()
FROM (VALUES ('worker a', 'a'), ('worker b', 'b'), ('shared worker', NULL)) v (n, o);

INSERT INTO provider_addresses VALUES ('s3.one.test', 'one'), ('s3.two.test', 'two');
INSERT INTO bucket_owners (id, provider, bucket, organization_id, reserved_for) VALUES
    (u('bucket a'), 'one', 'a', u('org a'), NULL),
    (u('bucket b'), 'one', 'b', u('org b'), NULL),
    (u('bucket pbs'), 'one', 'pbs', NULL, 'pbs');
INSERT INTO storages (id, organization_id, name, kind, address, provider, bucket_owner_id, agent_path,
    writer_end_tested_at, overwrite_protection, lock_mode, lock_days, lock_tested_at, lock_claims)
VALUES (u('storage a'), u('org a'), 'a', 's3', 's3.one.test', 'one', u('bucket a'), 'direct', now(), 'versioning',
    'compliance', 30, now(), true);
INSERT INTO storages (id, organization_id, name, kind, address, provider, bucket_owner_id)
VALUES (u('storage b'), u('org b'), 'b', 's3', 's3.one.test', 'one', u('bucket b'));

INSERT INTO recovery_kits (id, organization_id, generation, sealed_password, bootstrap, custodian_id, delivered_at,
    stored_at, custodian_accepted_at)
SELECT u('kit ' || o), u('org ' || o), 1, 'x', true, u('custodian'), now(), now(), now() FROM unnest(ARRAY['a', 'b']) o;
INSERT INTO repositories (id, organization_id, project_id, storage_id, recovery_kit_id, prefix, engine_id,
    sealed_password, state, source_keys)
SELECT u(n), u('org ' || o), u('project ' || o), u('storage ' || o), u('kit ' || o), n, h(n), 'x', 'ready', k
FROM (VALUES ('repo 1', 'a', '{}'::text[]), ('repo 2', 'a', '{luks}'), ('repo b', 'b', '{}')) v (n, o, k);
INSERT INTO repository_keys (repository_id, organization_id, key_file, role, recovery_kit_id, contents, opened_at)
SELECT r.id, r.organization_id, encode(sha256(convert_to(r.prefix, 'UTF8')), 'hex'), 'recovery', r.recovery_kit_id,
    convert_to(r.prefix, 'UTF8'), now() FROM repositories r;

INSERT INTO integration_servers (id, kind, name, mode, organization_id, product_version, buckets_stated_at, buckets_stated_by) VALUES
    (u('pbs a'), 'pbs', 'a', 'dedicated', u('org a'), '4.2.16', NULL, NULL),
    (u('pbs shared'), 'pbs', 'shared', 'shared', NULL, '4.2.16', now(), u('operator'));
INSERT INTO integration_addresses VALUES ('https://pbs-a.test:8007', u('pbs a')), ('https://10.0.0.2:8007', u('pbs a')),
    ('https://pbs-shared.test:8007', u('pbs shared'));
INSERT INTO integrations (id, organization_id, project_id, kind, name, server_id, server_mode, endpoint) VALUES
    (u('pbs of a'), u('org a'), u('project a'), 'pbs', 'a', u('pbs a'), 'dedicated', 'https://pbs-a.test:8007'),
    (u('second way to pbs a'), u('org a'), u('project a'), 'pbs', 'a2', u('pbs a'), 'dedicated', 'https://10.0.0.2:8007'),
    (u('shared of a'), u('org a'), u('project a'), 'pbs', 's', u('pbs shared'), 'shared', 'https://pbs-shared.test:8007'),
    (u('shared of b'), u('org b'), u('project b'), 'pbs', 's', u('pbs shared'), 'shared', 'https://pbs-shared.test:8007');
INSERT INTO integration_scopes (server_id, datastore, namespace, integration_id, organization_id)
VALUES (u('pbs shared'), 'main', 'a', u('shared of a'), u('org a'));
INSERT INTO integration_credentials (integration_id, organization_id, server_mode, mode, sealed_secret, enabled,
    enabled_by, token_rights_read_at, user_rights_confirmed_at, user_rights_confirmed_by)
SELECT u(i), u('org a'), 'dedicated', m, 'x', true, u('operator'), now(), now(), u('operator')
FROM unnest(ARRAY['pbs of a', 'second way to pbs a']) i, unnest(ARRAY['read', 'read_contents', 'delete']) m;
INSERT INTO operation_tests
SELECT 'restic', '0.20.0', 'restic.' || o, now(), 'x'
FROM unnest(ARRAY['backup', 'check', 'restore', 'restore_test', 'download', 'create_repository']) o;

INSERT INTO resources (id, organization_id, project_id, agent_id, integration_id, kind, external_id, name) VALUES
    (u('files 1'), u('org a'), u('project a'), u('machine 1'), NULL, 'files', '/srv', 'files 1'),
    (u('files 2'), u('org a'), u('project a'), u('machine 2'), NULL, 'files', '/srv', 'files 2'),
    (u('vm 1'), u('org a'), u('project a'), NULL, u('pbs of a'), 'vm', 'vm/100', 'vm 1');
INSERT INTO policies (id, organization_id, name, schedules) VALUES (u('policy a'), u('org a'), 'a', '{0 3 * * *}');

SELECT ran('listing ' || p, 'inventory', p, 'worker a', 'succeeded') FROM unnest(ARRAY[u('repo 1'), u('repo 2'), u('pbs of a')]) p;
SELECT point('old', u('repo 1'), 'files 1', interval '3 days');
SELECT point('new', u('repo 1'), 'files 1', interval '2 days');
SELECT point('copy', u('repo 2'), 'files 1', interval '2 days 1 hour');
SELECT point('single', u('repo 1'), 'files 2', interval '2 days');
SELECT point('guest old', u('pbs of a'), 'vm 1', interval '3 days');
SELECT point('guest new', u('pbs of a'), 'vm 1', interval '2 days');
SELECT checked('full check', u('repo 1'), 'data', true, interval '1 day', ARRAY['old', 'new', 'single']);
SELECT checked('full check 2', u('repo 2'), 'data', true, interval '1 day', ARRAY['copy']);
SELECT checked('guest check', u('pbs of a'), 'data', true, interval '1 day', ARRAY['guest old', 'guest new']);

INSERT INTO inventory_generations (repository_id, organization_id, number, state, started_at, finished_at, objects,
    packs_in_indexes, manifest_sha256, published_at, receipt, receipt_read_at)
VALUES (u('repo 1'), u('org a'), 1, 'published', now() - interval '12 hours', now(), 8, 2, 'x', now(), 'r', now()),
    (u('repo 2'), u('org a'), 1, 'published', now() - interval '12 hours', now(), 0, 0, 'x', now(), 'r', now());
INSERT INTO repository_objects (repository_id, name, version_id, size_bytes, contents_sha256, contents_read_at,
    first_generation, lock_mode, locked_until, lock_read_at)
SELECT u('repo 1'), n, 'v1', 1, right(n, 64), now(), 1, 'compliance', now() + interval '30 days', now()
FROM unnest(ARRAY['snapshots/' || h('old'), 'snapshots/' || h('new'), 'snapshots/' || h('single'), 'index/' || h('i'),
    'data/' || h('d1'), 'data/' || h('d2'), 'keys/' || h('repo 1')]) n;
INSERT INTO repository_objects (repository_id, name, version_id, size_bytes, contents_sha256, contents_read_at,
    first_generation, lock_mode, locked_until, lock_read_at)
VALUES (u('repo 1'), 'config', 'v1', 1, h('config'), now(), 1, 'compliance', now() + interval '30 days', now());
UPDATE inventory_generations SET manifest_sha256 = inventory_digest(repository_id, number) WHERE repository_id = u('repo 1');
