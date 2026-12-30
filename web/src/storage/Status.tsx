import type { usePages } from "../api/data";
import type { ReactNode } from "react";
import { Button } from "react-aria-components";
import { Failure, Waiting } from "../ui/Feedback";
import { Icon } from "../ui/Icon";
import { type Credential, denied, type Storage } from "./data";

export function Time({ at, seconds = false }: { at: string; seconds?: boolean }) {
  return (
    <time dateTime={at}>
      {new Date(at).toLocaleString(undefined, {
        dateStyle: "medium",
        timeStyle: seconds ? "long" : "short",
        hourCycle: "h23",
      })}
    </time>
  );
}

export function LastActive({ at }: { at: string | null }) {
  if (!at) return "No session activity";
  return (
    <>
      Last active <Time at={at} />
    </>
  );
}

type Mark = "normal" | "untested" | "failed" | "caution" | "unknown" | "testing";
export function Status({ mark, children }: { mark: Mark; children: ReactNode }) {
  return (
    <span className="status" data-mark={mark}>
      {mark === "testing" ? <span className="spinner" /> : mark !== "normal" && <Icon name={mark} />}
      <span>{children}</span>
    </span>
  );
}

const states = {
  not_tested: ["untested", "Not tested"],
  testing: ["testing", "Testing"],
  tested: ["normal", "Tested"],
  test_failed: ["failed", "Test failed"],
  test_unknown: ["unknown", "Test outcome unknown"],
  stopped: ["caution", "Stopped"],
  removed: ["normal", "Removed"],
} as const;

export function StorageState({ item }: { item: Storage }) {
  const [mark, text] = states[item.state];
  const when =
    item.state === "removed" ? item.removed_at : item.state !== "stopped" && item.last_test?.ended_at;
  return (
    <Status mark={mark}>
      {text}
      {when && (
        <small>
          <Time at={when} />
        </small>
      )}
    </Status>
  );
}

export function expired(key: Credential) {
  return !!key.expires_at && Date.parse(key.expires_at) <= Date.now();
}

export function KeyState({ item }: { item: Credential }) {
  if (expired(item)) return <Status mark="failed">Expired</Status>;
  switch (item.state) {
    case "current":
      return <Status mark="normal">Current</Status>;
    case "untested":
      return <Status mark="untested">Not tested</Status>;
    case "previous":
      return <Status mark="normal">Previous</Status>;
    case "failed":
      return <Status mark="failed">{item.tested_at ? "Test failed" : "Replaced before testing"}</Status>;
  }
}

export function Results<T>({
  query,
  empty,
  showHeader,
  children,
}: {
  query: ReturnType<typeof usePages<T>>;
  empty: ReactNode;
  showHeader?: boolean;
  children: (rows: T[]) => ReactNode;
}) {
  if (query.isPending)
    return (
      <>
        {showHeader && children([])}
        <div className="skeleton">
          <Waiting retry={query.refetch} />
        </div>
      </>
    );
  const partial = query.rows.length > 0 && !denied(query.error);
  return (
    <>
      {query.error && (
        <Failure
          error={query.error}
          partial={partial ? "Only previously loaded rows are shown." : undefined}
          retry={() => (query.isFetchNextPageError ? query.fetchNextPage() : query.refetch())}
        />
      )}
      {partial && children(query.rows)}
      {!query.error && !query.rows.length && !query.hasNextPage && empty}
      {!query.error && query.hasNextPage && (
        <Button
          className="secondary"
          isPending={query.isFetchingNextPage}
          onPress={() => void query.fetchNextPage()}
        >
          Load more{query.isFetchingNextPage && <span className="spinner" />}
        </Button>
      )}
    </>
  );
}
