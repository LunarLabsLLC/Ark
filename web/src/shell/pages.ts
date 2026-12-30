export const pages = [
  {
    name: "overview",
    title: "Overview",
    path: "/o/$org/overview",
  },
  {
    name: "storage",
    title: "Storage",
    path: "/o/$org/storages",
  },
  {
    name: "activity",
    title: "Activity",
    path: "/o/$org/activity/audit",
  },
  {
    name: "settings",
    title: "Settings",
    path: "/o/$org/settings/general",
  },
  {
    name: "administration",
    title: "Administration",
    path: "/o/$org/administration",
  },
] as const;

export type Page = (typeof pages)[number];
export const storagePath = "/o/$org/storages/$storage";
export const accountPath = "/account";
export const instancePath = "/admin/organizations";
export const paths = [
  "/",
  "/setup",
  "/sign-in",
  ...pages.map((page) => page.path),
  accountPath,
  instancePath,
  storagePath,
];

export function pagePath(page: Page, org?: { id: string }) {
  return org ? page.path : page.name === "settings" ? accountPath : instancePath;
}
