import { api } from "../api/client";
import { usePages } from "../api/data";

export function useProjects(org: string, enabled = true) {
  return usePages(
    ["access", org, "projects"],
    (query, signal) => api.GET("/orgs/{org}/projects", { params: { path: { org }, query }, signal }),
    undefined,
    enabled,
  );
}
