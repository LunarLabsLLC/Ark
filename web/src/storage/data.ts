import { useInfiniteQuery, useMutation, useQuery } from "@tanstack/react-query";
import { api, client, csrf, payload, Problem, type Schema } from "../api/client";

export type Storage = Schema["Storage"];
export type Credential = Schema["StorageCredential"];
export type Test = Schema["StorageTest"];
export type Path = { org: string; storage: string };
export type Access = { path: Path; token: string };
export const identities = ["reader", "maintenance"] as const;
export const names = { reader: "Reader", maintenance: "Maintenance" };

const signedOut = (error: unknown) => error instanceof Problem && error.status === 401;
export const denied = (error: unknown) => error instanceof Problem && [403, 404].includes(error.status);
const again = (error: unknown) => (signedOut(error) || denied(error) ? false : 2000);

export function behindSignIn<T extends { data: unknown; error: Error | null; isPending: boolean }>(query: T) {
  return signedOut(query.error) ? { ...query, error: null, isPending: query.data === undefined } : query;
}

export function usePages<T>(
  key: unknown[],
  load: (
    query: { limit: number; cursor?: string },
    signal: AbortSignal,
  ) => Promise<{ data?: { data: T[]; next_cursor: string | null } }>,
  poll?: (item: T) => boolean,
  enabled = true,
) {
  const query = useInfiniteQuery({
    queryKey: ["storages", ...key],
    enabled,
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      load({ limit: 100, cursor: pageParam || undefined }, signal).then(payload),
    getNextPageParam: (page) => page.next_cursor,
    refetchInterval: ({ state }) =>
      !!poll && !!state.data?.pages.some((p) => p.data.some(poll)) && again(state.error),
  });
  return { ...behindSignIn(query), rows: query.data?.pages.flatMap((page) => page.data) ?? [] };
}

export const storageKey = ({ org, storage }: Path) => ["storages", org, storage];

export function useStorage({ path, token }: Access, initialData?: Storage) {
  const key = storageKey(path);
  const record = useQuery({
    queryKey: key,
    initialData,
    queryFn: ({ signal }) =>
      api.GET("/orgs/{org}/storages/{storage}", { params: { path }, signal }).then(payload),
    refetchInterval: ({ state }) => state.data?.state === "testing" && again(state.error),
  });
  const test = useMutation({
    networkMode: "always",
    mutationFn: async () => {
      const response = await api.POST("/orgs/{org}/storages/{storage}/tests", {
        params: { path },
        headers: csrf(token),
      });
      return { run: payload(response), request: response.response.headers.get("X-Request-Id") };
    },
    onSuccess: async ({ run }) => {
      await client.cancelQueries({ queryKey: key, exact: true });
      client.setQueryData<Storage>(key, (s) => s && { ...s, state: "testing", last_test: run });
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: key });
    },
  });
  return { record: behindSignIn(record), test };
}
