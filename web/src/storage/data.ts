import { useMutation, useQuery } from "@tanstack/react-query";
import { api, client, csrf, payload, type Schema } from "../api/client";
import { again, behindSignIn } from "../api/data";

export { behindSignIn, denied } from "../api/data";

export type Storage = Schema["Storage"];
export type Credential = Schema["StorageCredential"];
export type Test = Schema["StorageTest"];
export type Path = { org: string; storage: string };
export type Access = { path: Path; token: string };
export const identities = ["reader", "maintenance"] as const;
export const names = { reader: "Reader", maintenance: "Maintenance" };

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
