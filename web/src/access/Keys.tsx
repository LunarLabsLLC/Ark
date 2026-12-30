import { useContext } from "react";
import { CheckboxGroup, FieldError, Label } from "react-aria-components";
import { api, type Organization, type Schema } from "../api/client";
import { denied, usePages } from "../api/data";
import { Check, Field } from "../auth/Fields";
import { Results, Status, Time } from "../storage/Status";
import { FormFields, useSaved } from "../auth/resume";
import { Change, read, reveal } from "../ui/Change";
import { Foreign, visible } from "../ui/Foreign";
import { Row } from "../ui/Records";
import { names, scopes } from "./permissions";
import { useProjects } from "./projects";

function Project({ org }: { org: string }) {
  const projects = useProjects(org);
  const saved = useSaved("project", ["all", ...projects.rows.map((project) => project.id)]);
  return (
    <>
      <label className="field">
        <span>Access</span>
        <select name="project" key={saved} defaultValue={saved} required>
          <option value="" disabled>
            Choose access
          </option>
          <option value="all">All projects in the organization</option>
          {!denied(projects.error) &&
            projects.rows.map((project) => (
              <option key={project.id} value={project.id}>
                {visible(project.name)}
              </option>
            ))}
        </select>
      </label>
      <Results query={projects} empty={null}>
        {() => null}
      </Results>
    </>
  );
}

export function NewKey({
  org,
  service,
  role,
}: {
  org: Organization;
  service?: Schema["ServiceAccount"];
  role?: Schema["Role"];
}) {
  const allowed = scopes.filter(
    (p) => org.permissions.includes(p) && (!role || role.permissions.includes(p)),
  );
  const path = { org: org.id };
  return (
    <Change
      target={service?.id ?? org.id}
      label="Create API key"
      title={
        <>
          Create API key for <Foreign value={service?.name ?? org.name} />
        </>
      }
      submit="Create key"
      delivery="If you lose the key, revoke it and create a new one."
      save={(form, headers) => {
        const project = read(form, "project");
        const body = {
          name: read(form, "name").trim(),
          scopes: allowed.filter((p) => form.getAll("scopes").includes(p)),
          project_id: project && project !== "all" ? project : null,
          expires_at: new Date(Date.now() + Number(read(form, "days")) * 86400000).toISOString(),
        };
        return service
          ? api
              .POST("/orgs/{org}/service-accounts/{service_account}/api-keys", {
                params: { path: { ...path, service_account: service.id } },
                headers,
                body,
              })
              .then(reveal)
          : api.POST("/orgs/{org}/api-keys", { params: { path }, headers, body }).then(reveal);
      }}
    >
      <KeyFields org={org} allowed={allowed} />
      <p>
        This key can never do more than its owner. When the owner loses a right, the key loses it at the next
        request.
      </p>
    </Change>
  );
}

function KeyFields({ org, allowed }: { org: Organization; allowed: Schema["Permission"][] }) {
  const fields = useContext(FormFields);
  return (
    <>
      <div className="pair key-lifetime">
        <Field label="Key name" name="name" maxLength={100} autoFocus />
        <label className="field">
          <span>Expires in (days)</span>
          <input
            type="number"
            name="days"
            min="1"
            max="365"
            defaultValue={fields.days?.[0] ?? "30"}
            required
          />
        </label>
      </div>
      {org.permissions.includes("project:read") && <Project org={org.id} />}
      <CheckboxGroup name="scopes" defaultValue={fields.scopes} isRequired>
        <Label>Scopes</Label>
        {allowed.map((p) => (
          <Check key={p} value={p}>
            {names[p]}
            {p === "backup:create" && " (unused in this release)"}
          </Check>
        ))}
        <FieldError>Select at least one scope.</FieldError>
      </CheckboxGroup>
    </>
  );
}

export function useKeys(org: Organization) {
  return usePages(
    ["access", org.id, "keys"],
    (query, signal) => api.GET("/orgs/{org}/api-keys", { params: { path: { org: org.id }, query }, signal }),
    undefined,
    org.permissions.includes("api_key:read"),
  );
}

export function Keys({ org, user }: { org: Organization; user?: string }) {
  const canRead = org.permissions.includes("api_key:read");
  const keys = useKeys(org);
  const rows = keys.rows.filter(({ owner }) =>
    user ? owner.type === "user" && owner.id === user : owner.type === "service_account",
  );
  const canRevoke =
    org.permissions.includes("org:read") && (user || org.permissions.includes("api_key:revoke"));
  return (
    <>
      {user && (
        <Row name={org.name} detail="Keys for your account in this organization">
          {org.permissions.includes("api_key:create") && <NewKey org={org} />}
        </Row>
      )}
      {canRead && !keys.error && keys.hasNextPage && !rows.length && (
        <p>No matching keys on the pages loaded so far.</p>
      )}
      {!canRead ? (
        <p>Ask an administrator for access to view API key records.</p>
      ) : (
        <Results
          query={{ ...keys, rows }}
          empty={<p>No {user ? "personal" : "service account"} API keys.</p>}
        >
          {(items) =>
            items.map((key) => {
              const expired = Date.parse(key.expires_at) <= Date.now();
              return (
                <Row
                  key={key.id}
                  name={key.name}
                  detail={
                    <>
                      <Foreign value={key.owner.name} /> · {key.scopes.map((p) => names[p]).join(", ")}
                      <div>
                        Created <Time at={key.created_at} /> by <Foreign value={key.created_by} />
                      </div>
                      <div>
                        {key.last_used_at ? (
                          <>
                            Last used <Time at={key.last_used_at} />
                          </>
                        ) : (
                          "Never used"
                        )}
                      </div>
                      <code>
                        <Foreign value={key.id} />
                      </code>
                      {key.project_id && (
                        <div>
                          Project <Foreign value={key.project_id} />
                        </div>
                      )}
                    </>
                  }
                >
                  {key.revoked_at ? (
                    <Status mark="normal">
                      Revoked <Time at={key.revoked_at} />
                    </Status>
                  ) : (
                    <Status mark="normal">
                      {expired ? "Expired" : "Expires"} <Time at={key.expires_at} />
                    </Status>
                  )}
                  {canRevoke && !expired && !key.revoked_at && (
                    <Change
                      label="Revoke key"
                      danger
                      title={
                        <>
                          Revoke <Foreign value={key.name} />?
                        </>
                      }
                      save={(_, headers) =>
                        api.DELETE("/orgs/{org}/api-keys/{api_key}", {
                          params: { path: { org: org.id, api_key: key.id } },
                          headers,
                        })
                      }
                    >
                      <p>Anything using this key will lose access immediately.</p>
                    </Change>
                  )}
                </Row>
              );
            })
          }
        </Results>
      )}
    </>
  );
}
