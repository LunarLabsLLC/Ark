import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useContext, useEffect, useRef, useState } from "react";
import { Button } from "react-aria-components";
import { type Account, api, type Organization, payload, Problem, type Schema } from "../../api/client";
import { ReturnDraft, usePageState } from "../../auth/resume";
import { storagePath } from "../../shell/pages";
import { Copy, Failure, stopped, Waiting } from "../../ui/Feedback";
import { Foreign, pageTitle, visible } from "../../ui/Foreign";
import { Stage } from "../../ui/Stage";
import { CredentialForm, type Place } from "../credentials/CredentialForm";
import { behindSignIn, denied, identities, names, type Storage, useStorage } from "../data";
import { StorageState } from "../Status";
import { Limits, Remains, Report, TestNotice } from "../test/Report";
import { Where } from "./Where";
import "./setup.css";

const steps = ["Where", "Owner", "Credentials", "Test", "Summary"] as const;
type Step = (typeof steps)[number];
const titles = {
  Where: "Add storage",
  Owner: "Bucket owner",
  Credentials: "Add credentials",
  Test: "Test storage",
  Summary: "Test summary",
};

export function Setup({ org, account }: { org: Organization; account: Account }) {
  const draft = useContext(ReturnDraft);
  const [step, go] = useState<Step>(() => steps.find((item) => item === draft?.step) ?? "Where");
  const [place, setPlace] = useState<Place | undefined>(draft?.place);
  const [policies, setPolicies] = useState<Schema["BucketCheck"]["policies"]>();
  const [saved, save] = useState<Storage>();
  const storage = saved?.id ?? draft?.saved;
  usePageState({ step, place, saved: storage });
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (step !== "Where") heading.current?.focus({ preventScroll: true });
    window.scrollTo(0, 0);
  }, [step]);
  const back = storage
    ? { to: storagePath, params: { org: org.id, storage } }
    : { to: "/o/$org/storages", params: { org: org.id } };
  return (
    <Stage
      wide
      tools={
        <Link {...back} replace>
          Close
        </Link>
      }
    >
      <title>{pageTitle(titles[step], org.name)}</title>
      <ol className="steps" aria-label="Add storage">
        {steps.map((s, i) => {
          const done = i < steps.indexOf(step);
          return (
            <li key={s} aria-current={step === s ? "step" : undefined} data-done={done}>
              {done && (!storage || s === "Test") ? <Button onPress={() => go(s)}>{s}</Button> : s}
            </li>
          );
        })}
      </ol>
      <h1 tabIndex={-1} ref={heading}>
        {titles[step]}
      </h1>
      <p>
        <Foreign value={org.name} />
        {place && step !== "Where" && (
          <>
            {" "}
            ·{" "}
            <code>
              <Foreign value={place.bucket} />/<Foreign value={place.prefix} />
            </code>
          </>
        )}
      </p>
      {step === "Where" && (
        <Where
          place={place}
          next={(value) => {
            setPlace(value);
            go("Owner");
          }}
        />
      )}
      {(step === "Owner" || (step === "Credentials" && !policies)) && place && (
        <Owner
          resume={step === "Credentials"}
          org={org.id}
          place={place}
          next={(value) => {
            setPolicies(value);
            go("Credentials");
          }}
        />
      )}
      {step === "Credentials" && place && policies && (
        <CredentialForm
          org={org.id}
          token={account.csrf_token}
          place={place}
          before={<Policies policies={policies} provider={place.provider} />}
          added={(item) => {
            save(item);
            go("Test");
          }}
        />
      )}
      {storage && (
        <TestStep
          storage={storage}
          org={org.id}
          token={account.csrf_token}
          saved={saved}
          summary={step === "Summary"}
          started={() => heading.current?.focus({ preventScroll: true })}
          next={() => go("Summary")}
        />
      )}
    </Stage>
  );
}

function Owner({
  resume,
  org,
  place,
  next,
}: {
  resume: boolean;
  org: string;
  place: Place;
  next: (value: Schema["BucketCheck"]["policies"]) => void;
}) {
  const { provider, address, bucket, prefix } = place;
  const check = behindSignIn(
    useQuery({
      queryKey: ["storages", org, "bucket-check", place],
      refetchOnWindowFocus: false,
      queryFn: async ({ signal }) => {
        const answer = await api.GET("/orgs/{org}/bucket-check", {
          params: { path: { org }, query: { provider, address, bucket, prefix } },
          signal,
        });
        return { ...payload(answer), request: answer.response.headers.get("X-Request-Id") ?? undefined };
      },
    }),
  );
  useEffect(() => {
    if (resume && check.data?.usable && !check.error) next(check.data.policies);
  }, [resume, check.data, check.error, next]);
  if (check.error)
    return (
      <Failure
        error={check.error}
        retry={check.refetch}
        hint="Return to Where to change the storage details."
      />
    );
  if (!check.data)
    return (
      <div className="skeleton">
        <Waiting retry={check.refetch} />
      </div>
    );
  const result = check.data;
  return (
    <div className="stage-body">
      <p>
        Ark checked the operator’s record for{" "}
        <code>
          <Foreign value={provider} />
        </code>{" "}
        at{" "}
        <code>
          <Foreign value={address} />
        </code>
        . It sent nothing to the storage.
      </p>
      {result.usable ? (
        <>
          <p>This bucket is recorded for your organization.</p>
          <Button className="primary" onPress={() => next(result.policies)}>
            Continue to credentials
          </Button>
        </>
      ) : (
        <>
          {result.used_by ? (
            <p>
              The storage{" "}
              <Link to={storagePath} params={{ org, storage: result.used_by.id }}>
                <Foreign value={result.used_by.name} />
              </Link>{" "}
              already uses this bucket.
            </p>
          ) : (
            <>
              <Failure error={new Problem(409, "bucket_unusable", result.request)} />
              <h2>For the operator</h2>
              <p>
                Run these on the server that runs Ark. They cannot be run from here. Use the last command only
                if Proxmox Backup Server uses no buckets.
              </p>
              {result.commands.map((cmd) => (
                <div key={cmd} className="command">
                  <code>
                    <Foreign value={cmd} />
                  </code>
                  <Copy value={cmd} label="command" />
                </div>
              ))}
            </>
          )}
          <Button className="primary" isPending={check.isFetching} onPress={() => void check.refetch()}>
            Check again{check.isFetching && <span className="spinner" />}
          </Button>
        </>
      )}
    </div>
  );
}

function Policies({ policies, provider }: { policies: Schema["BucketCheck"]["policies"]; provider: string }) {
  return (
    <div className="policies">
      {provider.startsWith("versitygw") && (
        <p>
          VersityGW uses one bucket policy. Combine both sets of statements and add{" "}
          <code>{'"Principal": {"AWS": "<access key ID>"}'}</code> to each with the corresponding key ID.
        </p>
      )}
      {provider.startsWith("ceph") && (
        <p>
          Give each policy to an IAM user of a Ceph RGW account. For other users, combine both sets of
          statements in the bucket policy and add{" "}
          <code>{'"Principal": {"AWS": "arn:aws:iam:::user/<user ID>"}'}</code> to each with the corresponding
          user ID.
        </p>
      )}
      {identities.map((role) => (
        <div key={role} className="policy">
          <details>
            <summary>{names[role]} policy</summary>
            <pre>
              <code>
                <bdi>{policies[role].split("\n").map(visible).join("\n")}</bdi>
              </code>
            </pre>
          </details>
          <Copy value={policies[role]} label={`${role} policy`} />
        </div>
      ))}
    </div>
  );
}

function TestStep({
  storage,
  org,
  token,
  saved,
  summary,
  started,
  next,
}: {
  org: string;
  token: string;
  storage: string;
  saved?: Storage;
  summary: boolean;
  started: () => void;
  next: () => void;
}) {
  const path = { org, storage };
  const { record, test } = useStorage({ path, token }, saved);
  if (record.isPending) return <Waiting retry={record.refetch} />;
  if (denied(record.error) || !record.data) return <Failure error={record.error} retry={record.refetch} />;
  const item = record.data;
  const run = item.last_test;
  return (
    <div className="stage-body">
      <div className="storage-row" aria-live="polite">
        <h2>
          <Foreign value={item.name} />
        </h2>
        <StorageState item={item} />
      </div>
      {record.error && (
        <Failure
          error={record.error}
          retry={record.refetch}
          partial="Refresh failed. Showing the last response."
        />
      )}
      {item.state === "stopped" ? (
        <p className="caution">{stopped}</p>
      ) : item.state === "removed" ? (
        <p>This storage was removed.</p>
      ) : (
        !run && (
          <>
            <TestNotice />
            <Button
              className="primary"
              isPending={test.isPending}
              onPress={() => test.mutate(undefined, { onSuccess: started })}
            >
              Start test{test.isPending && <span className="spinner" />}
            </Button>
          </>
        )
      )}
      {test.error && <Failure error={test.error} />}
      {run && <Report item={item} request={test.data?.run.id === run.id ? test.data.request : null} />}
      {summary && run ? (
        <>
          <h2>Left by this test</h2>
          <Remains {...run} />
          <Limits item={item} />
          <p>This Ark makes no backups yet.</p>
          <Link className="finish" to={storagePath} params={path} replace>
            Done
          </Link>
        </>
      ) : (
        run &&
        run.state !== "running" && (
          <Button className="primary" onPress={next}>
            View summary
          </Button>
        )
      )}
    </div>
  );
}
