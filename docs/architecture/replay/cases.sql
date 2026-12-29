CREATE TABLE results (number serial PRIMARY KEY, part text, name text, expected text, got text);

CREATE FUNCTION replay(part text, name text, expected text, setup text, query text DEFAULT NULL)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    got text;
    place text;
BEGIN
    BEGIN
        EXECUTE setup;
        SET CONSTRAINTS ALL IMMEDIATE;
        IF query IS NULL THEN got := 'accepted'; ELSE EXECUTE query INTO got; END IF;
        RAISE EXCEPTION USING ERRCODE = 'RP000';
    EXCEPTION
        WHEN SQLSTATE 'RP000' THEN NULL;
        WHEN OTHERS THEN
            GET STACKED DIAGNOSTICS place = CONSTRAINT_NAME;
            got := 'refused: ' || coalesce(nullif(place, ''), SQLERRM);
    END;
    INSERT INTO results (part, name, expected, got) VALUES (part, name, expected, coalesce(got, 'NULL'));
END $$;

CREATE FUNCTION new_storage(bucket text, prefix text DEFAULT '', kind text DEFAULT 's3') RETURNS void LANGUAGE sql AS $$
    INSERT INTO storages (id, organization_id, name, kind, address, provider, bucket_owner_id, prefix)
    VALUES (u('new storage'), u('org a'), 'new', kind, 's3.one.test', 'one', u(bucket), prefix)
$$;
CREATE FUNCTION new_bucket(organization text) RETURNS void LANGUAGE sql AS $$
    INSERT INTO bucket_owners (id, provider, bucket, organization_id) VALUES (u('new bucket'), 'one', 'new', u(organization))
$$;
SELECT replay('Phase 1', 'storage in a recorded bucket of its own organization', 'accepted', $$SELECT new_bucket('org a'); SELECT new_storage('new bucket', 'ark/')$$);
SELECT replay('Phase 1', 'storage in a bucket of another organization', 'refused: storages_bucket_owner_id_organization_id_provider_fkey',
    $$SELECT new_bucket('org b'); SELECT new_storage('new bucket')$$);
SELECT replay('Phase 1', 'storage in a PBS bucket', 'refused: storages_bucket_owner_id_organization_id_provider_fkey', $$SELECT new_storage('bucket pbs')$$);
SELECT replay('Phase 1', 'storage in a bucket nobody recorded', 'refused: storages_bucket_owner_id_organization_id_provider_fkey', $$SELECT new_storage('unknown bucket')$$);
SELECT replay('Phase 1', 'second storage in the same bucket', 'refused: storages_bucket_key', $$SELECT new_storage('bucket a', 'other/')$$);
SELECT replay('Phase 1', 'prefix that would also open its neighbour', 'refused: storages_prefix', $$SELECT new_bucket('org a'); SELECT new_storage('new bucket', 'ark')$$);
SELECT replay('Phase 1', 'storage that is not S3', 'refused: storages_kind', $$SELECT new_bucket('org a'); SELECT new_storage('new bucket', '', 'sftp')$$);
SELECT replay('Phase 1', 'storage moved to another bucket', 'refused: storages keeps its history',
    $$SELECT new_bucket('org a'); UPDATE storages SET bucket_owner_id = u('new bucket') WHERE id = u('storage a')$$);
SELECT replay('Phase 1', 'storage given to another organization', 'refused: storages keeps its history', $$UPDATE storages SET organization_id = u('org b') WHERE id = u('storage a')$$);
SELECT replay('Phase 1', 'removed storage taken back', 'refused: storages keeps its history',
    $$UPDATE storages SET removed_at = now() WHERE id = u('storage a'); UPDATE storages SET removed_at = NULL WHERE id = u('storage a')$$);
SELECT replay('Phase 1', 'storage deleted', 'refused: storages keeps its history', $$DELETE FROM storages WHERE id = u('storage a')$$);
SELECT replay('Phase 1', 'bucket given to another organization', 'refused: bucket_owners keeps its history', $$UPDATE bucket_owners SET organization_id = u('org b') WHERE id = u('bucket a')$$);
SELECT replay('Phase 1', 'bucket given to PBS', 'refused: bucket_owners keeps its history',
    $$UPDATE bucket_owners SET organization_id = NULL, reserved_for = 'pbs' WHERE id = u('bucket a')$$);
SELECT replay('Phase 1', 'record deleted after its storage was removed', 'refused: storages_bucket_owner_id_organization_id_provider_fkey',
    $$UPDATE storages SET removed_at = now() WHERE id = u('storage a'); DELETE FROM bucket_owners WHERE id = u('bucket a')$$);
SELECT replay('Phase 1', 'record with a typing mistake deleted, no storage used it', 'accepted', $$SELECT new_bucket('org a'); DELETE FROM bucket_owners WHERE id = u('new bucket')$$);
SELECT replay('Phase 1', 'bucket without an owner', 'refused: bucket_owners_one_owner', $$INSERT INTO bucket_owners (provider, bucket) VALUES ('one', 'new')$$);
CREATE FUNCTION reader() RETURNS void LANGUAGE sql AS $$
    INSERT INTO storage_credentials (id, organization_id, storage_id, identity, state, sealed_secret, can_delete, can_delete_versions, tested_at)
    VALUES (u('reader'), u('org a'), u('storage a'), 'reader', 'current', 'sealed', false, false, now())
$$;
CREATE FUNCTION opened(organization text DEFAULT 'org a') RETURNS text LANGUAGE sql AS $$ SELECT convert_from(open_credential(u('reader'), u(organization)), 'UTF8') $$;
SELECT replay('Phase 1', 'credential of a storage opened by its organization', 'sealed', $$SELECT reader()$$, $$SELECT opened()$$);
SELECT replay('Phase 1', 'the same by another organization', 'NULL', $$SELECT reader()$$, $$SELECT opened('org b')$$);
SELECT replay('Phase 1', 'the same after PBS was found in the bucket', 'NULL', $$SELECT reader(); UPDATE bucket_owners SET conflict_since = now() WHERE id = u('bucket a')$$, $$SELECT opened()$$);
SELECT replay('Phase 1', 'the same after the storage was removed', 'NULL', $$SELECT reader(); UPDATE storages SET removed_at = now() WHERE id = u('storage a')$$, $$SELECT opened()$$);
SELECT replay('Phase 1', 'the same after the credential failed', 'NULL', $$SELECT reader(); UPDATE storage_credentials SET state = 'failed'$$, $$SELECT opened()$$);
SELECT replay('Phase 1', 'the same after its end', 'NULL', $$SELECT reader(); UPDATE storage_credentials SET expires_at = now()$$, $$SELECT opened()$$);
SELECT replay('Phase 1', 'storage at an address nobody recorded', 'refused: storages_address_provider_fkey',
    $$UPDATE storages SET address = 'alias.test' WHERE id = u('storage a')$$);
SELECT replay('Phase 1', 'storage at an address of another provider', 'refused: storages_address_provider_fkey',
    $$UPDATE storages SET address = 's3.two.test' WHERE id = u('storage a')$$);
SELECT replay('Phase 1', 'second owner for one bucket', 'refused: bucket_owners_bucket_key',
    $$INSERT INTO bucket_owners (provider, bucket, organization_id) VALUES ('one', 'a', u('org b'))$$);
SELECT replay('B1', 'direct access to a storage where overwriting has no answer', 'refused: storages_direct',
    $$UPDATE storages SET overwrite_protection = 'none' WHERE id = u('storage a')$$);
SELECT replay('B1', 'direct access where the end of a credential was never tested', 'refused: storages_direct',
    $$UPDATE storages SET writer_end_tested_at = NULL WHERE id = u('storage a')$$);
SELECT replay('Phase 1', 'reader that can delete', 'refused: storage_credentials_bounds',
    $$INSERT INTO storage_credentials (organization_id, storage_id, identity, state, sealed_secret, can_delete, can_delete_versions, tested_at)
      VALUES (u('org a'), u('storage a'), 'reader', 'current', 'x', true, false, now())$$);
SELECT replay('Phase 1', 'maintenance that can delete versions', 'refused: storage_credentials_bounds',
    $$INSERT INTO storage_credentials (organization_id, storage_id, identity, state, sealed_secret, can_delete, can_delete_versions, tested_at)
      VALUES (u('org a'), u('storage a'), 'maintenance', 'current', 'x', true, true, now())$$);
SELECT replay('Phase 1', 'second current reader of one storage', 'refused: storage_credentials_current_key',
    $$SELECT reader(); INSERT INTO storage_credentials (organization_id, storage_id, identity, state, sealed_secret, can_delete, can_delete_versions, tested_at)
      VALUES (u('org a'), u('storage a'), 'reader', 'current', 'x', false, false, now())$$);
SELECT replay('Phase 1', 'reader whose deletion test was never run', 'refused: storage_credentials_bounds',
    $$INSERT INTO storage_credentials (organization_id, storage_id, identity, state, sealed_secret, tested_at)
      VALUES (u('org a'), u('storage a'), 'reader', 'current', 'x', now())$$);

CREATE FUNCTION writer(name text, repository text, machine text, state text DEFAULT 'current', shared boolean DEFAULT false)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO writer_accesses (id, organization_id, repository_id, bucket_owner_id, prefix, account_revision, shared, agent_id, path,
        state, sealed_secret, expires_at, other_prefix_refused_at, deletion_refused_at)
    SELECT u(writer.name), r.organization_id, r.id, s.bucket_owner_id, s.prefix || r.prefix, s.account_revision, writer.shared, u(machine), 'direct',
        writer.state, 'x', now() + interval '12 hours', now(), now()
    FROM repositories r JOIN storages s ON s.id = r.storage_id WHERE r.id = u(repository)
$$;
SELECT replay('B1', 'writers for two machines in one bucket', 'accepted',
    $$SELECT writer('w1', 'repo 1', 'machine 1'); SELECT writer('w2', 'repo 2', 'machine 2')$$);
SELECT replay('B1', 'writer for a machine of another organization', 'refused: writer_accesses_agent_id_organization_id_fkey',
    $$SELECT writer('w1', 'repo 1', 'machine b')$$);
SELECT replay('B1', 'second machine in a repository that is not shared', 'refused: writer_accesses_one_machine',
    $$SELECT writer('w1', 'repo 1', 'machine 1'); SELECT writer('w2', 'repo 1', 'machine 2')$$);
SELECT replay('B1', 'calling the writer shared does not make the repository shared', 'refused: writer_accesses_repository_id_organization_id_shared_fkey',
    $$SELECT writer('w1', 'repo 1', 'machine 1', shared => true)$$);
SELECT replay('B1', 'shared repository without a name under the decision', 'refused: repositories_shared',
    $$UPDATE repositories SET shared = true WHERE id = u('repo 1')$$);
SELECT replay('B1', 'writer in use before the foreign prefix was refused', 'refused: writer_accesses_bounded',
    $$SELECT writer('w1', 'repo 1', 'machine 1'); UPDATE writer_accesses SET other_prefix_refused_at = NULL$$);
SELECT replay('B1', 'writer that lives longer than 14 days', 'refused: writer_accesses_life',
    $$SELECT writer('w1', 'repo 1', 'machine 1'); UPDATE writer_accesses SET expires_at = now() + interval '15 days'$$);
SELECT replay('B1', 'direct writer on a storage that only has the gateway', 'refused: this storage gives no such access',
    $$UPDATE storages SET agent_path = 'gateway' WHERE id = u('storage a'); SELECT writer('w1', 'repo 1', 'machine 1')$$);
SELECT replay('B1', 'new writer while PBS uses the bucket', 'refused: this storage gives no such access',
    $$UPDATE bucket_owners SET conflict_since = now() WHERE id = u('bucket a'); SELECT writer('w1', 'repo 1', 'machine 1')$$);
SELECT replay('B1', 'job of a worker while PBS uses the bucket', '0',
    $$UPDATE bucket_owners SET conflict_since = now() WHERE id = u('bucket a'); SELECT queue('job', 'check', u('repo 1'))$$,
    $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B1', 'writer called ended while its end is unproven', 'refused: writer_accesses_ended',
    $$SELECT writer('w1', 'repo 1', 'machine 1'); UPDATE writer_accesses SET state = 'ended', ended_at = now()$$);
SELECT replay('B1', 'that machine is listed as residual access', '1',
    $$SELECT writer('w1', 'repo 1', 'machine 1', 'ending')$$, $$SELECT count(*) FROM residual_writer_access$$);
SELECT replay('B1', 'writer moved to another prefix', 'refused: an access keeps its place',
    $$SELECT writer('w1', 'repo 1', 'machine 1'); UPDATE writer_accesses SET prefix = 'other/'$$);
SELECT replay('B1', 'writer issued for the account before the last change', 'refused: this storage gives no such access',
    $$SELECT writer('w1', 'repo 1', 'machine 1', 'ending'); UPDATE storages SET account_revision = 2; UPDATE writer_accesses SET state = 'current'$$);
SELECT replay('B1', 'shared PBS without the statement about its buckets', 'refused: integration_servers_shared',
    $$UPDATE integration_servers SET buckets_stated_at = NULL WHERE id = u('pbs shared')$$);

SELECT replay('B2', 'worker of organization b asks: job of a in the same zone', '0',
    $$SELECT queue('job', 'check', u('repo 1'))$$, $$SELECT count(*) FROM claim_job(u('worker b'), NULL, '2 minutes')$$);
SELECT replay('B2', 'worker of organization a asks', '1',
    $$SELECT queue('job', 'check', u('repo 1'))$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B2', 'shared worker asks, organization has not allowed the pool', '0',
    $$SELECT queue('job', 'check', u('repo 1'))$$, $$SELECT count(*) FROM claim_job(u('shared worker'), NULL, '2 minutes')$$);
SELECT replay('B2', 'shared worker asks, organization allows the pool', '1',
    $$SELECT queue('job', 'check', u('repo 1')); INSERT INTO shared_pool_members VALUES (u('org a'), u('operator'))$$,
    $$SELECT count(*) FROM claim_job(u('shared worker'), NULL, '2 minutes')$$);
SELECT replay('B2', 'worker in another zone', '0',
    $$SELECT queue('job', 'check', u('repo 1')); UPDATE workers SET zone = 'berlin'$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B2', 'worker without this ability', '0',
    $$SELECT queue('job', 'check', u('repo 1')); UPDATE workers SET abilities = '{restic.prune}'$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B2', 'worker whose isolation is not tested', '0',
    $$SELECT queue('job', 'check', u('repo 1')); UPDATE workers SET isolation_tested_at = NULL$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B2', 'an agent asks for a check', '0',
    $$SELECT queue('job', 'check', u('repo 1'))$$, $$SELECT count(*) FROM claim_job(NULL, u('machine 1'), '2 minutes')$$);

CREATE FUNCTION agent_backup(name text, machine text) RETURNS void LANGUAGE sql AS $$
    INSERT INTO jobs (id, organization_id, kind, operation, runner, agent_id, storage_identity, repository_id, run_key, instructions, ordered_by_type)
    VALUES (u(name), u('org a'), 'backup', 'restic.backup', 'agent', u(machine), 'writer', u('repo 1'), name, '{}', 'user')
$$;
SELECT replay('B2', 'backup of machine 1, machine 1 asks', '1',
    $$SELECT agent_backup('job', 'machine 1'); SELECT writer('w1', 'repo 1', 'machine 1')$$, $$SELECT count(*) FROM claim_job(NULL, u('machine 1'), '2 minutes')$$);
SELECT replay('B2', 'backup of machine 1, machine 2 asks', '0',
    $$SELECT agent_backup('job', 'machine 1'); SELECT writer('w1', 'repo 1', 'machine 1')$$, $$SELECT count(*) FROM claim_job(NULL, u('machine 2'), '2 minutes')$$);
SELECT replay('B2', 'backup of machine 1 without a current writer', '0',
    $$SELECT agent_backup('job', 'machine 1')$$, $$SELECT count(*) FROM claim_job(NULL, u('machine 1'), '2 minutes')$$);
SELECT replay('B2', 'backup of machine 1 after it was revoked', '0',
    $$SELECT agent_backup('job', 'machine 1'); SELECT writer('w1', 'repo 1', 'machine 1');
      UPDATE agents SET state = 'revoked', revoked_at = now() WHERE id = u('machine 1')$$, $$SELECT count(*) FROM claim_job(NULL, u('machine 1'), '2 minutes')$$);
SELECT replay('B2', 'attempt by another agent than the job names', 'refused: job_attempts_assigned_agent',
    $$SELECT agent_backup('job', 'machine 1');
      INSERT INTO job_attempts (job_id, organization_id, job_kind, runner, place_id, number, agent_id, lease_until)
      VALUES (u('job'), u('org a'), 'backup', 'agent', u('repo 1'), 1, u('machine 2'), now())$$);
SELECT replay('B2', 'attempt by a worker of another organization', 'refused: job_attempts_own_worker',
    $$SELECT queue('job', 'check', u('repo 1'));
      INSERT INTO job_attempts (job_id, organization_id, job_kind, runner, place_id, number, worker_id, worker_pool, lease_until)
      VALUES (u('job'), u('org a'), 'check', 'worker', u('repo 1'), 1, u('worker b'), 'own', now())$$);
SELECT replay('B2', 'attempt by a shared worker that the organization never allowed', 'refused: job_attempts_shared_worker',
    $$SELECT queue('job', 'check', u('repo 1'));
      INSERT INTO job_attempts (job_id, organization_id, job_kind, runner, place_id, number, worker_id, worker_pool, lease_until)
      VALUES (u('job'), u('org a'), 'check', 'worker', u('repo 1'), 1, u('shared worker'), 'shared', now())$$);
SELECT replay('B2', 'restore test given to an agent', 'refused: jobs_agent_kinds',
    $$SELECT queue('job', 'restore_test', u('repo 1'), NULL, 'new'); UPDATE jobs SET runner = 'agent', zone = NULL, agent_id = u('machine 1') WHERE id = u('job')$$);
SELECT replay('B2', 'job without a runner', 'refused: jobs_runner',
    $$SELECT queue('job', 'check', u('repo 1')); UPDATE jobs SET zone = NULL WHERE id = u('job')$$);
SELECT replay('B2', 'check with the maintenance identity', 'refused: jobs_identity',
    $$SELECT queue('job', 'check', u('repo 1')); UPDATE jobs SET storage_identity = 'maintenance' WHERE id = u('job')$$);
SELECT replay('B2', 'restore test with the maintenance identity', 'refused: jobs_identity',
    $$SELECT queue('job', 'restore_test', u('repo 1'), NULL, 'new'); UPDATE jobs SET storage_identity = 'maintenance' WHERE id = u('job')$$);
SELECT replay('B2', 'job for a recovery point in another repository', 'refused: jobs_recovery_point',
    $$SELECT queue('job', 'restore_test', u('repo 2'), NULL, 'new')$$);

CREATE FUNCTION add_check(name text, job text, level text, point text, read bigint DEFAULT 10, equal bigint DEFAULT 5, age interval DEFAULT '0')
RETURNS void LANGUAGE sql AS $$
    INSERT INTO checks (id, organization_id, place_id, job_id, attempt_id, level, tested_point_id, method, engine_version,
        parts_expected, parts_read, items_expected, items_equal, passed, started_at, finished_at)
    VALUES (u(name), u('org a'), u('repo 1'), u(job), u(job || ' try'), level, CASE WHEN level = 'restore' THEN u(point) END,
        'restic', '0.20.0', 10, read, 5, equal, true, now() - age, now());
    INSERT INTO check_subjects (check_id, organization_id, place_id, level, recovery_point_id, received_at, check_started_at)
    SELECT u(name), u('org a'), u('repo 1'), level, p.id, p.received_at, now() - age FROM recovery_points p WHERE p.id = u(point)
$$;
SELECT replay('B2', 'check that points to a backup job', 'refused: checks_worker_attempt',
    $$SELECT agent_backup('job', 'machine 1');
      INSERT INTO job_attempts (id, job_id, organization_id, job_kind, runner, place_id, number, agent_id, lease_until, finished_at, outcome)
      VALUES (u('job try'), u('job'), u('org a'), 'backup', 'agent', u('repo 1'), 1, u('machine 1'), now(), now(), 'succeeded'); SELECT add_check('c', 'job', 'data', 'new')$$);
SELECT replay('B2', 'check that points to an inventory job', 'refused: checks_worker_attempt',
    $$SELECT ran('job', 'inventory', u('repo 1'), 'worker a', 'succeeded'); SELECT add_check('c', 'job', 'data', 'new')$$);
SELECT replay('B2', 'check that points to a lost attempt', 'refused: checks_worker_attempt',
    $$SELECT ran('job', 'check', u('repo 1'), 'worker a', 'lost'); SELECT add_check('c', 'job', 'data', 'new')$$);
SELECT replay('B2', 'check that points to an attempt in another repository', 'refused: checks_worker_attempt',
    $$SELECT ran('job', 'check', u('repo 2'), 'worker a', 'succeeded'); SELECT add_check('c', 'job', 'data', 'new')$$);
SELECT replay('B2', 'full check that read 9 of 10 packs', 'refused: checks_all_data',
    $$SELECT ran('job', 'check', u('repo 1'), 'worker a', 'succeeded'); SELECT add_check('c', 'job', 'data', 'new', 9)$$);
SELECT replay('B2', 'full check without a number of packs', 'refused: checks_all_data',
    $$SELECT ran('job', 'check', u('repo 1'), 'worker a', 'succeeded'); SELECT add_check('c', 'job', 'data', 'new', NULL)$$);
SELECT replay('B2', 'restore test with 4 of 5 items equal', 'refused: checks_all_equal',
    $$SELECT ran('job', 'restore_test', u('repo 1'), 'worker a', 'succeeded', 'new'); SELECT add_check('c', 'job', 'restore', 'new', 10, 4)$$);
SELECT replay('B2', 'restore test recorded for another point than the job named', 'refused: checks_ordered_point',
    $$SELECT ran('job', 'restore_test', u('repo 1'), 'worker a', 'succeeded', 'new'); SELECT add_check('c', 'job', 'restore', 'old')$$);
SELECT replay('B2', 'check older than its recovery point', 'refused: check_subjects_existed',
    $$SELECT ran('job', 'check', u('repo 1'), 'worker a', 'succeeded', age => '6 days'); SELECT add_check('c', 'job', 'data', 'new', age => '5 days')$$);
SELECT replay('B2', 'changing a passed check', 'refused: checks keeps its history', $$UPDATE checks SET passed = true$$);
SELECT replay('B2', 'changing an ended attempt', 'refused: job_attempts keeps its history',
    $$UPDATE job_attempts SET outcome = 'succeeded' WHERE job_id = u('full check')$$);
SELECT replay('B2', 'result of the first worker after the job went to a second one', 'refused: job_attempts keeps its history',
    $$SELECT queue('job', 'check', u('repo 1')); UPDATE jobs SET attempts_left = 2 WHERE id = u('job');
      SELECT claim_job(u('worker a'), NULL, '2 minutes');
      UPDATE job_attempts SET outcome = 'lost', finished_at = now() WHERE job_id = u('job');
      UPDATE reservations SET stopped_how = 'process_gone', reconciled_at = now(), released_at = now();
      UPDATE jobs SET state = 'queued' WHERE id = u('job');
      INSERT INTO shared_pool_members VALUES (u('org a'), u('operator'));
      SELECT claim_job(u('shared worker'), NULL, '2 minutes');
      UPDATE job_attempts SET outcome = 'succeeded' WHERE job_id = u('job') AND number = 1$$);
SELECT replay('B2', 'present, confirmed by nobody', 'refused: recovery_points_confirmed',
    $$UPDATE recovery_points SET confirmed_by_attempt = NULL WHERE id = u('new')$$);
SELECT replay('B2', 'present, confirmed by a check instead of an inventory', 'refused: recovery_points_confirming_worker',
    $$UPDATE recovery_points SET confirmed_by_job = u('full check'), confirmed_by_attempt = u('full check try') WHERE id = u('new')$$);

CREATE FUNCTION evidence(point text) RETURNS text LANGUAGE sql AS $$
    SELECT concat_ws(' ', CASE WHEN created THEN 'created' END, CASE WHEN NOT complete THEN 'partial' END,
        CASE WHEN integrity_verified THEN 'verified' END, CASE WHEN restore_tested THEN 'tested' END)
    FROM recovery_point_evidence WHERE id = u(point)
$$;
SELECT replay('B2', 'all data read after the point was made', 'created verified', $$SELECT 1$$, $$SELECT evidence('new')$$);
SELECT replay('B2', 'point made after the check', 'created', $$SELECT point('later', u('repo 1'), 'files 1', '1 hour')$$, $$SELECT evidence('later')$$);
SELECT replay('B2', 'only a sample was read', 'created',
    $$SELECT point('later', u('repo 1'), 'files 1', '1 hour'); SELECT checked('s', u('repo 1'), 'sample', true, '1 minute', '{later}')$$, $$SELECT evidence('later')$$);
SELECT replay('B2', 'a structure check fails later', 'created',
    $$SELECT checked('s', u('repo 1'), 'structure', false, '1 minute', '{}')$$, $$SELECT evidence('new')$$);
SELECT replay('B2', 'another PBS snapshot fails', 'created verified',
    $$SELECT checked('s', u('pbs of a'), 'data', false, '1 minute', '{guest old}')$$, $$SELECT evidence('guest new')$$);
SELECT replay('B2', 'partial backup, all data read', 'created partial verified',
    $$SELECT point('part', u('repo 1'), 'files 1', '1 hour', false); SELECT checked('s', u('repo 1'), 'data', true, '1 minute', '{part}')$$, $$SELECT evidence('part')$$);
SELECT replay('B2', 'restore test passes, then one fails', 'created verified tested, then created verified',
    $$SELECT checked('t1', u('repo 1'), 'restore', true, '2 minutes', '{new}'); CREATE TEMP TABLE seen AS SELECT evidence('new') AS e;
      SELECT checked('t2', u('repo 1'), 'restore', false, '1 minute', '{new}')$$, $$SELECT e || ', then ' || evidence('new') FROM seen$$);
SELECT replay('B2', 'restore test passed, then a structure check fails', 'created',
    $$SELECT checked('t', u('repo 1'), 'restore', true, '2 minutes', '{new}'); SELECT checked('s', u('repo 1'), 'structure', false, '1 minute', '{}')$$, $$SELECT evidence('new')$$);
SELECT replay('B2', 'verified and tested, then a prune', 'created',
    $$SELECT checked('t', u('repo 1'), 'restore', true, '2 minutes', '{new}'); UPDATE repositories SET rewritten_at = now() WHERE id = u('repo 1')$$, $$SELECT evidence('new')$$);
SELECT replay('B2', 'then all data was read again', 'created verified',
    $$SELECT checked('t', u('repo 1'), 'restore', true, '2 hours', '{new}'); UPDATE repositories SET rewritten_at = now() - interval '1 hour' WHERE id = u('repo 1');
      SELECT checked('s', u('repo 1'), 'data', true, '1 minute', '{new}')$$, $$SELECT evidence('new')$$);
SELECT replay('B2', 'then it was also compared again', 'created verified tested',
    $$SELECT checked('t', u('repo 1'), 'restore', true, '2 hours', '{new}'); UPDATE repositories SET rewritten_at = now() - interval '1 hour' WHERE id = u('repo 1');
      SELECT checked('s', u('repo 1'), 'data', true, '2 minutes', '{new}'); SELECT checked('t2', u('repo 1'), 'restore', true, '1 minute', '{new}')$$, $$SELECT evidence('new')$$);

SELECT replay('B3', 'retention removes the older of two good copies', 'accepted', $$SELECT plan('p', u('repo 1'), 'retention', '{old}')$$);
SELECT replay('B3', 'one plan removes every copy of a machine', 'refused: removal refused: present, successful, verified',
    $$SELECT plan('p', u('repo 1'), 'retention', '{single}')$$);
SELECT replay('B3', 'the batch leaves none, each removal alone would', 'refused: removal refused: present, successful, verified',
    $$UPDATE recovery_points SET state = 'missing' WHERE id = u('copy'); SELECT plan('p', u('repo 1'), 'retention', '{old,new}')$$);
SELECT replay('B3', 'two plans in two repositories together go below the minimum of 2', 'refused: removal refused: present, successful, verified',
    $$UPDATE resources SET minimum_good = 2; SELECT plan('p1', u('repo 1'), 'retention', '{old}'); SELECT plan('p2', u('repo 2'), 'retention', '{copy}')$$);
SELECT replay('B3', 'the newest copy, an older good one stays', 'refused: removal refused: present, successful, verified',
    $$SELECT plan('p', u('repo 1'), 'selected', '{new}')$$);
SELECT replay('B3', 'the only copy that passed a restore test', 'refused: removal refused: tested',
    $$SELECT checked('t', u('repo 1'), 'restore', true, '1 hour', '{old}'); SELECT plan('p', u('repo 1'), 'retention', '{old}')$$);
SELECT replay('B3', 'the only verified copy, a newer one is unverified', 'refused: removal refused: verified',
    $$SELECT checked('s', u('repo 1'), 'structure', false, '2 hours', '{}'); SELECT checked('s2', u('repo 2'), 'data', true, '1 hour', '{copy}');
      SELECT plan('p', u('repo 2'), 'retention', '{copy}')$$);
SELECT replay('B3', 'only partial copies would stay', 'refused: removal refused: successful, verified',
    $$UPDATE recovery_points SET state = 'missing' WHERE id = u('copy'); SELECT point('part', u('repo 1'), 'files 1', '1 day', false);
      SELECT plan('p', u('repo 1'), 'retention', '{old,new}')$$);
SELECT replay('B3', 'recovery point with a hold', 'refused: removal refused: hold',
    $$INSERT INTO holds (organization_id, recovery_point_id, reason) VALUES (u('org a'), u('old'), 'x'); SELECT plan('p', u('repo 1'), 'retention', '{old}')$$);
SELECT replay('B3', 'open anomaly of the machine', 'refused: removal refused: anomaly',
    $$INSERT INTO alerts (organization_id, kind, severity, subject_type, subject_id, stops_retention) VALUES (u('org a'), 'anomaly', 'critical', 'resource', u('files 1'), true);
      SELECT plan('p', u('repo 1'), 'retention', '{old}')$$);
SELECT replay('B3', 'last copy, given up without an approval', 'refused: removal_plans_give_up',
    $$SELECT plan('p', u('repo 1'), 'give_up', '{single}'); UPDATE removal_plans SET approval_id = NULL$$);
SELECT replay('B3', 'last copy, given up with an approval', 'accepted', $$SELECT plan('p', u('repo 1'), 'give_up', '{single}')$$);
SELECT replay('B3', 'last copy with a hold, given up with an approval', 'refused: removal refused: hold',
    $$INSERT INTO holds (organization_id, recovery_point_id, reason) VALUES (u('org a'), u('single'), 'x'); SELECT plan('p', u('repo 1'), 'give_up', '{single}')$$);
SELECT replay('B3', 'item with another time of receipt', 'refused: removal_items_point',
    $$SELECT plan('p', u('repo 1'), 'retention', '{}'); INSERT INTO removal_items (plan_id, organization_id, place_id, recovery_point_id, resource_id, external_id, received_at)
      SELECT u('p'), organization_id, place_id, id, resource_id, external_id, received_at - interval '1 year' FROM recovery_points WHERE id = u('old')$$);
SELECT replay('B3', 'same recovery point in two open plans', 'refused: removal_plans_open_key',
    $$SELECT plan('p1', u('repo 1'), 'retention', '{old}'); SELECT plan('p2', u('repo 1'), 'retention', '{old}')$$);
SELECT replay('B3', 'start while the writers were not ended', 'refused: removal_plans_start',
    $$SELECT plan('p', u('repo 1'), 'retention', '{old}'); UPDATE removal_plans SET generation_before = 1, fallback = 'replica', fallback_tested_at = now(), started_at = now()$$);
SELECT replay('B3', 'start without a tested fallback', 'refused: removal_plans_start',
    $$SELECT plan('p', u('repo 1'), 'retention', '{old}'); UPDATE removal_plans SET generation_before = 1, writers_ended_at = now(), started_at = now()$$);

CREATE FUNCTION ready_plan() RETURNS void LANGUAGE sql AS $$
    SELECT plan('p', u('repo 1'), 'retention', '{old}');
    SELECT plan_takes_its_place(u('p'));
    UPDATE removal_plans SET generation_before = 1, writers_ended_at = now(), fallback = 'recorded_versions', fallback_tested_at = now();
    INSERT INTO operation_tests VALUES ('restic', '0.20.0', 'restic.forget', now(), 'x'), ('restic', '0.20.0', 'restic.prune', now(), 'x');
    SELECT queue('f', 'forget', u('repo 1'), 'p')
$$;
SELECT replay('B3', 'forget, everything in order', '1', $$SELECT ready_plan()$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'the instructions name exactly the locked items', 'true', $$SELECT ready_plan()$$,
    $$SELECT instructions = jsonb_build_object('snapshots', jsonb_build_array(h('old'))) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'forget without the place of the plan', '0', $$SELECT ready_plan(); DELETE FROM reservations$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'the policy changed after the plan: the job fails', 'failed',
    $$SELECT ready_plan(); UPDATE policies SET version = 2; SELECT claim_job(u('worker a'), NULL, '2 minutes')$$, $$SELECT state FROM jobs WHERE id = u('f')$$);
SELECT replay('B3', 'second forget in the same plan', 'refused: jobs_step_once_key', $$SELECT ready_plan(); SELECT queue('f2', 'forget', u('repo 1'), 'p')$$);
SELECT replay('B3', 'forget with this restic version untested', '0', $$SELECT ready_plan(); DELETE FROM operation_tests$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'forget while a writer is not ended', '0', $$SELECT ready_plan(); SELECT writer('w1', 'repo 1', 'machine 1', 'ending')$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'hold after the plan, before the start: the job fails', 'failed',
    $$SELECT ready_plan(); INSERT INTO holds (organization_id, recovery_point_id, reason) VALUES (u('org a'), u('old'), 'x'); SELECT claim_job(u('worker a'), NULL, '2 minutes')$$,
    $$SELECT state FROM jobs WHERE id = u('f')$$);
SELECT replay('B3', 'hold after the start', 'refused: the removal has already begun',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '2 minutes'); INSERT INTO holds (organization_id, recovery_point_id, reason) VALUES (u('org a'), u('old'), 'x')$$);
SELECT replay('B3', 'the other good copy fails a check after the plan: the job fails', 'failed',
    $$SELECT ready_plan(); SELECT checked('s', u('repo 1'), 'structure', false, '1 minute', '{}'); SELECT checked('s2', u('repo 2'), 'structure', false, '1 minute', '{}');
      SELECT claim_job(u('worker a'), NULL, '2 minutes')$$, $$SELECT state FROM jobs WHERE id = u('f')$$);
SELECT replay('B3', 'prune before forget has ended: the job fails', 'failed',
    $$SELECT ready_plan(); DELETE FROM jobs WHERE id = u('f'); SELECT queue('q', 'prune', u('repo 1'), 'p'); SELECT claim_job(u('worker a'), NULL, '2 minutes')$$, $$SELECT state FROM jobs WHERE id = u('q')$$);
SELECT replay('B3', 'lease ended, result unknown: a check of the same repository', '0',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '-1 minute'); UPDATE jobs SET state = 'unknown' WHERE id = u('f'); SELECT queue('c', 'check', u('repo 1'))$$,
    $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'the same job put back into the queue', '0',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '-1 minute'); UPDATE jobs SET state = 'queued' WHERE id = u('f')$$,
    $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'release because the lease ended', 'refused: reservations_released',
    $$SELECT queue('c', 'check', u('repo 1')); SELECT claim_job(u('worker a'), NULL, '-1 minute'); UPDATE reservations SET released_at = now()$$);
SELECT replay('B3', 'release because the storage refused the credential', 'refused: reservations_stopped',
    $$SELECT queue('c', 'check', u('repo 1')); SELECT claim_job(u('worker a'), NULL, '-1 minute');
      UPDATE reservations SET stopped_how = 'credential_refused', reconciled_at = now(), released_at = now()$$);
SELECT replay('B3', 'release after the process is gone and the repository was looked at', 'accepted',
    $$SELECT queue('c', 'check', u('repo 1')); SELECT claim_job(u('worker a'), NULL, '-1 minute');
      UPDATE reservations SET stopped_how = 'process_gone', reconciled_at = now(), released_at = now()$$);
SELECT replay('B3', 'place of a plan released while the plan is open', 'refused: the plan has not ended',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '2 minutes'); UPDATE reservations SET stopped_how = 'reported', reconciled_at = now(), released_at = now()$$);
SELECT replay('B3', 'other check while the plan is open and no step runs', '0',
    $$SELECT ready_plan(); DELETE FROM jobs WHERE id = u('f'); SELECT queue('c', 'check', u('repo 1'))$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'the check that belongs to the plan', '1',
    $$SELECT ready_plan(); DELETE FROM jobs WHERE id = u('f'); SELECT queue('c', 'check', u('repo 1'), 'p')$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'next step after the worker of the last one was lost', '0',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '-1 minute'); UPDATE job_attempts SET outcome = 'lost', finished_at = now() WHERE job_id = u('f');
      UPDATE jobs SET state = 'unknown' WHERE id = u('f'); UPDATE removal_plans SET forgotten_at = clock_timestamp(); SELECT queue('q', 'prune', u('repo 1'), 'p')$$,
    $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'plan closed after forget, without prune and full check', 'refused: removal_plans_end',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '2 minutes'); UPDATE removal_plans SET forgotten_at = now(), ended_at = now()$$);
CREATE FUNCTION finished_plan(level text, passed boolean, check_age interval, listing text DEFAULT 'published') RETURNS void LANGUAGE sql AS $$
    SELECT ready_plan();
    SELECT claim_job(u('worker a'), NULL, '2 minutes');
    UPDATE removal_plans SET forgotten_at = clock_timestamp();
    UPDATE removal_plans SET pruned_at = clock_timestamp();
    INSERT INTO inventory_generations (repository_id, organization_id, number, state, started_at, finished_at, objects, packs_in_indexes,
        manifest_sha256, published_at, receipt, receipt_read_at)
    SELECT u('repo 1'), u('org a'), 2, listing, clock_timestamp(), now(), 8, 2, 'x', p, 'r' || p, p FROM (SELECT CASE listing WHEN 'published' THEN now() END AS p) x;
    SELECT checked('after', u('repo 1'), level, passed, check_age, '{new}');
    UPDATE removal_plans SET generation_after = 2, data_check_id = u('after'), data_check_started_at = now() - check_age, ended_at = clock_timestamp()
$$;
SELECT replay('B3', 'plan closed after prune, new inventory and full check', 'accepted', $$SELECT finished_plan('data', true, '-1 minute')$$);
SELECT replay('B3', 'the same while the new inventory is not published', 'refused: the inventory is not published', $$SELECT finished_plan('data', true, '-1 minute', 'complete')$$);
SELECT replay('B3', 'prune recorded before forget', 'refused: removal_plans_order',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '2 minutes'); UPDATE removal_plans SET forgotten_at = clock_timestamp(), pruned_at = now() - interval '10 minutes'$$);
SELECT replay('B3', 'the same with a sample', 'refused: removal_plans_full_check', $$SELECT finished_plan('sample', true, '-1 minute')$$);
SELECT replay('B3', 'the same with a full check that failed', 'refused: removal_plans_full_check', $$SELECT finished_plan('data', false, '-1 minute')$$);
SELECT replay('B3', 'the same with a full check from before the prune', 'refused: removal_plans_end', $$SELECT finished_plan('data', true, '1 hour')$$);
SELECT replay('B3', 'item added to a plan that has started', 'refused: the removal has already begun',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '2 minutes');
      INSERT INTO removal_items (plan_id, organization_id, place_id, recovery_point_id, resource_id, external_id, received_at)
      SELECT u('p'), organization_id, place_id, id, resource_id, external_id, received_at FROM recovery_points WHERE id = u('single')$$);
SELECT replay('B3', 'item taken out of a plan', 'refused: a removal never changes', $$SELECT ready_plan(); DELETE FROM removal_items$$);
SELECT replay('B3', 'recovery point called removed without a plan', 'refused: recovery_points_removed',
    $$UPDATE recovery_points SET state = 'removed', removed_at = now() WHERE id = u('old')$$);
SELECT replay('B3', 'recovery point called removed by a plan that does not name it', 'refused: recovery_points_removal',
    $$SELECT ready_plan(); UPDATE recovery_points SET state = 'removed', removed_at = now(), removed_by_plan = u('p') WHERE id = u('new')$$);
CREATE FUNCTION given_up(carried boolean DEFAULT true) RETURNS void LANGUAGE sql AS $$
    SELECT plan('g', u('repo 1'), 'give_up', '{single}');
    SELECT plan_takes_its_place(u('g'));
    UPDATE removal_plans SET generation_before = 1, writers_ended_at = now(), fallback = 'replica', fallback_tested_at = now();
    INSERT INTO operation_tests VALUES ('restic', '0.20.0', 'restic.forget', now(), 'x');
    UPDATE approvals SET change_sha256 = plan_digest(u('g')) WHERE id = u('approval');
    SELECT queue('gf', 'forget', u('repo 1'), 'g');
    UPDATE jobs SET approval_id = u('approval'), change_sha256 = plan_digest(u('g')) WHERE id = u('gf') AND carried
$$;
CREATE FUNCTION state_after_claim(job text) RETURNS text LANGUAGE plpgsql AS $$
BEGIN
    PERFORM claim_job(u('worker a'), NULL, '2 minutes');
    RETURN (SELECT state FROM jobs WHERE id = u(job));
END $$;
SELECT replay('B3', 'machine given up, the job does not carry the approval: the job fails', 'failed', $$SELECT given_up(false)$$, $$SELECT state_after_claim('gf')$$);
SELECT replay('B3', 'the same with the approval', 'running', $$SELECT given_up()$$, $$SELECT state_after_claim('gf')$$);
SELECT replay('B3', 'the same, one more item after the approval: the job fails', 'failed',
    $$SELECT given_up(); INSERT INTO removal_items (plan_id, organization_id, place_id, recovery_point_id, resource_id, external_id, received_at)
      SELECT u('g'), organization_id, place_id, id, resource_id, external_id, received_at FROM recovery_points WHERE id = u('old')$$, $$SELECT state_after_claim('gf')$$);
SELECT replay('B3', 'started plan closed as stopped', 'refused: removal_plans_end',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '2 minutes'); UPDATE removal_plans SET ended_at = now(), stopped_because = 'crash'$$);
SELECT replay('B3', 'two checks of one repository at a time', '1',
    $$SELECT queue('c1', 'check', u('repo 1')); SELECT queue('c2', 'check', u('repo 1')); SELECT claim_job(u('worker a'), NULL, '2 minutes')$$,
    $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'plan takes its place while a check is running', 'refused: reservations_no_mix',
    $$SELECT queue('c1', 'check', u('repo 1')); SELECT claim_job(u('worker a'), NULL, '2 minutes'); SELECT ready_plan()$$);
SELECT replay('B3', 'second restore to the same target', '0',
    $$SELECT queue('r1', 'restore', u('repo 1'), NULL, 'new'); SELECT queue('r2', 'restore', u('repo 1'), NULL, 'new'); UPDATE jobs SET writes_to = 'dir' WHERE kind = 'restore';
      SELECT claim_job(u('worker a'), NULL, '2 minutes')$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B3', 'forget that is not part of a plan', 'refused: jobs_removal', $$SELECT queue('x', 'forget', u('repo 1'))$$);
SELECT replay('B3', 'deletion job with two tries', 'refused: jobs_one_try', $$SELECT ready_plan(); UPDATE jobs SET attempts_left = 2 WHERE id = u('f')$$);

CREATE FUNCTION cold(repository text, restored timestamptz DEFAULT now(), checkpoint boolean DEFAULT true, keys text[] DEFAULT '{}') RETURNS void LANGUAGE sql AS $$
    INSERT INTO cold_restores (organization_id, repository_id, recovery_kit_id, key_file, storage_id, account_revision, format_version,
        engine_version, source_keys, checkpoint_generation, items_expected, items_equal, passed, restored_at)
    SELECT organization_id, id, recovery_kit_id, h(repository), storage_id, 1, 2, '0.20.0', keys, CASE WHEN checkpoint THEN 1 END, 5, 5, true, restored
    FROM repositories WHERE id = u(repository)
$$;
CREATE FUNCTION kit() RETURNS text LANGUAGE sql AS $$
    SELECT repositories_proven || ' of ' || repositories || CASE WHEN proven THEN ' proven' ELSE ' not proven' END FROM recovery_kit_evidence WHERE id = u('kit a')
$$;
SELECT replay('B4', 'kit accepted, nothing restored', '0 of 2 not proven', $$SELECT 1$$, $$SELECT kit()$$);
SELECT replay('B4', 'only the first repository was restored', '1 of 2 not proven', $$SELECT cold('repo 1')$$, $$SELECT kit()$$);
SELECT replay('B4', 'the first is retired, the second was never tried', '1 of 2 not proven',
    $$SELECT cold('repo 1'); UPDATE repositories SET state = 'retired' WHERE id = u('repo 1')$$, $$SELECT kit()$$);
SELECT replay('B4', 'the second was restored without its source key', '1 of 2 not proven', $$SELECT cold('repo 1'); SELECT cold('repo 2')$$, $$SELECT kit()$$);
SELECT replay('B4', 'both restored with everything they need', '2 of 2 proven', $$SELECT cold('repo 1'); SELECT cold('repo 2', keys => '{luks}')$$, $$SELECT kit()$$);
SELECT replay('B4', 'then a new storage account', '0 of 2 not proven',
    $$SELECT cold('repo 1'); SELECT cold('repo 2', keys => '{luks}'); UPDATE storages SET account_revision = 2$$, $$SELECT kit()$$);
SELECT replay('B4', 'then a new format of one repository', '1 of 2 not proven',
    $$SELECT cold('repo 1'); SELECT cold('repo 2', keys => '{luks}'); UPDATE repositories SET format_version = 3 WHERE id = u('repo 2')$$, $$SELECT kit()$$);
SELECT replay('B4', 'then its recovery key file was removed', '1 of 2 not proven',
    $$SELECT cold('repo 1'); SELECT cold('repo 2', keys => '{luks}'); UPDATE repository_keys SET removed_at = now() WHERE repository_id = u('repo 2')$$, $$SELECT kit()$$);
SELECT replay('B4', 'locked storage, restored without the checkpoint', '0 of 2 not proven', $$SELECT cold('repo 1', checkpoint => false)$$, $$SELECT kit()$$);
SELECT replay('B4', 'restore with the key file of another repository', 'refused: cold_restores_repository_id_key_file_recovery_kit_id_fkey',
    $$INSERT INTO cold_restores (organization_id, repository_id, recovery_kit_id, key_file, storage_id, account_revision, format_version, engine_version, checkpoint_generation, items_expected, items_equal, passed, restored_at)
      VALUES (u('org a'), u('repo 1'), u('kit a'), h('repo 2'), u('storage a'), 1, 2, '0.20.0', 1, 5, 5, true, now())$$);
SELECT replay('B4', 'changing the evidence', 'refused: cold_restores keeps its history', $$SELECT cold('repo 1'); UPDATE cold_restores SET repository_id = u('repo 2')$$);
SELECT replay('B4', 'old generation while a key file still uses it', 'true',
    $$INSERT INTO recovery_kits (id, organization_id, generation, sealed_password, approval_id, custodian_id, delivered_at, stored_at, custodian_accepted_at)
      VALUES (u('kit 2'), u('org a'), 2, 'x', u('approval'), u('custodian'), now(), now(), now()); UPDATE repositories SET recovery_kit_id = u('kit 2') WHERE organization_id = u('org a')$$,
    $$SELECT still_needed FROM recovery_kit_evidence WHERE id = u('kit a')$$);

CREATE FUNCTION immutable(point text DEFAULT 'new') RETURNS boolean LANGUAGE sql AS $$ SELECT immutable FROM recovery_point_locks WHERE id = u(point) $$;
SELECT replay('B4', 'complete published inventory, every version locked', 'true', $$SELECT 1$$, $$SELECT immutable()$$);
SELECT replay('B4', 'locks extended after the inventory', 'true', $$UPDATE repository_objects SET locked_until = now() + interval '60 days', lock_read_at = now()$$, $$SELECT immutable()$$);
SELECT replay('B4', 'provider not on the list', 'false', $$UPDATE storages SET lock_claims = false$$, $$SELECT immutable()$$);
SELECT replay('B4', 'point newer than the inventory', 'false', $$SELECT point('later', u('repo 1'), 'files 1', '1 hour')$$, $$SELECT immutable('later')$$);
SELECT replay('B4', 'one row lost', 'false', $$DELETE FROM repository_objects WHERE name = 'data/' || h('d1')$$, $$SELECT immutable()$$);
SELECT replay('B4', 'one old pack missing at the storage', 'false', $$UPDATE repository_objects SET missing_at = now() WHERE name = 'data/' || h('d1')$$, $$SELECT immutable()$$);
SELECT replay('B4', 'one pack in governance mode', 'false', $$UPDATE repository_objects SET lock_mode = 'governance' WHERE name = 'data/' || h('d1')$$, $$SELECT immutable()$$);
SELECT replay('B4', 'one lock past its end', 'false', $$UPDATE repository_objects SET locked_until = now() - interval '1 second' WHERE name = 'data/' || h('d1')$$, $$SELECT immutable()$$);
SELECT replay('B4', 'one lock never read', 'false', $$UPDATE repository_objects SET lock_mode = NULL, locked_until = NULL, lock_read_at = NULL WHERE name = 'data/' || h('d1')$$, $$SELECT immutable()$$);
SELECT replay('B4', 'crash between repacking and the new inventory', 'false', $$UPDATE repositories SET rewritten_at = now()$$, $$SELECT immutable()$$);
SELECT replay('B4', 'new inventory listed, not yet published', 'false',
    $$UPDATE repositories SET rewritten_at = now() - interval '1 hour'; INSERT INTO inventory_generations (repository_id, organization_id, number, state, finished_at, objects, packs_in_indexes, manifest_sha256)
      VALUES (u('repo 1'), u('org a'), 2, 'complete', now(), 8, 2, 'x')$$, $$SELECT immutable()$$);
SELECT replay('B4', 'published without a receipt that was read back', 'refused: inventory_generations_published', $$UPDATE inventory_generations SET receipt_read_at = NULL$$);
SELECT replay('B4', 'indexes name more packs than were listed', 'false', $$UPDATE inventory_generations SET packs_in_indexes = 3$$, $$SELECT immutable()$$);
SELECT replay('B4', 'recovery key file not in the inventory', 'false',
    $$UPDATE repository_objects SET name = 'keys/' || h('x'), contents_sha256 = h('x') WHERE kind = 'keys'$$, $$SELECT immutable()$$);
SELECT replay('B4', 'first seen version whose contents do not match its name', 'refused: repository_objects_contents',
    $$INSERT INTO repository_objects (repository_id, name, version_id, size_bytes, contents_sha256, contents_read_at, first_generation) VALUES (u('repo 1'), 'data/' || h('d3'), 'v1', 1, h('false'), now(), 1)$$);
SELECT replay('B4', 'two current versions of one object', 'refused: repository_objects_current_key',
    $$INSERT INTO repository_objects (repository_id, name, version_id, size_bytes, contents_sha256, contents_read_at, first_generation) VALUES (u('repo 1'), 'data/' || h('d1'), 'v2', 1, h('d1'), now(), 1)$$);

SELECT replay('B5', 'first repository before the custodian accepted', 'refused: repositories_recovery_kit_id_organization_id_kit_accepted_fkey',
    $$INSERT INTO organizations VALUES (u('org c'), 'c'); INSERT INTO projects VALUES (u('project c'), u('org c'), 'c');
      INSERT INTO bucket_owners (id, provider, bucket, organization_id) VALUES (u('bucket c'), 'one', 'c', u('org c'));
      INSERT INTO storages (id, organization_id, name, kind, address, provider, bucket_owner_id) VALUES (u('storage c'), u('org c'), 'c', 's3', 's3.one.test', 'one', u('bucket c'));
      INSERT INTO recovery_kits (id, organization_id, generation, sealed_password, bootstrap, custodian_id, delivered_at) VALUES (u('kit c'), u('org c'), 1, 'x', true, u('custodian'), now());
      INSERT INTO repositories (organization_id, project_id, storage_id, recovery_kit_id, prefix, sealed_password) VALUES (u('org c'), u('project c'), u('storage c'), u('kit c'), 'c', 'x')$$);
SELECT replay('B5', 'acceptance taken back', 'refused: recovery_kits keeps its history', $$UPDATE recovery_kits SET custodian_accepted_at = NULL WHERE id = u('kit a')$$);
SELECT replay('B5', 'second bootstrap', 'refused: recovery_kits_bootstrap',
    $$INSERT INTO recovery_kits (organization_id, generation, sealed_password, bootstrap, custodian_id) VALUES (u('org a'), 2, 'x', true, u('custodian'))$$);
SELECT replay('B5', 'second bootstrap that calls itself generation 1', 'refused: recovery_kits_organization_id_generation_key',
    $$INSERT INTO recovery_kits (organization_id, generation, sealed_password, bootstrap, custodian_id) VALUES (u('org a'), 1, 'x', true, u('custodian'))$$);
SELECT replay('B5', 'generation that skips one', 'refused: recovery_kits_in_order',
    $$INSERT INTO recovery_kits (organization_id, generation, sealed_password, approval_id, custodian_id) VALUES (u('org a'), 3, 'x', u('approval'), u('custodian'))$$);
SELECT replay('B5', 'second generation without an approval', 'refused: recovery_kits_approval',
    $$INSERT INTO recovery_kits (organization_id, generation, sealed_password, custodian_id) VALUES (u('org a'), 2, 'x', u('custodian'))$$);
SELECT replay('B5', 'message with free text instead of a code', 'refused: job_messages_code',
    $$INSERT INTO job_messages (attempt_id, number, level, code) VALUES (u('full check try'), 1, 'error', 'Fatal: password hunter2 is wrong')$$);
SELECT replay('B5', 'agent confirmed without its fingerprint', 'refused: agents_active', $$UPDATE agents SET fingerprint_confirmed_at = NULL WHERE id = u('machine 1')$$);
CREATE FUNCTION grant_enroll() RETURNS void LANGUAGE sql AS $$
    INSERT INTO unattended_grants (id, organization_id, api_key_id, operation, sources, uses_left, created_by, expires_at)
    VALUES (u('grant'), u('org a'), u('key a'), 'enroll', ARRAY[u('machine 1')], 1, u('requester'), now() + interval '1 day')
$$;
SELECT replay('B5', 'installer confirms another key than the expected one', 'refused: agents_expected',
    $$SELECT grant_enroll(); UPDATE agents SET fingerprint_grant_id = u('grant'), expected_key_sha256 = 'other' WHERE id = u('machine 1')$$);
SELECT replay('B5', 'installer confirms the expected key', 'accepted',
    $$SELECT grant_enroll(); UPDATE agents SET fingerprint_grant_id = u('grant'), expected_key_sha256 = key_sha256 WHERE id = u('machine 1')$$);
SELECT replay('B5', 'grant that lets contents out without an approval', 'refused: unattended_grants_approval',
    $$SELECT grant_enroll(); UPDATE unattended_grants SET operation = 'release_contents', destinations = '["x"]'$$);
SELECT replay('B5', 'grant for longer than 90 days', 'refused: unattended_grants_end', $$SELECT grant_enroll(); UPDATE unattended_grants SET expires_at = now() + interval '91 days'$$);
CREATE FUNCTION single_owner(channel text) RETURNS void LANGUAGE sql AS $$
    UPDATE approval_rules SET replaced_at = now() WHERE organization_id = u('org a') AND replaced_at IS NULL;
    INSERT INTO approval_rules (organization_id, revision, mode, independent_contact_id)
    SELECT u('org a'), max(revision) + 1, 'single_owner', u(channel) FROM approval_rules WHERE organization_id = u('org a')
$$;
SELECT replay('B5', 'single-owner mode with a confirmed independent contact', 'accepted', $$SELECT single_owner('contact')$$);
SELECT replay('B5', 'single-owner mode with an unconfirmed contact', 'refused: approval_rules_proven_contact', $$SELECT single_owner('unconfirmed')$$);
SELECT replay('B5', 'single-owner mode with the own address', 'refused: approval_rules_proven_contact', $$SELECT single_owner('own address')$$);
SELECT replay('B5', 'single-owner mode with a channel for alerts', 'refused: approval_rules_proven_contact', $$SELECT single_owner('alerts only')$$);
SELECT replay('B5', 'address of the contact edited while the mode is on', 'refused: approval_rules_proven_contact',
    $$SELECT single_owner('contact'); UPDATE notification_channels SET sealed_settings = 'y' WHERE id = u('contact')$$);
SELECT replay('B5', 'contact exchanged for another confirmed one', 'accepted',
    $$SELECT single_owner('contact'); SELECT single_owner('second contact'); UPDATE notification_channels SET sealed_settings = 'y' WHERE id = u('contact')$$);
SELECT replay('B5', 'own request approved', 'refused: approvals_second_person', $$UPDATE approvals SET requested_by = u('approver') WHERE id = u('approval')$$);
SELECT replay('B5', 'approved by someone who is not on the list', 'refused: approvals_organization_id_decided_by_fkey', $$UPDATE approvals SET decided_by = u('other') WHERE id = u('approval')$$);
SELECT replay('B5', 'approval used twice', 'true false', $$SELECT 1$$, $$SELECT concat_ws(' ', use_approval(u('approval'), 'digest')::text, use_approval(u('approval'), 'digest')::text)$$);
SELECT replay('B5', 'approval used for another change', 'false', $$SELECT 1$$, $$SELECT use_approval(u('approval'), 'other')$$);
SELECT replay('B5', 'approver removed before the use', 'false', $$UPDATE approvers SET removed_at = now()$$, $$SELECT use_approval(u('approval'), 'digest')$$);
SELECT replay('B5', 'only one approver left at the use', 'false', $$UPDATE approvers SET removed_at = now() WHERE user_id = u('second approver')$$, $$SELECT use_approval(u('approval'), 'digest')$$);
SELECT replay('B5', 'account of the approver frozen before the use', 'false', $$UPDATE approvers SET frozen_at = now() WHERE user_id = u('approver')$$, $$SELECT use_approval(u('approval'), 'digest')$$);
SELECT replay('B5', 'approver reset before the use, waits again', 'false', $$UPDATE approvers SET granted_at = now(), may_approve_from = now() + interval '72 hours'$$, $$SELECT use_approval(u('approval'), 'digest')$$);
SELECT replay('B5', 'rule changed between approval and use', 'false', $$SELECT single_owner('contact')$$, $$SELECT use_approval(u('approval'), 'digest')$$);
SELECT replay('B5', 'rule edited instead of replaced', 'refused: approval_rules keeps its history', $$UPDATE approval_rules SET wait_hours = 24$$);
SELECT replay('B5', 'rule with a wait of one hour', 'refused: approval_rules_wait',
    $$INSERT INTO approval_rules (organization_id, revision, mode, wait_hours) VALUES (u('org b'), 1, 'second_person', 1)$$);
CREATE FUNCTION single_request(told interval, channel text DEFAULT 'contact', hours integer DEFAULT 72) RETURNS void LANGUAGE sql AS $$
    SELECT single_owner('contact');
    INSERT INTO approvals (id, organization_id, rule_revision, mode, wait_hours, action, change, change_sha256, requested_by, requested_at)
    VALUES (u('single approval'), u('org a'), 2, 'single_owner', hours, 'x', '{}', 'digest', u('requester'), now() - interval '100 hours');
    INSERT INTO approval_notices (approval_id, organization_id, channel_id, sealed_settings, cancel_token_sha256, accepted_at)
    VALUES (u('single approval'), u('org a'), u(channel), 'x', 'x', now() - told)
$$;
SELECT replay('B5', 'single owner: 71 hours after the notice', 'false', $$SELECT single_request('71 hours')$$, $$SELECT use_approval(u('single approval'), 'digest')$$);
SELECT replay('B5', 'single owner: 73 hours after the notice', 'true', $$SELECT single_request('73 hours')$$, $$SELECT use_approval(u('single approval'), 'digest')$$);
SELECT replay('B5', 'single owner: 97 hours after the notice', 'false', $$SELECT single_request('97 hours')$$, $$SELECT use_approval(u('single approval'), 'digest')$$);
SELECT replay('B5', 'single owner: the contact never accepted the notice', 'false', $$SELECT single_request(NULL)$$, $$SELECT use_approval(u('single approval'), 'digest')$$);
SELECT replay('B5', 'single owner: only another channel accepted it', 'false', $$SELECT single_request('73 hours', 'second contact')$$, $$SELECT use_approval(u('single approval'), 'digest')$$);
SELECT replay('B5', 'single owner: cancelled during the wait', 'false',
    $$SELECT single_request('73 hours'); UPDATE approvals SET cancelled_at = now() WHERE id = u('single approval')$$, $$SELECT use_approval(u('single approval'), 'digest')$$);
SELECT replay('B5', 'single owner: contact exchanged during the wait', 'false',
    $$SELECT single_request('73 hours'); SELECT single_owner('second contact')$$, $$SELECT use_approval(u('single approval'), 'digest')$$);
CREATE FUNCTION planned(digest bytea, planned interval, starts interval, done interval DEFAULT NULL) RETURNS void LANGUAGE sql AS $$
    INSERT INTO planned_changes (organization_id, approval_id, change_sha256, planned_at, takes_effect_at, lapses_at, done_at)
    VALUES (u('org a'), u('approval'), digest, now() - planned, now() - starts, now() - starts + interval '24 hours', now() - done)
$$;
SELECT replay('B5', 'planned change done in its window', 'accepted', $$SELECT planned('digest', '4 days', '1 hour', '0')$$);
SELECT replay('B5', 'planned change done after its window', 'refused: planned_changes_done', $$SELECT planned('digest', '6 days', '2 days', '0')$$);
SELECT replay('B5', 'planned change after less than 72 hours', 'refused: planned_changes_window', $$SELECT planned('digest', '2 days', '1 hour')$$);
SELECT replay('B5', 'planned change that nobody approved', 'refused: planned_changes_approved', $$SELECT planned('other', '4 days', '1 hour')$$);
CREATE FUNCTION download_by_key(allowed text DEFAULT 'release_contents', uses integer DEFAULT 1, source text DEFAULT 'files 1') RETURNS void LANGUAGE sql AS $$
    INSERT INTO unattended_grants (id, organization_id, api_key_id, operation, sources, destinations, uses_left, created_by, approval_id, expires_at)
    VALUES (u('g'), u('org a'), u('key a'), allowed, ARRAY[u(source)], '["download"]', uses, u('requester'), u('approval'), now() + interval '1 day');
    INSERT INTO jobs (id, organization_id, kind, operation, runner, zone, storage_identity, recovery_point_id, repository_id, run_key, instructions,
        ordered_by_type, ordered_by_id, grant_id)
    VALUES (u('d'), u('org a'), 'download', 'restic.download', 'worker', 'default', 'reader', u('new'), u('repo 1'), 'd', '{}', 'api_key', u('key a'), u('g'))
$$;
SELECT replay('B5', 'download by an API key with its grant', 'running', $$SELECT download_by_key()$$, $$SELECT state_after_claim('d')$$);
SELECT replay('B5', 'the grant has one use less afterwards', '0', $$SELECT download_by_key(); SELECT claim_job(u('worker a'), NULL, '2 minutes')$$, $$SELECT uses_left FROM unattended_grants WHERE id = u('g')$$);
SELECT replay('B5', 'the same after the grant was revoked: the job fails', 'failed', $$SELECT download_by_key(); UPDATE unattended_grants SET revoked_at = now()$$, $$SELECT state_after_claim('d')$$);
SELECT replay('B5', 'the same with a grant for another source: the job fails', 'failed', $$SELECT download_by_key(source => 'files 2')$$, $$SELECT state_after_claim('d')$$);
SELECT replay('B5', 'the same with a grant for restores: the job fails', 'failed', $$SELECT download_by_key('restore_new')$$, $$SELECT state_after_claim('d')$$);
SELECT replay('B5', 'download by an API key without a grant', 'refused: jobs_grant', $$SELECT download_by_key(); UPDATE jobs SET grant_id = NULL WHERE id = u('d')$$);
SELECT replay('B5', 'new database on an existing server without a review', 'refused: restores_reviewed',
    $$SELECT queue('r', 'restore', u('repo 1'), NULL, 'new'); INSERT INTO restores (organization_id, job_id, recovery_point_id, destination_kind, destination) VALUES (u('org a'), u('r'), u('new'), 'new_database', '{}')$$);
SELECT replay('B5', 'restore over existing data without the typed name', 'refused: restores_confirmed',
    $$SELECT queue('r', 'restore', u('repo 1'), NULL, 'new'); INSERT INTO restores (organization_id, job_id, recovery_point_id, destination_kind, destination, replaces_existing) VALUES (u('org a'), u('r'), u('new'), 'original_path', '{}', true)$$);

CREATE FUNCTION credential(integration text, called text, wanted text) RETURNS void LANGUAGE sql AS $$
    INSERT INTO integration_credentials (integration_id, organization_id, server_mode, mode, sealed_secret, enabled, enabled_by, token_rights_read_at, user_rights_confirmed_at, user_rights_confirmed_by)
    SELECT id, organization_id, called, wanted, 'x', true, u('operator'), now(), now(), u('operator') FROM integrations WHERE id = u(integration)
$$;
SELECT replay('B6', 'one token for everything, called administer', 'refused: integration_credentials_mode', $$SELECT credential('pbs of a', 'dedicated', 'administer')$$);
SELECT replay('B6', 'switch on before a person confirmed the rights of the user', 'refused: integration_credentials_enabled',
    $$UPDATE integration_credentials SET user_rights_confirmed_by = NULL WHERE mode = 'delete'$$);
SELECT replay('B6', 'garbage collection on a shared server', 'refused: integration_credentials_shared', $$SELECT credential('shared of a', 'shared', 'collect_garbage')$$);
SELECT replay('B6', 'the same, called dedicated', 'refused: integration_credentials_integration_id_server_mode_fkey', $$SELECT credential('shared of a', 'dedicated', 'collect_garbage')$$);
SELECT replay('B6', 'dedicated server attached by another organization', 'refused: integrations_dedicated',
    $$INSERT INTO integrations (organization_id, project_id, kind, name, server_id, server_mode, endpoint) VALUES (u('org b'), u('project b'), 'pbs', 'x', u('pbs a'), 'dedicated', 'https://10.0.0.2:8007')$$);
SELECT replay('B6', 'known server under an address that belongs to another', 'refused: integrations_address',
    $$UPDATE integrations SET endpoint = 'https://pbs-a.test:8007' WHERE id = u('shared of b')$$);
SELECT replay('B6', 'shared PVE', 'refused: integration_servers_shared', $$UPDATE integration_servers SET kind = 'pve' WHERE id = u('pbs shared')$$);
SELECT replay('B6', 'root namespace of a shared server', 'refused: the root namespace of a shared server belongs to nobody',
    $$INSERT INTO integration_scopes VALUES (u('pbs shared'), 'main', '', u('shared of b'), u('org b'))$$);
SELECT replay('B6', 'namespace inside the one of another organization', 'refused: namespaces of two organizations overlap',
    $$INSERT INTO integration_scopes VALUES (u('pbs shared'), 'main', 'a/sub', u('shared of b'), u('org b'))$$);
SELECT replay('B6', 'namespace that only begins with the same letters', 'accepted',
    $$INSERT INTO integration_scopes VALUES (u('pbs shared'), 'main', 'ab', u('shared of b'), u('org b'))$$);
CREATE FUNCTION guest_removal() RETURNS void LANGUAGE sql AS $$
    SELECT plan('p', u('pbs of a'), 'selected', '{guest old}');
    SELECT plan_takes_its_place(u('p'));
    SELECT queue('g', 'forget', u('pbs of a'), 'p');
    INSERT INTO operation_tests VALUES ('pbs', '4.2.16', 'pbs.forget', now(), 'x')
$$;
SELECT replay('B6', 'one snapshot chosen by a person, deletion tested for this version', '1', $$SELECT guest_removal()$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B6', 'the same after an upgrade to an unknown version', '0', $$SELECT guest_removal(); UPDATE integration_servers SET product_version = '4.3.0'$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B6', 'the same while the version is not known', '0', $$SELECT guest_removal(); UPDATE integration_servers SET product_version = NULL$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B6', 'the same with the switch off', '0', $$SELECT guest_removal(); UPDATE integration_credentials SET enabled = false WHERE mode = 'delete'$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);

SELECT replay('B6', 'two snapshots in one plan', 'refused: removal refused: batch',
    $$SELECT point('guest older', u('pbs of a'), 'vm 1', '4 days'); SELECT plan('p', u('pbs of a'), 'selected', '{guest older,guest old}')$$);
SELECT replay('B6', 'other work at the same server under its second address', '0',
    $$SELECT guest_removal(); DELETE FROM jobs WHERE id = u('g'); SELECT queue('i', 'inventory', u('second way to pbs a'))$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('B6', 'the same when nothing is being removed', '1',
    $$SELECT queue('i', 'inventory', u('second way to pbs a'))$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);

SELECT replay('Review 3', 'P1: storage moved away from a bucket with a live writer', 'refused: storages keeps its history',
    $$SELECT writer('w', 'repo 1', 'machine 1'); SELECT new_bucket('org a'); UPDATE storages SET bucket_owner_id = u('new bucket') WHERE id = u('storage a')$$);
SELECT replay('Review 3', 'P1: that writer after the storage was removed: still listed', '1',
    $$SELECT writer('w', 'repo 1', 'machine 1'); UPDATE storages SET removed_at = now() WHERE id = u('storage a')$$,
    $$SELECT count(*) FROM residual_writer_access WHERE bucket_owner_id = u('bucket a')$$);
SELECT replay('Review 3', 'P2: restore test that ended before its attempt began', 'refused: a check lies inside its attempt',
    $$SELECT ran('job', 'restore_test', u('repo 1'), 'worker a', 'succeeded', 'new'); SELECT add_check('c', 'job', 'restore', 'new', age => '5 days')$$);
SELECT replay('Review 3', 'P2: restore test without the point in its list', 'created verified',
    $$SELECT ran('job', 'restore_test', u('repo 1'), 'worker a', 'succeeded', 'new');
      INSERT INTO checks (organization_id, place_id, job_id, attempt_id, level, tested_point_id, method, engine_version, items_expected, items_equal, passed, started_at, finished_at)
      VALUES (u('org a'), u('repo 1'), u('job'), u('job try'), 'restore', u('new'), 'compare', '0.20.0', 1, 1, true, now(), now())$$, $$SELECT evidence('new')$$);
SELECT replay('Review 3', 'P3: snapshot ID of a verified point changed', 'refused: recovery_points keeps its history', $$UPDATE recovery_points SET external_id = h('other') WHERE id = u('new')$$);
SELECT replay('Review 3', 'P4: untested forget with a spare integration mode', 'refused: jobs_fields',
    $$SELECT ready_plan(); DELETE FROM operation_tests; UPDATE jobs SET integration_mode = 'read' WHERE id = u('f')$$);
SELECT replay('Review 3', 'P4: forget that calls itself another operation', 'refused: jobs_operation', $$SELECT ready_plan(); UPDATE jobs SET operation = 'restic.inventory' WHERE id = u('f')$$);
SELECT replay('Review 3', 'P5: writer issued during a removal', 'refused: this repository is closed for writers',
    $$SELECT ready_plan(); SELECT claim_job(u('worker a'), NULL, '2 minutes'); SELECT writer('w', 'repo 1', 'machine 1')$$);
CREATE FUNCTION split_generations() RETURNS void LANGUAGE sql AS $$
    SELECT cold('repo 1');
    INSERT INTO recovery_kits (id, organization_id, generation, sealed_password, approval_id, custodian_id, delivered_at, stored_at, custodian_accepted_at)
    VALUES (u('kit 2'), u('org a'), 2, 'x', u('approval'), u('custodian'), now(), now(), now());
    UPDATE repositories SET recovery_kit_id = u('kit 2') WHERE id = u('repo 2')
$$;
SELECT replay('Review 3', 'P6: untried repository moved to generation 2, the organization', '1 of 2 not proven', $$SELECT split_generations()$$,
    $$SELECT repositories_proven || ' of ' || repositories || CASE WHEN proven THEN ' proven' ELSE ' not proven' END FROM organization_recovery_evidence WHERE organization_id = u('org a')$$);
SELECT replay('Review 3', 'P6: the subtotal of generation 1', 'generation 1: 1 of 1 proven', $$SELECT split_generations()$$, $$SELECT 'generation 1: ' || kit()$$);
SELECT replay('Review 3', 'P7: another pack in place of a published one', 'false',
    $$UPDATE repository_objects SET name = 'data/' || h('other'), contents_sha256 = h('other') WHERE name = 'data/' || h('d1')$$, $$SELECT immutable()$$);
SELECT replay('Review 3', 'P8: approval without a wait under a rule of 72 hours', 'refused: approvals_rule', $$SELECT single_request('0', hours => 0)$$);
SELECT replay('Review 3', 'P9: contents from a PBS whose version nobody tested', '0',
    $$SELECT queue('d', 'download', u('pbs of a'), NULL, 'guest new'); UPDATE integration_servers SET product_version = NULL$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('Review 3', 'P9: the same with a passed test for this version', '1',
    $$SELECT queue('d', 'download', u('pbs of a'), NULL, 'guest new'); INSERT INTO operation_tests VALUES ('pbs', '4.2.16', 'pbs.download', now(), 'x')$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('Review 3', 'P10: retention in PBS', 'refused: removal_plans_integration', $$SELECT plan('p', u('pbs of a'), 'retention', '{guest old}')$$);
CREATE FUNCTION made_by_worker(verifier text) RETURNS void LANGUAGE sql AS $$
    INSERT INTO shared_pool_members VALUES (u('org a'), u('operator'));
    SELECT ran('made', 'backup', u('repo 1'), 'worker a', 'succeeded');
    INSERT INTO recovery_points (id, organization_id, project_id, resource_id, repository_id, job_id, external_id, complete, claimed_at)
    SELECT u('made point'), organization_id, project_id, resource_id, repository_id, u('made'), h('made'), true, now() FROM recovery_points WHERE id = u('new');
    SELECT ran('job', 'check', u('repo 1'), verifier, 'succeeded');
    SELECT add_check('c', 'job', 'data', 'made point')
$$;
SELECT replay('Review 3', 'P11: the worker that made a backup verifies it', 'refused: the worker that made a backup does not verify it', $$SELECT made_by_worker('worker a')$$);
SELECT replay('Review 3', 'P11: another worker verifies it', 'accepted', $$SELECT made_by_worker('shared worker')$$);
SELECT replay('Review 3', 'P11: point that names a job of another organization', 'refused: recovery_points_made_by',
    $$SELECT ran('made', 'inventory', u('repo b'), 'worker b', 'succeeded');
      INSERT INTO recovery_points (organization_id, project_id, resource_id, repository_id, job_id, external_id, complete, claimed_at)
      SELECT organization_id, project_id, resource_id, repository_id, u('made'), h('made'), true, now() FROM recovery_points WHERE id = u('new')$$);
SELECT replay('Review 3', 'P12: forget without tries left', '0', $$SELECT ready_plan(); UPDATE jobs SET attempts_left = 0 WHERE id = u('f')$$, $$SELECT count(*) FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT replay('Review 3', 'P13: repository moved to another storage', 'refused: repositories keeps its history',
    $$SELECT new_bucket('org a'); SELECT new_storage('new bucket'); UPDATE repositories SET storage_id = u('new storage') WHERE id = u('repo 1')$$);
SELECT replay('Review 3', 'P14: second machine while the first can still write', 'refused: writer_accesses_one_machine',
    $$SELECT writer('w1', 'repo 1', 'machine 1', 'ending'); SELECT writer('w2', 'repo 1', 'machine 2')$$);
SELECT replay('Review 3', 'P15: decision that is four days old', 'false',
    $$UPDATE approvals SET requested_at = now() - interval '5 days', decided_at = now() - interval '4 days' WHERE id = u('approval')$$, $$SELECT use_approval(u('approval'), 'digest')$$);
SELECT replay('Review 3', 'P16: download with a used-up grant for enrollment: the job fails', 'failed', $$SELECT download_by_key('enroll', 0)$$, $$SELECT state_after_claim('d')$$);

SELECT replay('Other', 'agent in a project of another organization', 'refused: agents_project_id_organization_id_fkey', $$UPDATE agents SET project_id = u('project b') WHERE id = u('machine 1')$$);
SELECT replay('Other', 'same run reported twice', 'refused: jobs_run_key', $$SELECT queue('j', 'check', u('repo 1')); UPDATE jobs SET run_key = 'full check' WHERE id = u('j')$$);
SELECT replay('Other', 'run of an agent that names no schedule', 'refused: jobs_ordered_by', $$SELECT agent_backup('j', 'machine 1'); UPDATE jobs SET ordered_by_type = 'agent' WHERE id = u('j')$$);
SELECT replay('Other', 'run of an agent that names its schedule', 'accepted', $$SELECT agent_backup('j', 'machine 1'); UPDATE jobs SET ordered_by_type = 'agent', schedule_order = 1 WHERE id = u('j')$$);
