import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { Activity } from "../activity/Activity";
import { type Account, type Organization, Problem } from "../api/client";
import { Failure } from "../ui/Feedback";
import { Foreign, visible } from "../ui/Foreign";
import { Organizations, System, Users } from "./instance/Instance";
import { Providers } from "./instance/Providers";
import { Invitations, Members } from "./organization/Members";
import { Roles } from "./organization/Roles";
import { Services } from "./organization/Services";
import { Teams } from "./organization/Teams";

const instancePages = [
  { id: "organizations", name: "Organizations", panel: <Organizations /> },
  { id: "users", name: "Users", panel: <Users /> },
  { id: "providers", name: "Sign-in providers", panel: <Providers /> },
  { id: "system", name: "System", panel: <System /> },
  { id: "audit", name: "Audit log", panel: <Activity /> },
];

export const instanceSection = (id: unknown) => instancePages.some((page) => page.id === id);

export function canAdminister(org?: Organization) {
  return org?.permissions.some((p) =>
    [
      "member:read",
      "member:manage",
      "role:manage",
      "team:manage",
      "service_account:manage",
      "api_key:read",
    ].includes(p),
  );
}

export function Administration({ org, account }: { org?: Organization; account: Account }) {
  const read = org?.permissions.includes("member:read");
  const groups = [
    {
      name: org?.name,
      pages: [
        { id: "members", name: "Members", panel: org && read && <Members org={org} user={account.id} /> },
        {
          id: "invitations",
          name: "Invitations",
          panel: org?.permissions.includes("member:manage") && <Invitations org={org} />,
        },
        {
          id: "roles",
          name: "Roles",
          panel: org && (read || org.permissions.includes("role:manage")) && <Roles org={org} />,
        },
        {
          id: "teams",
          name: "Teams",
          panel: org && (read || org.permissions.includes("team:manage")) && <Teams org={org} />,
        },
        {
          id: "services",
          name: "Service accounts",
          panel: org &&
            (read ||
              org.permissions.includes("service_account:manage") ||
              org.permissions.includes("api_key:read")) && <Services org={org} />,
        },
      ].filter((page) => page.panel),
    },
    { name: "Instance", pages: account.instance_admin ? instancePages : [] },
  ].filter((group) => group.pages.length);
  const navigate = useNavigate();
  const { section } = useSearch({ strict: false });
  const pages = groups.flatMap((group) => group.pages);
  const current = section ? pages.find((page) => page.id === section) : pages[0];
  return (
    <div className="administration">
      <nav aria-label="Administration">
        {groups.map((group) => (
          <div className="admin-group" key={group.pages[0].id}>
            <strong>
              <Foreign value={group.name ?? ""} />
            </strong>
            {group.pages.map((page) => (
              <Link
                key={page.id}
                to="."
                search={{ section: page.id }}
                aria-current={current === page ? "page" : undefined}
              >
                {page.name}
              </Link>
            ))}
          </div>
        ))}
      </nav>
      <label className="field phone">
        <span>
          {instanceSection(current?.id) ? "Instance administration" : "Organization administration"}
        </span>
        <select
          value={current?.id ?? ""}
          onChange={(e) => void navigate({ to: ".", search: { section: e.target.value } })}
        >
          {!current && <option value="">Choose a page</option>}
          {groups.map((group) => (
            <optgroup key={group.pages[0].id} label={visible(group.name ?? "")}>
              {group.pages.map((page) => (
                <option key={page.id} value={page.id}>
                  {page.name}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      <section key={current?.id} className="admin-panel">
        {current?.panel ?? <Failure error={new Problem(403, "permission_denied")} />}
      </section>
    </div>
  );
}
