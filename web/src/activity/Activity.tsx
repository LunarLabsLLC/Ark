import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { Button, Dialog, DialogTrigger, Form, Heading, Modal, ModalOverlay } from "react-aria-components";
import { api, type Organization, type Schema } from "../api/client";
import { usePages } from "../api/data";
import { Field } from "../auth/Fields";
import { storagePath } from "../shell/pages";
import { auditRows, results } from "../storage/detail/History";
import { Results, Status, Time } from "../storage/Status";
import { lost } from "../storage/test/Report";
import { Copy, refusalReason } from "../ui/Feedback";
import { Foreign, visible } from "../ui/Foreign";
import "./activity.css";

type Filters = {
  action?: string;
  actor?: string;
  target?: string;
  result?: Schema["AuditResult"];
  since?: string;
  until?: string;
};

function filters(data: FormData): Filters {
  const read = (name: string) => String(data.get(name) ?? "").trim() || undefined;
  const date = (name: string) => {
    const value = read(name);
    return value && new Date(value).toISOString();
  };
  return {
    actor: read("actor"),
    target: read("target"),
    action: read("action"),
    result: read("result") as Filters["result"],
    since: date("since"),
    until: date("until"),
  };
}

export function Activity({ org }: { org?: Organization }) {
  const [filter, apply] = useState<Filters>({});
  const events = usePages<Schema["AuditEvent"]>(["access", "events", org?.id, filter], (page, signal) => {
    const query = { ...page, ...filter };
    return org
      ? api.GET("/orgs/{org}/audit-events", { params: { path: { org: org.id }, query }, signal })
      : api.GET("/admin/audit-events", { params: { query }, signal });
  });
  return (
    <section className="activity">
      <h2>{org ? "Audit log" : "Instance audit log"}</h2>
      <p>Nobody can change or remove audit events in Ark. The operator of the server can.</p>
      <Form
        autoComplete="off"
        onSubmit={(e) => {
          e.preventDefault();
          apply(filters(new FormData(e.currentTarget)));
        }}
        onReset={() => apply({})}
      >
        <Field label="Actor ID" name="actor" isRequired={false} />
        <Field label="Action" name="action" isRequired={false} />
        <Field label="Target ID" name="target" isRequired={false} />
        <label className="field">
          <span>Result</span>
          <select name="result">
            <option value="">All results</option>
            {(["done", "refused", "failed", "unknown"] as const).map((key) => (
              <option value={key} key={key}>
                {results[key][1]}
              </option>
            ))}
          </select>
        </label>
        <details>
          <summary>Time range</summary>
          <div className="pair">
            <label className="field">
              <span>From (local time)</span>
              <input type="datetime-local" name="since" />
            </label>
            <label className="field">
              <span>Before (local time)</span>
              <input type="datetime-local" name="until" />
            </label>
          </div>
        </details>
        <div className="storage-row end">
          <Button type="reset">Clear</Button>
          <Button
            type="submit"
            className="secondary"
            isPending={events.isFetching && !events.isFetchingNextPage}
          >
            Apply filters{events.isFetching && !events.isFetchingNextPage && <span className="spinner" />}
          </Button>
        </div>
      </Form>
      <Results
        query={events}
        empty={
          <p>{Object.values(filter).some(Boolean) ? "No events for these filters." : "No events yet."}</p>
        }
      >
        {(rows) => (
          <table aria-label="Audit events">
            <thead>
              <tr>
                {["Time", "Actor", "Action", "Target", "Result", "Source"].map((label) => (
                  <th scope="col" key={label}>
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {auditRows(rows).map(({ event, actor, order }) => {
                const [mark, result] = results[event.result];
                const target = event.target;
                return (
                  <tr key={event.id}>
                    <td>
                      <Time at={event.created_at} seconds />
                      {order && (
                        <small>
                          Requested <Time at={order.created_at} seconds />
                        </small>
                      )}
                    </td>
                    <td>
                      <Foreign value={actor.name || actor.type} />
                      {event.api_key_id && <small>API key</small>}
                    </td>
                    <td>
                      <DialogTrigger>
                        <Button>
                          <Foreign value={event.action} />
                        </Button>
                        <ModalOverlay isDismissable>
                          <Modal>
                            <Dialog>
                              {({ close }) => (
                                <>
                                  <Heading slot="title">
                                    <Foreign value={event.action} />
                                  </Heading>
                                  <div className="storage-row">
                                    <Status mark={mark}>{result}</Status>
                                    <Time at={event.created_at} seconds />
                                  </div>
                                  {mark === "unknown" && event.action.startsWith("storage.test") && (
                                    <p>{lost}</p>
                                  )}
                                  {event.reason && (
                                    <p>
                                      <Foreign value={refusalReason(event.reason) ?? event.reason} />
                                    </p>
                                  )}
                                  {org?.permissions.includes("backup:read") &&
                                    target.type === "storage" &&
                                    target.id && (
                                      <Link to={storagePath} params={{ org: org.id, storage: target.id }}>
                                        Open storage
                                      </Link>
                                    )}
                                  <div className="event-ids">
                                    {[
                                      ["Actor", actor.id, actor.name || actor.type],
                                      ["Target", target.id, target.name || target.type],
                                      ["Request", event.request_id],
                                      ["API key", event.api_key_id],
                                    ].map(
                                      ([label, value, name]) =>
                                        (value || name) && (
                                          <div key={label}>
                                            <span>
                                              {label}
                                              {name && (
                                                <>
                                                  {" "}
                                                  · <Foreign value={name} />
                                                </>
                                              )}
                                            </span>
                                            {value && (
                                              <>
                                                <code>
                                                  <Foreign value={value} />
                                                </code>
                                                <Copy label={`${label} ID`} value={value} />
                                              </>
                                            )}
                                          </div>
                                        ),
                                    )}
                                    {event.ip && (
                                      <div>
                                        <span>
                                          Source · <Foreign value={event.ip} />
                                        </span>
                                      </div>
                                    )}
                                  </div>
                                  <details>
                                    <summary>Event JSON</summary>
                                    <pre>
                                      {JSON.stringify(
                                        order ? [order, event] : event,
                                        (_, value) => (typeof value === "string" ? visible(value) : value),
                                        2,
                                      )}
                                    </pre>
                                  </details>
                                  <Button className="secondary" onPress={close}>
                                    Close
                                  </Button>
                                </>
                              )}
                            </Dialog>
                          </Modal>
                        </ModalOverlay>
                      </DialogTrigger>
                    </td>
                    <td>
                      <Foreign value={target.name || target.type || "—"} />
                    </td>
                    <td>
                      <Status mark={mark}>{result}</Status>
                    </td>
                    <td>
                      <Foreign value={event.ip || "—"} />
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </Results>
    </section>
  );
}
