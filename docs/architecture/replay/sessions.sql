CREATE EXTENSION IF NOT EXISTS dblink;
SELECT dblink_connect(n, 'dbname=' || current_database()) FROM unnest(ARRAY['one', 'two']) n;

CREATE FUNCTION second_session(part text, name text, expected text, first text, second text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    waited boolean;
    got text;
BEGIN
    PERFORM dblink_exec('one', 'BEGIN');
    PERFORM * FROM dblink('one', first) AS t (x text);
    PERFORM dblink_exec('two', 'BEGIN');
    PERFORM dblink_send_query('two', second);
    PERFORM pg_sleep(0.5);
    waited := dblink_is_busy('two') = 1;
    PERFORM dblink_exec('one', 'COMMIT');
    BEGIN
        SELECT x INTO got FROM dblink_get_result('two') AS t (x text);
        got := coalesce(got, 'nothing');
    EXCEPTION WHEN OTHERS THEN
        got := 'refused: ' || SQLERRM;
    END;
    PERFORM * FROM dblink_get_result('two', false) AS t (x text);
    PERFORM dblink_exec('two', 'ROLLBACK');
    INSERT INTO results (part, name, expected, got)
    VALUES (part, name, expected, CASE WHEN waited THEN 'waited, ' ELSE 'did not wait, ' END || got);
END $$;

UPDATE resources SET minimum_good = 2 WHERE id = u('files 1');
SELECT second_session('Two sessions', 'two plans, two repositories, minimum of 2: the second one', 'waited, refused: removal refused: present, successful, verified',
    $$SELECT plan('first', u('repo 1'), 'retention', '{old}')::text$$, $$SELECT plan('second', u('repo 2'), 'retention', '{copy}')::text$$);
SELECT second_session('Two sessions', 'hold while a plan for the same machine is being written', 'waited, placed',
    $$SELECT plan('guest', u('pbs of a'), 'selected', '{guest old}')::text$$,
    $$WITH x AS (INSERT INTO holds (organization_id, recovery_point_id, reason) VALUES (u('org a'), u('guest old'), 'x') RETURNING 1) SELECT 'placed' FROM x$$);
SELECT queue('q1', 'check', u('repo 2'));
SELECT queue('q2', 'check', u('repo 2'));
SELECT second_session('Two sessions', 'two servers ask at the same time: the second gets the other job', 'did not wait, other job',
    $$SELECT job_id::text FROM claim_job(u('worker a'), NULL, '2 minutes')$$,
    $$SELECT CASE WHEN job_id = (SELECT id FROM jobs WHERE id IN (u('q1'), u('q2')) ORDER BY priority DESC, planned_for LIMIT 1) THEN 'same job' ELSE 'other job' END FROM claim_job(u('worker a'), NULL, '2 minutes')$$);
SELECT queue('q3', 'create_repository', u('repo b'));
SELECT queue('q4', 'create_repository', u('repo b'));
SELECT second_session('Two sessions', 'two changes of one repository at the same time', 'waited, refused: duplicate key value violates unique constraint "reservations_exclusive_key"',
    $$SELECT job_id::text FROM claim_job(u('worker b'), NULL, '2 minutes')$$, $$SELECT job_id::text FROM claim_job(u('worker b'), NULL, '2 minutes')$$);
UPDATE reservations SET stopped_how = 'reported', reconciled_at = now(), released_at = now();
UPDATE jobs SET state = 'failed', finished_at = now() WHERE state IN ('queued', 'running');
SELECT queue('q5', 'create_repository', u('repo b'));
SELECT queue('q6', 'check', u('repo b'));
SELECT second_session('Two sessions', 'a change and a check of one repository at the same time', 'waited, refused: conflicting key value violates exclusion constraint "reservations_no_mix"',
    $$SELECT job_id::text FROM claim_job(u('worker b'), NULL, '2 minutes')$$, $$SELECT job_id::text FROM claim_job(u('worker b'), NULL, '2 minutes')$$);
SELECT second_session('Two sessions', 'one approval used by two servers', 'waited, false',
    $$SELECT use_approval(u('approval'), 'digest')::text$$, $$SELECT use_approval(u('approval'), 'digest')::text$$);
UPDATE reservations SET stopped_how = 'reported', reconciled_at = now(), released_at = now() WHERE released_at IS NULL;
SELECT second_session('Two sessions', 'Phase 1: one bucket recorded for two organizations at the same time', 'waited, refused: duplicate key value violates unique constraint "bucket_owners_bucket_key"',
    $$INSERT INTO bucket_owners (provider, bucket, organization_id) VALUES ('one', 'race', u('org a')) RETURNING 'recorded'$$,
    $$INSERT INTO bucket_owners (provider, bucket, organization_id) VALUES ('one', 'race', u('org b')) RETURNING 'recorded'$$);
SELECT reader();
SELECT second_session('Two sessions', 'Phase 1: PBS found in a bucket while a credential is being opened', 'waited, set',
    $$SELECT opened()$$, $$UPDATE bucket_owners SET conflict_since = now() WHERE id = u('bucket a') RETURNING 'set'$$);
SELECT second_session('Two sessions', 'P17: PBS found in a bucket while a writer is being issued', 'waited, set',
    $$SELECT writer('w', 'repo 2', 'machine 2')::text$$, $$UPDATE bucket_owners SET conflict_since = now() WHERE id = u('bucket a') RETURNING 'set'$$);
SELECT second_session('Two sessions', 'P17: the other way round', 'waited, refused: this storage gives no such access',
    $$UPDATE bucket_owners SET conflict_since = now() WHERE id = u('bucket a') RETURNING 'set'$$, $$SELECT writer('w1', 'repo 1', 'machine 1')::text$$);
UPDATE bucket_owners SET conflict_since = NULL;
SELECT second_session('Two sessions', 'P17: writer issued while a removal takes its place', 'waited, refused: this repository is closed for writers',
    $$SELECT plan_takes_its_place(u('first'))::text$$, $$SELECT writer('w1', 'repo 1', 'machine 1')::text$$);
SELECT download_by_key();
SELECT second_session('Two sessions', 'the last use of a grant by two servers', 'waited, false',
    $$SELECT use_grant(u('g'), u('key a'), 'release_contents', u('files 1'), '"download"')::text$$, $$SELECT use_grant(u('g'), u('key a'), 'release_contents', u('files 1'), '"download"')::text$$);
SELECT dblink_disconnect(n) FROM unnest(ARRAY['one', 'two']) n;
