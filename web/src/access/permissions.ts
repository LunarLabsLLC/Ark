import type { Organization, Schema } from "../api/client";

type Permission = Schema["Permission"];

export const names = {
  "org:read": "View the organization",
  "org:update": "Rename the organization",
  "member:read": "View members, roles, teams and service accounts",
  "member:manage": "Invite and manage members and set the two-step sign-in requirement",
  "role:manage": "Manage roles",
  "team:manage": "Manage teams",
  "service_account:manage": "Manage service accounts and issue their keys",
  "api_key:read": "View API key records",
  "api_key:create": "Create personal API keys",
  "api_key:revoke": "Revoke other owners’ API keys",
  "audit:read": "Read audit events",
  "project:create": "Create projects",
  "project:read": "View projects",
  "project:update": "Change projects",
  "project:grant": "Manage project access",
  "project:delete": "Delete projects",
  "backup:read": "View storage and backup metadata",
  "repository:manage": "Add, change, test and remove storage",
  "backup:create": "Create backups",
  "contents:release": "Download backup contents",
  "restore:new": "Restore to a new location",
  "restore:overwrite": "Overwrite existing data",
  "backup:delete": "Delete backups",
  "retention:change": "Change retention",
  "encryption:manage": "Manage encryption material",
  "agent:manage": "Manage agents",
  "hook:manage": "Manage hooks",
  "approval:decide": "Decide approvals",
  "approver:manage": "Manage approvers",
} satisfies Record<Permission, string>;

export const scopes: Permission[] = [
  "org:read",
  "member:read",
  "api_key:read",
  "audit:read",
  "project:read",
  "backup:read",
  "backup:create",
];
export const covers = (org: Organization, role: Schema["Role"]) =>
  role.permissions.every((permission) => org.permissions.includes(permission));
