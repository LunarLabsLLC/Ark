import { createContext, useContext, useLayoutEffect, useState } from "react";
import { names } from "../access/permissions";
import { paths } from "../shell/pages";
import type { Place } from "../storage/credentials/CredentialForm";

const key = "ark.return";
const id = "[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}";
const routes = paths.map(
  (path) => new RegExp(`^${path.replace("$org", id).replace("$storage", `(?:new|${id})`)}$`),
);
const allowed = new Set([
  "name",
  "description",
  "slug",
  "email",
  "role",
  "member",
  "holder",
  "disabled",
  "client_id",
  "issuer",
  "days",
  "project",
  "scopes",
  "actor",
  "action",
  "target",
  "result",
  "since",
  "until",
  "provider",
  "suffix",
  "address",
  "bucket",
  "prefix",
  "region",
  "addressing",
  "bypass_denied",
  "reader.expires_at",
  "maintenance.expires_at",
  ...Object.keys(names),
]);

type Fields = Record<string, string[]>;
type PageState = { place?: Place; step?: string; saved?: string; selected?: string };
type Draft = PageState & {
  user?: string;
  path: string;
  org?: string;
  removed: boolean;
  submitted: boolean;
  form?: string;
  cleared?: string;
  fields: Fields;
};

export const ReturnDraft = createContext<Draft | undefined>(undefined);
export const FormFields = createContext<Fields>({});

export function useSaved(name: string, offered: string[]) {
  const value = useContext(FormFields)[name]?.[0];
  return value && offered.includes(value) ? value : "";
}

const consumed = new WeakSet<Draft>();

export function useEntries(form: string) {
  const draft = useContext(ReturnDraft);
  const [restored, reset] = useState(() =>
    draft?.form === form && !consumed.has(draft) ? draft.fields : undefined,
  );
  useLayoutEffect(() => {
    if (!draft || !restored) return;
    consumed.add(draft);
    if (!draft.submitted) return;
    const frame = requestAnimationFrame(() => {
      document.querySelector<HTMLElement>(`[data-resume="${CSS.escape(form)}"] button[type="submit"]`)?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [draft, form, restored]);
  return [restored, reset] as const;
}

let page: PageState | undefined;

export function usePageState(state: PageState) {
  useLayoutEffect(() => {
    page = state;
    return () => {
      page = undefined;
    };
  }, [state]);
}

function safeURL(name: string, value: string) {
  if (name !== "address" && name !== "issuer") return true;
  if (name === "address") return storageAddress.test(value.trim());
  try {
    const url = new URL(value);
    return url.protocol === "https:" && !url.username && !url.password && !url.search && !url.hash;
  } catch {
    return false;
  }
}

export const storageAddress = /^https:\/\/[a-z0-9.-]+(:\d+)?\/*$/i;

function entries(form?: HTMLFormElement | null) {
  const fields: Fields = {};
  if (!form) return fields;
  for (const input of form.elements) {
    if (!(input instanceof HTMLInputElement || input instanceof HTMLSelectElement)) continue;
    const { name, type } = input;
    if (!allowed.has(name) || type === "password" || input.disabled) continue;
    fields[name] ??= [];
    if (input instanceof HTMLInputElement && (type === "checkbox" || type === "radio") && !input.checked)
      continue;
    if (safeURL(name, input.value)) fields[name].push(input.value);
  }
  return fields;
}

const address = () => (location.hash.slice(1) || "/").split("?");

export function rememberPage(user: string | undefined, submitted: boolean) {
  if (location.pathname !== "/") return;
  const [path, query] = address();
  if (!routes.some((route) => route.test(path))) return;
  const params = new URLSearchParams(query);
  const org = params.get("org");
  const form = Array.from(
    document.querySelectorAll<HTMLFormElement>("form[data-resume]:has(input, select)"),
  ).at(-1);
  const draft: Draft = {
    ...page,
    user,
    submitted,
    path,
    org: org && new RegExp(`^${id}$`).test(org) ? org : undefined,
    removed: params.get("removed") === "true",
    form: form?.dataset.resume,
    cleared: document.querySelector<HTMLElement>("[data-cleared]")?.dataset.cleared,
    fields: entries(form),
  };
  sessionStorage.setItem(key, JSON.stringify(draft));
  window.addEventListener("pageshow", () => sessionStorage.removeItem(key), { once: true });
}

export function takeReturn(): Draft | undefined {
  if (location.pathname === "/sign-in") return;
  const raw = sessionStorage.getItem(key);
  sessionStorage.removeItem(key);
  if (!raw || location.pathname !== "/") return;
  try {
    const draft: Draft = JSON.parse(raw);
    if (location.hash && address()[0] !== draft.path) return;
    if (routes.some((route) => route.test(draft.path)) && draft.fields) return draft;
  } catch {
    return;
  }
}
