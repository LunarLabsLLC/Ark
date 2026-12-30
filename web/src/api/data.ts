import { useInfiniteQuery } from "@tanstack/react-query";
import { payload, Problem } from "./client";

const signedOut = (error: unknown) => error instanceof Problem && error.status === 401;
export const denied = (error: unknown) => error instanceof Problem && [403, 404].includes(error.status);
export const again = (error: unknown) => (signedOut(error) || denied(error) ? false : 2000);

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
    queryKey: key,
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
