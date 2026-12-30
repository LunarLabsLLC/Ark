import { usePages } from "../../api/data";
import { createLink, useNavigate, useSearch } from "@tanstack/react-router";
import { Button, Cell, Column, Link, Row, Table, TableBody, TableHeader } from "react-aria-components";
import { api, type Organization } from "../../api/client";
import { Foreign, visible } from "../../ui/Foreign";
import { Icon } from "../../ui/Icon";
import { storagePath } from "../../shell/pages";
import { identities, names, type Storage } from "../data";
import { expired, Results, StorageState, Time } from "../Status";

const RowLink = createLink(Link);
const order = ["stopped", "test_failed", "test_unknown", "not_tested"];

function nextEnd(s: Storage) {
  return identities
    .map((role) => s[role])
    .filter((key) => key.expires_at)
    .sort((a, b) => Date.parse(a.expires_at ?? "") - Date.parse(b.expires_at ?? ""))[0];
}

function rank(item: Storage) {
  const priority = order.indexOf(item.state);
  if (priority >= 0) return priority;
  const end = nextEnd(item);
  if (end && expired(end)) return 4;
  if (end?.expires_at && Date.parse(end.expires_at) <= Date.now() + 7 * 86400000) return 5;
  return 6;
}

export function StorageList({ org, overview }: { org: Organization; overview: boolean }) {
  const search = useSearch({ strict: false });
  const removed = !overview && search.removed === true;
  const navigate = useNavigate();
  const canAdd = org.permissions.includes("repository:manage");
  if (!org.permissions.includes("backup:read"))
    return <p>Ask an organization owner for backup:read to see storage status.</p>;
  return (
    <>
      <div className="storage-row list-tools">
        {overview ? (
          <h2>Needs attention</h2>
        ) : (
          <>
            <h2>{removed ? "Removed storages" : "Registered storages"}</h2>
            <Button
              className="secondary"
              aria-pressed={removed}
              onPress={() =>
                void navigate({
                  to: "/o/$org/storages",
                  params: { org: org.id },
                  search: removed ? {} : { removed: true },
                })
              }
            >
              <Icon name="history" />
              Removed
            </Button>
          </>
        )}
        {!overview && canAdd && (
          <Button
            className="primary"
            onPress={() => void navigate({ to: storagePath, params: { org: org.id, storage: "new" } })}
          >
            <Icon name="add" />
            Add storage
          </Button>
        )}
      </div>
      <Rows org={org.id} removed={removed} overview={overview} canAdd={canAdd} />
      {overview && (
        <p className="release">This Ark makes no backups yet. This release registers and tests storage.</p>
      )}
    </>
  );
}

function Rows({
  org,
  removed,
  overview,
  canAdd,
}: {
  org: string;
  removed: boolean;
  overview: boolean;
  canAdd: boolean;
}) {
  const navigate = useNavigate();
  const list = usePages(
    ["storages", org, "list", removed],
    (query, signal) =>
      api.GET("/orgs/{org}/storages", {
        params: { path: { org }, query: { ...query, removed: removed ? "true" : undefined } },
        signal,
      }),
    (s) => s.state === "testing",
  );
  const open = (storage: string) => ({ to: storagePath, params: { org, storage } });
  return (
    <Results
      query={list}
      showHeader
      empty={
        <section className="unavailable">
          <span className="tile">
            <Icon name="storage" weight="duotone" />
          </span>
          <div>
            <h3>{removed ? "No removed storages" : "No storage yet"}</h3>
            {!removed && (
              <p>
                {canAdd
                  ? "Add a place where this Ark may keep data."
                  : "An organization owner can register a storage."}
              </p>
            )}
          </div>
          {overview && canAdd && (
            <Button className="primary" onPress={() => void navigate(open("new"))}>
              Add storage
            </Button>
          )}
        </section>
      }
    >
      {(rows) => {
        const items = removed
          ? rows
          : rows.filter((item) => !overview || rank(item) < 6).sort((a, b) => rank(a) - rank(b));
        if (!items.length && !list.isPending)
          return (
            !list.error &&
            !list.hasNextPage && (
              <p>
                Nothing needs you right now. Checked <Time at={new Date(list.dataUpdatedAt).toISOString()} />.
              </p>
            )
          );
        return (
          <Table
            aria-label="Storages"
            className="stores"
            onRowAction={(id) => void navigate(open(String(id)))}
          >
            <TableHeader>
              <Column isRowHeader>Name</Column>
              <Column>State</Column>
              <Column>Bucket / prefix</Column>
              <Column>Credential ends</Column>
              <Column>Added</Column>
            </TableHeader>
            <TableBody>
              {items.map((item) => {
                const end = nextEnd(item);
                return (
                  <Row key={item.id} id={item.id} textValue={visible(item.name)}>
                    <Cell>
                      <RowLink {...open(item.id)} className="store-link">
                        <span className="tile">
                          <Icon name="storage" weight="duotone" />
                        </span>
                        <span>
                          <Foreign value={item.name} />
                          <small>
                            <Foreign value={item.provider} />
                          </small>
                        </span>
                      </RowLink>
                    </Cell>
                    <Cell>
                      <StorageState item={item} />
                    </Cell>
                    <Cell>
                      <code>
                        <Foreign value={item.bucket} />/<Foreign value={item.prefix} />
                      </code>
                    </Cell>
                    <Cell>
                      {end?.expires_at ? (
                        <span className={expired(end) ? "danger" : undefined}>
                          {names[end.identity]} {expired(end) ? "expired" : "ends"}
                          <small>
                            <Time at={end.expires_at} />
                          </small>
                        </span>
                      ) : (
                        "No end date"
                      )}
                    </Cell>
                    <Cell>
                      <Time at={item.created_at} />
                      <small>
                        <Foreign value={item.created_by} />
                      </small>
                    </Cell>
                  </Row>
                );
              })}
            </TableBody>
          </Table>
        );
      }}
    </Results>
  );
}
