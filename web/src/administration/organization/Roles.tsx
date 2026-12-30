import { Fragment } from "react";
import { covers, names } from "../../access/permissions";
import { api, type Organization, payload, type Schema } from "../../api/client";
import { Check, Field } from "../../auth/Fields";
import { useSaved } from "../../auth/resume";
import { Change, read } from "../../ui/Change";
import { Foreign, visible } from "../../ui/Foreign";
import { LabelFields, RecordView, Row, useRecord } from "../../ui/Records";

type Role = Schema["Role"];
const rights = Object.keys(names) as Schema["Permission"][];
const future = rights.indexOf("backup:create");

export function useRoles(org: string, enabled = true) {
  return useRecord(
    [org, "roles"],
    (signal) =>
      api
        .GET("/orgs/{org}/roles", { params: { path: { org } }, signal })
        .then(payload)
        .then((answer) => answer.data),
    enabled,
  );
}

export function RoleChoice({ roles, selected }: { roles?: Role[]; selected?: string }) {
  const saved = useSaved("role", roles?.map((role) => role.id) ?? []);
  if (!roles) return <Field name="role" label="Role ID" />;
  return (
    <label className="field">
      <span>Role</span>
      <select name="role" required defaultValue={saved || selected || ""}>
        <option value="" disabled>
          Choose a role
        </option>
        {roles.map((role) => (
          <option key={role.id} value={role.id}>
            {visible(role.name)}
          </option>
        ))}
      </select>
    </label>
  );
}

function Editor({ org, role }: { org: Organization; role?: Role }) {
  const path = { org: org.id };
  const admin = role?.permissions.some((p) => p === "member:manage" || p === "role:manage");
  const preserve = admin && role && role.assigned > Number(org.role.id === role.id);
  return (
    <Change
      target={role?.id}
      label={role ? "Edit role" : "Create role"}
      primary={!role}
      submit={role ? "Save role" : "Create role"}
      save={(form, headers) => {
        const body = {
          name: read(form, "name").trim(),
          description: read(form, "description").trim(),
          permissions: rights.filter(
            (p) => p === "org:read" || form.has(p) || (preserve && role.permissions.includes(p)),
          ),
        };
        return role
          ? api.PUT("/orgs/{org}/roles/{role}", {
              params: { path: { ...path, role: role.id } },
              body,
              headers,
            })
          : api.POST("/orgs/{org}/roles", { params: { path }, body, headers });
      }}
    >
      <LabelFields item={role} />
      <div className="rights">
        <h3>Permissions</h3>
        {preserve && <p>This role may give others administrator rights. You can only add permissions.</p>}
        {[rights.slice(0, future), rights.slice(future)].map((group, index) => {
          const list = group.map((p) => {
            const held = role?.permissions.includes(p);
            const missing = !org.permissions.includes(p);
            return (
              <Check
                key={p}
                name={p}
                defaultSelected={p === "org:read" || held}
                isDisabled={p === "org:read" || missing || !!(preserve && held)}
              >
                {names[p]}
                {missing && <small>You do not have this right yourself.</small>}
              </Check>
            );
          });
          return index === 0 ? (
            <Fragment key={group[0]}>{list}</Fragment>
          ) : (
            <details key={group[0]}>
              <summary>Permissions for later releases</summary>
              <p>No function of this release uses these rights.</p>
              {list}
            </details>
          );
        })}
      </div>
    </Change>
  );
}

export function Roles({ org }: { org: Organization }) {
  const canRead = org.permissions.includes("member:read");
  const roles = useRoles(org.id, canRead);
  const manage = org.permissions.includes("role:manage");
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Roles</h2>
        {manage && <Editor org={org} />}
      </div>
      {!canRead ? (
        <p>You do not have permission to list roles.</p>
      ) : (
        <RecordView query={roles}>
          {(items) =>
            items.length ? (
              items.map((role) => {
                const edit = manage && !role.built_in && covers(org, role);
                return (
                  <Row
                    key={role.id}
                    name={role.name}
                    detail={
                      <>
                        {role.built_in ? "Built-in" : "Custom"} · {role.assigned} assigned
                        {role.description && (
                          <p>
                            <Foreign value={role.description} />
                          </p>
                        )}
                        <details>
                          <summary>
                            {role.permissions.length}{" "}
                            {role.permissions.length === 1 ? "permission" : "permissions"}
                          </summary>
                          <ul>
                            {role.permissions.map((p) => (
                              <li key={p}>{names[p]}</li>
                            ))}
                          </ul>
                        </details>
                      </>
                    }
                  >
                    {edit && <Editor org={org} role={role} />}
                    {edit && !role.assigned && (
                      <Change
                        danger
                        label="Delete role"
                        title={
                          <>
                            Delete <Foreign value={role.name} />?
                          </>
                        }
                        save={(_, headers) =>
                          api.DELETE("/orgs/{org}/roles/{role}", {
                            params: { path: { org: org.id, role: role.id } },
                            headers,
                          })
                        }
                      >
                        <p>This permanently removes the unassigned role.</p>
                      </Change>
                    )}
                  </Row>
                );
              })
            ) : (
              <p>No roles.</p>
            )
          }
        </RecordView>
      )}
    </>
  );
}
