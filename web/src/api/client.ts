import { QueryClient } from "@tanstack/react-query";
import type { components, paths } from "ark-api";
import createClient from "openapi-fetch";

export type Schema = components["schemas"];
export type Account = Schema["OwnAccount"];
export type Organization = Schema["Organization"];
export type Prompt = "expired" | "recent";

export const client = new QueryClient({
  defaultOptions: { queries: { retry: false, networkMode: "always", gcTime: 0 } },
});

export class Problem extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly id?: string,
    readonly retryAt?: Date,
    readonly fields?: Schema["Problem"]["errors"],
  ) {
    super(code);
  }
}

export const requiresSignIn = (error: unknown) =>
  error instanceof Problem && (error.status === 401 || error.code === "recent_sign_in_required");

const csrfHeader = "X-Csrf-Token";
export const csrf = (token: string) => ({ [csrfHeader]: token });

export const api = createClient<paths>({
  baseUrl: "/api/v1",
  credentials: "same-origin",
  cache: "no-store",
  redirect: "error",
  async fetch(request) {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(30000)]);
    const response = await fetch(request, { signal });
    if (response.ok) return response;
    const body: Partial<Schema["Problem"]> = await response.json().catch(() => ({}));
    const retry = Number(response.headers.get("Retry-After"));
    const error = new Problem(
      response.status,
      body.code ?? "",
      body.request_id,
      retry > 0 ? new Date(Date.now() + retry * 1000) : undefined,
      body.errors,
    );
    const path = new URL(request.url).pathname.slice("/api/v1".length);
    if (client.getQueryData(["me"]) && !path.startsWith("/auth/")) {
      if (requiresSignIn(error)) {
        client.setQueryData<Prompt>(["prompt"], error.status === 401 ? "expired" : "recent");
      } else if (error.status === 403 && path !== "/me") {
        void client.invalidateQueries({ queryKey: ["me"] });
        if (path !== "/orgs") void client.invalidateQueries({ queryKey: ["orgs"] });
      }
    }
    throw error;
  },
});

const signInStarts = new Set<string>([
  "/setup",
  "/auth/sign-in",
  "/auth/passkey/challenge",
  "/auth/providers/{provider}/start",
  "/auth/invitations/preview",
  "/auth/invitations/register",
] satisfies (keyof paths)[]);

api.use({
  async onRequest({ request, schemaPath }) {
    if (request.method !== "POST" || !signInStarts.has(schemaPath)) return;
    const account = client.getQueryData<Account | null>(["me"]);
    const token =
      account && client.getQueryData<Prompt>(["prompt"]) !== "expired"
        ? account.csrf_token
        : (await api.GET("/auth/attempt", { signal: request.signal }).then(payload)).csrf_token;
    if (token) request.headers.set(csrfHeader, token);
  },
});

export function payload<T>({ data }: { data?: T }) {
  if (data === undefined) throw new Error("No data");
  return data;
}

export async function session(signal: AbortSignal) {
  try {
    return await api.GET("/me", { signal }).then(payload);
  } catch (error) {
    if (error instanceof Problem && error.status === 401 && !client.getQueryData(["me"])) return null;
    throw error;
  }
}
