import { Link, useNavigate } from "@tanstack/react-router";
import { useProjects } from "../access/projects";
import { denied } from "../api/data";
import { Activity } from "../activity/Activity";
import { type Account, type Organization, Problem } from "../api/client";
import { instance, settings } from "../shell/pages";
import { Failure } from "../ui/Feedback";
import { Foreign } from "../ui/Foreign";
import { Organizations, System, Users } from "./instance/Instance";
import { Providers } from "./instance/Providers";
import { General, Security } from "./organization/Organization";
import { Invitations, Members } from "./organization/Members";
import { Projects } from "./organization/projects/Projects";
import { Roles } from "./organization/Roles";
import { Services } from "./organization/Services";
import { Teams } from "./organization/Teams";

const instancePages = {
  organizations: <Organizations />,
  users: <Users />,
  providers: <Providers />,
  system: <System />,
  audit: <Activity />,
};

function organizationPages(org: Organization, account: Account, projects: ReturnType<typeof useProjects>) {
  const can = (permission: Organization["permissions"][number]) => org.permissions.includes(permission);
  const read = can("member:read");
  return {
    general: can("org:read") && <General org={org} />,
    members: read && <Members org={org} user={account.id} />,
    invitations: can("member:manage") && <Invitations org={org} />,
    teams: (read || can("team:manage")) && <Teams org={org} />,
    roles: (read || can("role:manage")) && <Roles org={org} />,
    projects: (can("project:read") ||
      can("project:create") ||
      (projects.rows.length > 0 && !denied(projects.error))) && <Projects org={org} projects={projects} />,
    "service-accounts": (read || can("service_account:manage") || can("api_key:read")) && (
      <Services org={org} />
    ),
    security: (read || can("member:manage")) && <Security org={org} user={account.id} />,
  };
}

export function Administration({
  org,
  account,
  section,
}: {
  org?: Organization;
  account: Account;
  section: string;
}) {
  const navigate = useNavigate();
  const scoped =
    org && !org.permissions.includes("project:read") && !org.permissions.includes("project:create");
  const projects = useProjects(org?.id ?? "", !!org && (section === "projects" || !!scoped));
  const panels: Record<string, React.ReactNode> = org
    ? organizationPages(org, account, projects)
    : instancePages;
  const pages = Object.entries(org ? settings : instance).filter(([id]) => panels[id]);
  const label = org ? "Organization settings" : "Instance administration";
  const path = (id: string) => (org ? `/o/${org.id}/settings/${id}` : `/admin/${id}`);
  const current = pages.find(([id]) => id === section);
  return (
    <div className="administration">
      <nav aria-label={label}>
        <div className="admin-group">
          <strong>
            <Foreign value={org?.name ?? "Instance"} />
          </strong>
          {pages.map(([id, name]) => (
            <Link key={id} to={path(id)} aria-current={section === id ? "page" : undefined}>
              {name}
            </Link>
          ))}
        </div>
      </nav>
      <label className="field phone">
        <span>{label}</span>
        <select value={current?.[0] ?? ""} onChange={(e) => void navigate({ to: path(e.target.value) })}>
          {!current && (
            <option value="" disabled>
              Choose a page
            </option>
          )}
          {pages.map(([id, name]) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </select>
      </label>
      <section key={`${org?.id}/${section}`} className="admin-panel">
        {current ? (
          panels[section]
        ) : scoped && section === "projects" && (projects.isPending || projects.error) ? (
          <Projects org={org} projects={projects} />
        ) : (
          <Failure error={new Problem(403, "permission_denied")} />
        )}
      </section>
    </div>
  );
}
