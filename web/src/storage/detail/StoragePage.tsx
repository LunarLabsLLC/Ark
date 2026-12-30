import { Navigate, useLocation, useNavigate } from "@tanstack/react-router";
import { storageTabs } from "../../shell/pages";
import { useRef } from "react";
import { Button, Tab, TabList, TabPanel, Tabs } from "react-aria-components";
import type { Account, Organization } from "../../api/client";
import { Failure, stopped, Waiting } from "../../ui/Feedback";
import { Foreign } from "../../ui/Foreign";
import { Keys, useKeys } from "../credentials/Keys";
import { type Access, denied, identities, names, type Storage, useStorage } from "../data";
import { KeyState, StorageState } from "../Status";
import { Limits, Report, TestNotice } from "../test/Report";
import { Actions } from "./Actions";
import { History, LeftByTests } from "./History";

export function StoragePage({ id, org, account }: { id: string; org: Organization; account: Account }) {
  const access = { path: { org: org.id, storage: id }, token: account.csrf_token };
  const { record, test } = useStorage(access);
  if (record.isPending)
    return (
      <div className="skeleton">
        <Waiting retry={record.refetch} />
      </div>
    );
  if (!record.data || denied(record.error)) return <Failure error={record.error} retry={record.refetch} />;
  return (
    <>
      {record.error && (
        <Failure
          error={record.error}
          partial="Refresh failed. Showing the last response."
          retry={record.refetch}
        />
      )}
      <Detail item={record.data} org={org} access={access} test={test} />
    </>
  );
}

function Detail({
  item,
  org,
  access,
  test,
}: {
  item: Storage;
  org: Organization;
  access: Access;
  test: ReturnType<typeof useStorage>["test"];
}) {
  const navigate = useNavigate();
  const tab = useLocation({ select: ({ pathname }) => pathname.split("/")[5] ?? "summary" });
  const select = (key: keyof typeof storageTabs) =>
    void navigate({ to: storageTabs[key], params: access.path, resetScroll: false });
  const summary = useRef<HTMLDivElement>(null);
  const manage = org.permissions.includes("repository:manage");
  const canTest = manage && !["removed", "stopped"].includes(item.state);
  const testing = test.isPending || item.state === "testing";
  const history = org.permissions.includes("audit:read");
  const keys = useKeys(access.path, item, manage);
  const run = item.last_test;
  if (tab === "credentials" && !manage)
    return <Navigate to={storageTabs.summary} params={access.path} replace />;
  return (
    <>
      <div className="storage-row">
        <h1>
          <Foreign value={item.name} />
        </h1>
        <div aria-live="polite">
          <StorageState item={item} />
        </div>
        {manage && item.state !== "removed" && (
          <div className="storage-row push">
            <Actions item={item} access={access} />
          </div>
        )}
      </div>
      <dl className="facts">
        <div>
          <dt>Provider</dt>
          <dd>
            <Foreign value={item.provider} />
          </dd>
        </div>
        <div>
          <dt>Address</dt>
          <dd>
            <code>
              <Foreign value={item.address} />
            </code>
          </dd>
        </div>
        <div>
          <dt>Bucket / prefix</dt>
          <dd>
            <code>
              <Foreign value={item.bucket} />/<Foreign value={item.prefix} />
            </code>
          </dd>
        </div>
        <div>
          <dt>Region</dt>
          <dd>
            <Foreign value={item.region} />
          </dd>
        </div>
        {identities.map((role) => {
          const newest = manage && !denied(keys.error) && keys.rows.find((key) => key.identity === role);
          return (
            <div key={role}>
              <dt>{names[role]}</dt>
              <dd>
                <KeyState item={item[role]} />
              </dd>
              {newest && newest.id !== item[role].id && (
                <dd>
                  Replacement · <KeyState item={newest} />
                </dd>
              )}
            </div>
          );
        })}
      </dl>
      {item.state === "stopped" && <p className="caution">{stopped}</p>}
      {item.state === "removed" && <p>Ark no longer uses this storage. Its record and the bucket remain.</p>}
      <Tabs selectedKey={tab} onSelectionChange={(key) => select(key as keyof typeof storageTabs)}>
        <TabList aria-label="Storage">
          <Tab id="summary" ref={summary}>
            Summary
          </Tab>
          {manage && <Tab id="credentials">Credentials</Tab>}
          <Tab id="history">History</Tab>
        </TabList>
        <TabPanel id="summary">
          <section className="block">
            <div className="storage-row">
              <h2>Last test</h2>
              {canTest && (
                <Button className="primary push" isPending={testing} onPress={() => test.mutate()}>
                  {run ? "Test again" : "Test storage"}
                  {testing && <span className="spinner" />}
                </Button>
              )}
            </div>
            {canTest && (run ? <p>Each test leaves new versions in the bucket.</p> : <TestNotice />)}
            {test.error && <Failure error={test.error} />}
            {manage && keys.error && (
              <Failure error={keys.error} retry={keys.refetch} partial="Replacement status unavailable." />
            )}
            {manage &&
              !denied(keys.error) &&
              keys.rows.some((k) => k.state === "untested" && k.id !== item[k.identity].id) && (
                <p className="caution">
                  A replacement is waiting for a test. Ark switches keys only after it passes.
                </p>
              )}
            <Report item={item} request={test.data?.run.id === run?.id ? test.data?.request : null} />
            <Limits item={item} />
          </section>
          {run?.state !== "running" && <LeftByTests key={run?.id} path={access.path} />}
        </TabPanel>
        {manage && (
          <TabPanel id="credentials">
            <Keys
              access={access}
              item={item}
              query={keys}
              ready={() => {
                select("summary");
                summary.current?.focus();
              }}
            />
          </TabPanel>
        )}
        <TabPanel id="history">
          {tab !== "history" ? null : history ? (
            <History key={item.state} path={access.path} item={item} />
          ) : (
            <p>Ask an organization owner for audit:read to see this storage’s history.</p>
          )}
        </TabPanel>
      </Tabs>
    </>
  );
}
