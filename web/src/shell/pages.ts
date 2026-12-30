export const settings = {
  general: "General",
  members: "Members",
  invitations: "Invitations",
  teams: "Teams",
  roles: "Roles",
  projects: "Projects",
  "service-accounts": "Service accounts",
  security: "Security",
};

export const instance = {
  organizations: "Organizations",
  users: "Users",
  providers: "Sign-in providers",
  system: "System",
  audit: "Audit log",
};

export const pages = [
  { name: "overview", title: "Overview", path: "/o/$org/overview" },
  { name: "storage", title: "Storage", path: "/o/$org/storages" },
  { name: "activity", title: "Activity", path: "/o/$org/activity/audit" },
  { name: "settings", title: "Settings", path: "/o/$org/settings/general" },
  { name: "administration", title: "Administration", path: "/admin/organizations" },
] as const;

export type Page = (typeof pages)[number];
export const storagePath = "/o/$org/storages/$storage";
export const storageTabs = {
  summary: storagePath,
  credentials: `${storagePath}/credentials`,
  history: `${storagePath}/history`,
};
export const accountPath = "/account";
export const legacyPath = "/o/$org/administration";
export const paths = [
  ...new Set([
    "/",
    "/setup",
    "/sign-in",
    ...pages.map((page) => page.path),
    ...Object.keys(settings).map((key) => `/o/$org/settings/${key}`),
    ...Object.keys(instance).map((key) => `/admin/${key}`),
    legacyPath,
    accountPath,
    ...Object.values(storageTabs),
  ]),
];

export function pagePath(page: Page, org?: { id: string }) {
  return !org && page.name === "settings" ? accountPath : page.path;
}
