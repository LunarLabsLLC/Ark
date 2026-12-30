import { usePages } from "../../api/data";
import { api, type Schema } from "../../api/client";
import { Copy } from "../../ui/Feedback";
import { Foreign } from "../../ui/Foreign";
import type { Path, Storage, Test } from "../data";
import { Results, Status, Time } from "../Status";
import { lost, Remains } from "../test/Report";

export function LeftByTests({ path }: { path: Path }) {
  const tests = usePages(["storages", path.org, path.storage, "tests"], (query, signal) =>
    api.GET("/orgs/{org}/storages/{storage}/tests", { params: { path, query }, signal }),
  );
  return (
    <section className="block">
      <h2>Left by tests</h2>
      <p>Ark cannot delete these. Whoever owns the bucket can, with an account of their own.</p>
      <Results query={tests} empty={<p>No tests yet.</p>}>
        {(runs) =>
          runs.map((run) => (
            <div className="entry" key={run.id}>
              <Time at={run.started_at} seconds />
              <Remains {...run} />
            </div>
          ))
        }
      </Results>
    </section>
  );
}

const actions: Record<string, string> = {
  "storage.create": "Storage added",
  "storage.update": "Storage changed",
  "storage.remove": "Storage removed",
  "storage.credential": "Credential stored",
  "storage.test": "Storage test",
  "storage.test_result": "Storage test",
};
export const results = {
  done: ["normal", "Allowed"],
  refused: ["failed", "Refused"],
  failed: ["failed", "Failed"],
  unknown: ["unknown", "Unknown"],
  intent: ["unknown", "Unknown"],
  running: ["testing", "Testing"],
} as const;

function TestDetails({ event }: { event: Schema["AuditEvent"] }) {
  const { object, left = [] } = event.details;
  if (
    typeof object === "string" &&
    Array.isArray(left) &&
    left.every(
      (part) =>
        part &&
        ["version", "delete_marker", "unfinished_upload"].includes(part.kind) &&
        (typeof part.id === "string" || part.id === null),
    )
  ) {
    return <Remains object={object} left={left as Test["left"]} />;
  }
  return null;
}

export function auditRows(rows: Schema["AuditEvent"][]) {
  const ended = new Set(rows.filter((e) => e.action === "storage.test_result").map((e) => e.details.test));
  const orders = new Map(rows.filter((e) => e.result === "intent").map((e) => [e.details.test, e]));
  return rows
    .filter((event) => event.result !== "intent" || !ended.has(event.details.test))
    .map((event) => {
      const order = event.action === "storage.test_result" ? orders.get(event.details.test) : undefined;
      const actor = event.actor.type === "unknown" && order ? order.actor : event.actor;
      return { event, order, actor };
    });
}

export function History({ path, item }: { path: Path; item: Storage }) {
  const events = usePages(["storages", path.org, path.storage, "history"], (query, signal) =>
    api.GET("/orgs/{org}/audit-events", {
      params: { path: { org: path.org }, query: { ...query, target: path.storage } },
      signal,
    }),
  );
  const running = item.state === "testing" ? item.last_test?.id : undefined;
  return (
    <Results query={events} empty={<p>No events for this storage.</p>}>
      {(rows) => {
        return auditRows(rows).map(({ event, order, actor }) => {
          const now = event.result === "intent" && !!running && event.details.test === running;
          const [mark, result] = results[now ? "running" : event.result];
          return (
            <div className="entry" key={event.id}>
              <div className="audit">
                <div>
                  <Time at={event.created_at} seconds />
                  {order && (
                    <small>
                      Requested <Time at={order.created_at} seconds />
                    </small>
                  )}
                </div>
                <strong>
                  <Foreign value={actions[event.action] ?? event.action} />
                </strong>
                <Status mark={mark}>{result}</Status>
                <span>
                  {actor.type === "operator" ? "Operator" : <Foreign value={actor.name || actor.type} />}
                </span>
              </div>
              {mark === "unknown" && <p className="caution">{lost}</p>}
              {event.reason && (
                <code>
                  <Foreign value={event.reason} />
                </code>
              )}
              {event.action === "storage.test_result" && (
                <div className="request">
                  Request{" "}
                  <code>
                    <Foreign value={event.request_id} />
                  </code>
                  <Copy label="request ID" value={event.request_id} />
                </div>
              )}
              <TestDetails event={event} />
            </div>
          );
        });
      }}
    </Results>
  );
}
