import { covers } from "../../access/permissions";
import { api, type Organization, type Schema } from "../../api/client";
import { denied, usePages } from "../../api/data";
import { Field } from "../../auth/Fields";
import { Results, Time } from "../../storage/Status";
import { Change, read, reveal } from "../../ui/Change";
import { Failure, refusalReason } from "../../ui/Feedback";
import { Foreign } from "../../ui/Foreign";
import { Row } from "../../ui/Records";
import { RoleChoice, useRoles } from "./Roles";

export function useMembers(org: string) {
  return usePages(["access", org, "members"], (query, signal) =>
    api.GET("/orgs/{org}/members", { params: { path: { org }, query }, signal }),
  );
}

export function Members({ org, user }: { org: Organization; user: string }) {
  const members = useMembers(org.id);
  const roles = useRoles(org.id);
  const manage = org.permissions.includes("member:manage");
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Members</h2>
        {manage && roles.data && !denied(roles.error) && <Invite org={org} roles={roles.data} />}
      </div>
      {roles.error && (
        <Failure error={roles.error} retry={roles.refetch} partial="Role options could not be loaded." />
      )}
      <Results query={members} empty={<p>No members.</p>}>
        {(rows) =>
          rows.map((person) => {
            const self = person.user_id === user;
            const otherAdmin = person.administrator && !self;
            const owner = person.role.key === "owner";
            const onlyOwner =
              owner && !rows.some((other) => other.role.key === "owner" && other.user_id !== person.user_id);
            const existing = !denied(roles.error) && roles.data?.find((role) => role.id === person.role.id);
            const edit = manage && !onlyOwner && existing && covers(org, existing);
            const options =
              edit &&
              roles.data?.filter(
                (role) =>
                  role.id !== person.role.id &&
                  covers(org, role) &&
                  (!otherAdmin || existing.permissions.every((p) => role.permissions.includes(p))),
              );
            const params = { path: { org: org.id, member: person.user_id } };
            return (
              <Row
                key={person.user_id}
                name={person.name + (self ? " (you)" : "")}
                detail={
                  <>
                    <Foreign value={person.email} /> · <Foreign value={person.role.name} /> ·{" "}
                    {person.two_step ? "Two-step sign-in" : "No second step"}
                    <div>
                      {person.last_active_at ? (
                        <>
                          Last active <Time at={person.last_active_at} />
                        </>
                      ) : (
                        "No activity yet"
                      )}
                    </div>
                    {otherAdmin && <p>Administrator. Only this person can give these rights up.</p>}
                    {self && onlyOwner && (
                      <p>
                        {members.hasNextPage
                          ? "Load all members to check for another owner."
                          : refusalReason("last_owner")}
                      </p>
                    )}
                  </>
                }
              >
                {options && options.length > 0 && (
                  <Change
                    target={person.user_id}
                    label={self && person.administrator ? "Step down" : "Change role"}
                    danger={self && person.administrator}
                    title={
                      <>
                        Change role for <Foreign value={person.name} />
                      </>
                    }
                    submit="Change role"
                    save={(form, headers) =>
                      api.PATCH("/orgs/{org}/members/{member}", {
                        params,
                        headers,
                        body: { role_id: read(form, "role") },
                      })
                    }
                  >
                    <RoleChoice roles={options} />
                    {self && <p>You may lose access to these settings.</p>}
                  </Change>
                )}
                {self && !onlyOwner && (
                  <Change
                    label="Leave organization"
                    danger
                    save={async (_, headers) => {
                      await api.DELETE("/orgs/{org}/membership", {
                        params: { path: { org: org.id } },
                        headers,
                      });
                      location.replace("/");
                      return undefined;
                    }}
                  >
                    <p>
                      You’ll lose access to <Foreign value={org.name} /> and your API keys here will be
                      revoked.
                    </p>
                  </Change>
                )}
                {!self && !otherAdmin && edit && (
                  <Change
                    label="Remove member"
                    danger
                    title={
                      <>
                        Remove <Foreign value={person.name} />?
                      </>
                    }
                    save={(_, headers) => api.DELETE("/orgs/{org}/members/{member}", { params, headers })}
                  >
                    <p>This ends their membership and revokes their API keys in this organization.</p>
                  </Change>
                )}
              </Row>
            );
          })
        }
      </Results>
    </>
  );
}

function Invite({
  org,
  roles,
  previous,
}: {
  org: Organization;
  roles?: Schema["Role"][];
  previous?: Schema["Invitation"];
}) {
  return (
    <Change
      target={previous?.id}
      label={previous ? "Make a new link" : "Invite member"}
      primary={!previous}
      submit="Create invitation"
      delivery="If you lose the link, make a new one."
      save={(form, headers) =>
        api
          .POST("/orgs/{org}/invitations", {
            params: { path: { org: org.id } },
            headers,
            body: {
              email: previous?.email ?? read(form, "email").trim(),
              role_id: previous?.role.id ?? read(form, "role"),
            },
          })
          .then(reveal)
      }
    >
      {previous ? (
        <p>
          <Foreign value={previous.email} /> · <Foreign value={previous.role.name} />
        </p>
      ) : (
        <>
          <Field label="Email address" name="email" type="email" autoFocus />
          <RoleChoice roles={roles?.filter((role) => covers(org, role))} />
        </>
      )}
      <p>
        Ark sends no mail. Share the link privately. A new link replaces any previous invitation for this
        address.
      </p>
    </Change>
  );
}

export function Invitations({ org }: { org: Organization }) {
  const path = { org: org.id };
  const invites = usePages(["access", org.id, "invitations"], (query, signal) =>
    api.GET("/orgs/{org}/invitations", { params: { path, query }, signal }),
  );
  const canRead = org.permissions.includes("member:read");
  const roles = useRoles(org.id, canRead);
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Invitations</h2>
        {(!canRead || (roles.data && !denied(roles.error))) && <Invite org={org} roles={roles.data} />}
      </div>
      {roles.error && (
        <Failure error={roles.error} retry={roles.refetch} partial="Role options could not be loaded." />
      )}
      <Results query={invites} empty={<p>No open invitations.</p>}>
        {(rows) =>
          rows.map((item) => (
            <Row
              key={item.email}
              name={item.email}
              detail={
                <>
                  <Foreign value={item.role.name} /> · Invited by <Foreign value={item.invited_by} /> · Link
                  ends <Time at={item.expires_at} />
                </>
              }
            >
              {(!canRead ||
                (!denied(roles.error) &&
                  roles.data?.some((role) => role.id === item.role.id && covers(org, role)))) && (
                <Invite org={org} previous={item} />
              )}
              <Change
                label="Revoke invitation"
                danger
                save={(_, headers) =>
                  api.DELETE("/orgs/{org}/invitations/{invitation}", {
                    params: { path: { ...path, invitation: item.id } },
                    headers,
                  })
                }
              >
                <p>
                  The link for <Foreign value={item.email} /> will stop working immediately.
                </p>
              </Change>
            </Row>
          ))
        }
      </Results>
    </>
  );
}
