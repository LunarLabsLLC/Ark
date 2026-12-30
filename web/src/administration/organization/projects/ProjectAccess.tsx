import { api, type Organization, type Schema } from "../../../api/client";
import { denied, usePages } from "../../../api/data";
import { Results } from "../../../storage/Status";
import { useSaved } from "../../../auth/resume";
import { Change, read } from "../../../ui/Change";
import { Failure } from "../../../ui/Feedback";
import { Foreign, visible } from "../../../ui/Foreign";
import { Row } from "../../../ui/Records";
import { useMembers } from "../Members";
import { RoleChoice, useRoles } from "../Roles";
import { useServices } from "../Services";
import { useTeams } from "../Teams";

const types = { member: "Member", team: "Team", service_account: "Service account" };
const projectRights = new Set<Schema["Permission"]>([
  "project:read",
  "project:update",
  "project:grant",
  "project:delete",
  "backup:read",
  "backup:create",
  "contents:release",
  "restore:new",
  "restore:overwrite",
  "repository:manage",
  "backup:delete",
  "retention:change",
  "agent:manage",
  "hook:manage",
]);

function HolderChoice({ org, existing }: { org: string; existing: Schema["ProjectAccess"][] }) {
  const members = useMembers(org);
  const teams = useTeams(org);
  const services = useServices(org);
  const groups = { member: members, team: teams, service_account: services };
  const assigned = new Set(existing.map(({ holder }) => `${holder.type}:${holder.id}`));
  const choices = Object.entries(groups).map(([kind, query]) => ({
    label: types[kind as Schema["HolderType"]],
    options: denied(query.error) ? [] : query.rows.flatMap((item) => {
      const value = `${kind}:${"user_id" in item ? item.user_id : item.id}`;
      return assigned.has(value) ? [] : [{ value, name: item.name, email: "email" in item ? item.email : "" }];
    }),
  }));
  const saved = useSaved(
    "holder",
    choices.flatMap((group) => group.options.map((option) => option.value)),
  );
  const loading = Object.values(groups).some((query) => query.isPending);
  const available = choices.some((group) => group.options.length);
  return (
    <>
      <label className="field">
        <span>Member, team or service account</span>
        <select name="holder" key={saved} required defaultValue={saved}>
          <option value="" disabled>
            {available ? "Choose who gets access" : loading ? "Loading…" : "No other accounts or teams available"}
          </option>
          {choices.map(({ label, options }) => (
            <optgroup key={label} label={label}>
              {options.map(({ value, name, email }) => (
                <option key={value} value={value}>
                  {visible(name)}{email && ` · ${visible(email)}`}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      <Results query={members} empty={null}>
        {() => null}
      </Results>
      <Results query={teams} empty={null}>
        {() => null}
      </Results>
      <Results query={services} empty={null}>
        {() => null}
      </Results>
    </>
  );
}

export function useProjectAccess(org: string, project: Schema["Project"]) {
  const path = { org, project: project.id };
  return usePages(
    ["access", org, "projects", project.id],
    (query, signal) => api.GET("/orgs/{org}/projects/{project}/access", { params: { path, query }, signal }),
    undefined,
    project.permissions.includes("project:grant"),
  );
}

export function ProjectAccess({ org, project }: { org: Organization; project: Schema["Project"] }) {
  const path = { org: org.id, project: project.id };
  const access = useProjectAccess(org.id, project);
  const readMembers = org.permissions.includes("member:read");
  const roles = useRoles(org.id, readMembers);
  const options = denied(roles.error)
    ? undefined
    : roles.data?.filter((role) => {
        const rights = role.permissions.filter((p) => projectRights.has(p));
        return role.key !== "owner" && rights.length && rights.every((p) => project.permissions.includes(p));
      });

  function editor(entry?: Schema["ProjectAccess"]) {
    if (!options?.length) return null;
    return (
      <Change
        target={entry?.id ?? project.id}
        label={entry ? "Change role" : "Grant access"}
        title={
          <>
            {entry ? "Change role in" : "Grant access to"} <Foreign value={project.name} />
          </>
        }
        save={(form, headers) => {
          const [type, id] = read(form, "holder").split(":");
          return api.PUT("/orgs/{org}/projects/{project}/access", {
            params: { path },
            headers,
            body: {
              holder: entry
                ? { type: entry.holder.type, id: entry.holder.id }
                : { type: type as Schema["HolderType"], id },
              role_id: read(form, "role"),
            },
          });
        }}
      >
        {entry ? (
          <p>
            <Foreign value={entry.holder.name} />
          </p>
        ) : (
          <HolderChoice org={org.id} existing={access.rows} />
        )}
        <RoleChoice roles={options} selected={entry?.role.id} />
        <p>Only the role’s project permissions apply here.</p>
      </Change>
    );
  }

  return (
    <section className="roster">
      <div className="storage-row list-tools">
        <h3>Project access</h3>
        {!access.isPending && !access.error && !access.hasNextPage && editor()}
      </div>
      {roles.error && (
        <Failure error={roles.error} retry={roles.refetch} partial="Role options could not be loaded." />
      )}
      {!readMembers && <p>Ask an owner for permission to view members and roles before granting access.</p>}
      {access.hasNextPage && <p>Load all entries before granting new access.</p>}
      <Results query={access} empty={<p>No roles assigned directly to this project.</p>}>
        {(rows) =>
          rows.map((entry) => (
            <Row
              key={entry.id}
              name={entry.holder.name}
              detail={
                <>
                  {types[entry.holder.type]} · <Foreign value={entry.role.name} />
                </>
              }
            >
              {options?.some((role) => role.id === entry.role.id) && (
                <>
                  {editor(entry)}
                  <Change
                    label="Remove access"
                    danger
                    title={
                      <>
                        Remove access to <Foreign value={project.name} />?
                      </>
                    }
                    save={(_, headers) =>
                      api.DELETE("/orgs/{org}/projects/{project}/access/{access}", {
                        params: { path: { ...path, access: entry.id } },
                        headers,
                      })
                    }
                  >
                    <p>
                      <Foreign value={entry.holder.name} /> will lose this project role. Other access stays in
                      place.
                    </p>
                  </Change>
                </>
              )}
            </Row>
          ))
        }
      </Results>
    </section>
  );
}
