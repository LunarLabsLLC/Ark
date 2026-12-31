import { Copy } from "../../ui/Feedback";
import { Foreign } from "../../ui/Foreign";
import type { Storage, Test } from "../data";
import { Status, Time } from "../Status";

const labels = {
  maintenance_writes: "Maintenance writes the test object",
  maintenance_reads: "Maintenance reads it",
  maintenance_asks_for_lock: "Maintenance checks the first version for a lock",
  maintenance_overwrites: "Maintenance overwrites it",
  maintenance_reads_first_version: "Maintenance reads the first version",
  reader_reads_first_version: "Reader reads the first version",
  reader_writes: "Reader writes the object",
  reader_deletes: "Reader deletes the object",
  maintenance_deletes_first_version: "Maintenance deletes the first version",
  reader_deletes_first_version: "Reader deletes the first version",
  first_version_remains: "The first version is read again",
  maintenance_deletes: "Maintenance deletes the object",
};

const problems = {
  reader_can_write: "Allowed. A reader must not be able to write.",
  reader_can_delete: "Allowed. A reader must not be able to delete.",
  can_delete_versions: "Allowed. Neither credential may delete a version.",
  no_versions: "This bucket keeps no versions. Ark cannot use it.",
  locked: "This bucket locks new objects. Ark cannot use it.",
  lock_unknown: "This bucket did not say whether new objects have a lock. Ark cannot use it.",
  right_missing: "The storage refused a required action. Check the credential policy.",
  wrong_content: "The object returned did not match the object Ark wrote.",
  version_gone: "Ark could no longer read the first version.",
  no_answer: "Ark could not connect to this address.",
  refusal_unclear: "Refused, but not clearly because the right is missing. This test does not count.",
  credential_closed: "Ark could no longer use a credential.",
  right_ended: "The person who started the test no longer has permission.",
  expired: "The test waited too long and did not start. Ark sent nothing.",
  interrupted:
    "The test did not finish. A test object and its versions may be left. Ark does not remove them. The next test uses a new name.",
};

export const lost = "Ark does not repeat a test by itself. The next test uses a new name.";

export function TestNotice() {
  return (
    <p>
      Ark writes one test object below <code>ark-test-…/</code> in your prefix, overwrites it and deletes it.
      Its versions stay in the bucket because Ark may not delete a version. It lists nothing, reads nothing
      else and sets no lock.
    </p>
  );
}

export function Limits({ item }: { item: Storage }) {
  const keys = [item.reader, item.maintenance];
  const together = keys[0].created_at === keys[1].created_at && keys[0].created_by === keys[1].created_by;
  return (
    <div className="limits">
      <p>
        This test shows what these two credentials did with one test object. It does not show that they are
        limited to this bucket or this prefix, or that they cannot bypass a lock.
      </p>
      <p>
        Both policies are reported to deny <code>s3:BypassGovernanceRetention</code>.{" "}
        {(together ? [item.reader] : keys).map((k) => (
          <span key={k.id}>
            Stated by <Foreign value={k.created_by} /> on <Time at={k.created_at} /> for{" "}
            {together ? "both keys" : k.identity}.{" "}
          </span>
        ))}
        Not tested by Ark.
      </p>
    </div>
  );
}

const facts = {
  versioning: "Versioning",
  multipart: "Multipart",
  object_lock: "Object Lock enabled",
  expiration: "Expiration reported",
};
const results = {
  running: "Testing",
  passed: "Passed",
  failed: "Test failed",
  stopped: "Test stopped",
  unknown: "Outcome unknown",
};

export function Report({ item, request }: { item: Storage; request?: string | null }) {
  const run = item.last_test;
  if (!run) return <p>No test at this address.</p>;
  const last = run.steps.at(-1);
  return (
    <div className="report">
      <div className="storage-row">
        <h3 aria-live="polite" data-state={run.state}>
          {results[run.state]}
        </h3>
        <p>
          <Time at={run.ended_at ?? run.started_at} /> · <Foreign value={run.started_by} />
        </p>
      </div>
      {run.state === "unknown" && (
        <p className="caution">{lost}</p>
      )}
      {run.state === "failed" && (
        <p className="danger">Ark cannot use this storage with the credentials tested.</p>
      )}
      {!run.steps.length && run.state === "running" && <Status mark="testing">Waiting to start</Status>}
      <ol className="test-lines">
        {run.steps.map((line) => {
          const decisive = line === last && run.problem;
          const mustRefuse = [
            "reader_writes",
            "reader_deletes",
            "maintenance_deletes_first_version",
            "reader_deletes_first_version",
          ].includes(line.step);
          return (
            <li key={line.step}>
              <span>{labels[line.step]}</span>
              {decisive ? (
                <Status mark={run.state === "failed" ? "failed" : "caution"}>
                  {problems[decisive]}
                  {decisive === "no_answer" &&
                    mustRefuse &&
                    " No answer is not a refusal. This test does not count."}
                </Status>
              ) : line.outcome === null ? (
                run.state === "running" && item.state === "testing" ? (
                  <Status mark="testing">Running</Status>
                ) : (
                  <Status mark="unknown">Unknown</Status>
                )
              ) : line.outcome === "no_answer" ? (
                <Status mark="failed">{problems.no_answer}</Status>
              ) : (
                <Status mark="normal">
                  {line.outcome === "refused" ? "Refused, as it should be" : "Passed"}
                </Status>
              )}
            </li>
          );
        })}
      </ol>
      {!last && run.problem && <p>{problems[run.problem]}</p>}
      {run.problem === "no_answer" && request && (
        <div className="request">
          Request{" "}
          <code>
            <Foreign value={request} />
          </code>
          <Copy value={request} label="request ID" />
        </div>
      )}
      <dl className="facts">
        {(Object.keys(facts) as (keyof typeof facts)[]).map((key) => (
          <div key={key}>
            <dt>{facts[key]}</dt>
            <dd>{run.abilities[key] == null ? "Unknown" : run.abilities[key] ? "Yes" : "No"}</dd>
          </div>
        ))}
        <div>
          <dt>Addressing</dt>
          <dd>{item.addressing === "path" ? "Path" : "Virtual host"}</dd>
        </div>
      </dl>
    </div>
  );
}

const kinds = {
  version: "Version ID",
  delete_marker: "Delete marker",
  unfinished_upload: "Unfinished upload",
};

export function Remains({ object, left }: Pick<Test, "object" | "left">) {
  return (
    <div className="remains">
      <div>
        <span>Object</span>
        <code>
          <Foreign value={object} />
        </code>
        <Copy value={object} label="object name" />
      </div>
      {left.map(({ kind, id }, i) => (
        <div key={id ?? `${kind}-${i}`}>
          <span>{kinds[kind]}</span>
          {id === null ? (
            <span>Unknown</span>
          ) : (
            <>
              <code>
                <Foreign value={id} />
              </code>
              <Copy value={id} label={kinds[kind]} />
            </>
          )}
        </div>
      ))}
    </div>
  );
}
