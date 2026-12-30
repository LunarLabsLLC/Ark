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
    section: "Audit log",
    title: "Activity",
    path: "/o/$org/activity/audit",
    message: "The audit log is unavailable in this build.",
  },
  {
    name: "settings",
    section: "General",
    title: "Settings",
    path: "/o/$org/settings/general",
    message: "Organization settings are unavailable in this build.",
  },
  {
    name: "administration",
    section: "Organizations",
    title: "Administration",
    path: "/admin/organizations",
    message: "Instance administration is unavailable in this build.",
  },
] as const;

export type Page = (typeof pages)[number];
export const storagePath = "/o/$org/storages/$storage";
export const paths = ["/", "/setup", "/sign-in", ...pages.map((page) => page.path), storagePath];
