import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { behindSignIn, denied } from "../api/data";
import { Field } from "../auth/Fields";
import { Failure, Waiting } from "./Feedback";
import { Foreign } from "./Foreign";

export function useRecord<T>(key: string[], load: (signal: AbortSignal) => Promise<T>, enabled = true) {
  return behindSignIn(
    useQuery({ queryKey: ["access", ...key], enabled, queryFn: ({ signal }) => load(signal) }),
  );
}

export function RecordView<T>({
  query,
  children,
}: {
  query: ReturnType<typeof useRecord<T>>;
  children: (data: T) => ReactNode;
}) {
  if (query.isPending)
    return (
      <div className="skeleton">
        <Waiting retry={query.refetch} />
      </div>
    );
  if (!query.data || denied(query.error)) return <Failure error={query.error} retry={query.refetch} />;
  return (
    <>
      {query.error && (
        <Failure
          error={query.error}
          retry={query.refetch}
          partial="Refresh failed. Showing the last response."
        />
      )}
      {children(query.data)}
    </>
  );
}

export function Row({ name, detail, children }: { name: string; detail?: ReactNode; children?: ReactNode }) {
  return (
    <div className="access-row">
      <div>
        <strong>
          <Foreign value={name} />
        </strong>
        {detail && <div className="detail">{detail}</div>}
      </div>
      {children && <div className="storage-row">{children}</div>}
    </div>
  );
}

export function LabelFields({ item }: { item?: { name: string; description: string } }) {
  return (
    <>
      <Field name="name" label="Name" maxLength={100} defaultValue={item?.name} />
      <Field
        name="description"
        label="Description (optional)"
        maxLength={500}
        defaultValue={item?.description}
        isRequired={false}
      />
    </>
  );
}
