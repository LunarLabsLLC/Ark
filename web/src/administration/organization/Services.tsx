import { Keys, NewKey } from "../../access/Keys";
import { covers } from "../../access/permissions";
import { api, type Organization, type Schema } from "../../api/client";
import { denied, usePages } from "../../api/data";
import { Check } from "../../auth/Fields";
import { Results, Status, Time } from "../../storage/Status";
import { Change, read } from "../../ui/Change";
import { Failure } from "../../ui/Feedback";
import { Foreign } from "../../ui/Foreign";
import { LabelFields, Row } from "../../ui/Records";
import { RoleChoice, useRoles } from "./Roles";

function Editor({
  org,
  roles,
  item,
}: {
  org: string;
  roles?: Schema["Role"][];
  item?: Schema["ServiceAccount"];
}) {
  return (
    <Change
      target={item?.id}
      label={item ? "Edit account" : "Create service account"}
      primary={!item}
      submit={item ? "Save changes" : "Create account"}
      save={(form, headers) => {
        const body = {
          name: read(form, "name").trim(),
          description: read(form, "description").trim(),
          role_id: read(form, "role"),
          disabled: form.has("disabled"),
        };
        return item
          ? api.PUT("/orgs/{org}/service-accounts/{service_account}", {
              params: { path: { org, service_account: item.id } },
              body,
              headers,
            })
          : api.POST("/orgs/{org}/service-accounts", { params: { path: { org } }, body, headers });
      }}
    >
      <LabelFields item={item} />
      <RoleChoice roles={roles} selected={item?.role.id} />
      <Check name="disabled" defaultSelected={item?.disabled}>
        Disable this account and suspend access through its keys
      </Check>
    </Change>
  );
}

export function useServices(org: string, enabled = true) {
  return usePages(
    ["access", org, "services"],
    (query, signal) => api.GET("/orgs/{org}/service-accounts", { params: { path: { org }, query }, signal }),
    undefined,
    enabled,
  );
}

export function Services({ org }: { org: Organization }) {
  const canRead = org.permissions.includes("member:read");
  const accounts = useServices(org.id, canRead);
  const manage = org.permissions.includes("service_account:manage");
  const roles = useRoles(org.id, manage && canRead);
  const options =
    manage && !denied(roles.error)
      ? roles.data?.filter((role) => role.key !== "owner" && covers(org, role))
      : undefined;
  return (
    <>
      <section className="block">
        <div className="storage-row list-tools">
          <h2>Service accounts</h2>
          {manage && (!canRead || options) && <Editor org={org.id} roles={options} />}
        </div>
        {roles.error && (
          <Failure error={roles.error} retry={roles.refetch} partial="Role options could not be loaded." />
        )}
        {!canRead ? (
          <p>You do not have permission to list service accounts.</p>
        ) : (
          <Results query={accounts} empty={<p>No service accounts.</p>}>
            {(rows) =>
              rows.map((item) => {
                const role = options?.find((role) => role.id === item.role.id);
                return (
                  <Row
                    key={item.id}
                    name={item.name}
                    detail={
                      <>
                        <Foreign value={item.role.name} /> · {item.working_key_count} unexpired{" "}
                        {item.working_key_count === 1 ? "key" : "keys"}
                        {item.description && (
                          <p>
                            <Foreign value={item.description} />
                          </p>
                        )}
                        {item.last_used_at && (
                          <div>
                            Last used <Time at={item.last_used_at} />
                          </div>
                        )}
                      </>
                    }
                  >
                    {item.disabled && <Status mark="caution">Disabled</Status>}
                    {options && role && (
                      <>
                        {!item.disabled && <NewKey org={org} service={item} role={role} />}
                        <Editor org={org.id} roles={options} item={item} />
                        <Change
                          label="Delete account"
                          danger
                          title={
                            <>
                              Delete <Foreign value={item.name} />?
                            </>
                          }
                          save={(_, headers) =>
                            api.DELETE("/orgs/{org}/service-accounts/{service_account}", {
                              params: { path: { org: org.id, service_account: item.id } },
                              headers,
                            })
                          }
                        >
                          <p>
                            This deletes the service account and all its API keys. Anything using them loses
                            access.
                          </p>
                        </Change>
                      </>
                    )}
                  </Row>
                );
              })
            }
          </Results>
        )}
      </section>
      <section className="block">
        <h2>Service account keys</h2>
        <Keys org={org} />
      </section>
    </>
  );
}
