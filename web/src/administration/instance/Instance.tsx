import { api, payload } from "../../api/client";
import { usePages } from "../../api/data";
import { createOrganization, OrganizationName } from "../../auth/Organization";
import { Results, Time } from "../../storage/Status";
import { Change, read } from "../../ui/Change";
import { Foreign } from "../../ui/Foreign";
import { RecordView, Row, useRecord } from "../../ui/Records";

export function Organizations() {
  const orgs = usePages(["access", "organizations"], (query, signal) =>
    api.GET("/admin/organizations", { params: { query }, signal }),
  );
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Organizations</h2>
        <Change
          label="Create organization"
          primary
          save={(form, headers) => createOrganization(read(form, "name").trim(), headers)}
        >
          <OrganizationName />
          <p>You’ll be the owner of this organization.</p>
        </Change>
      </div>
      <Results query={orgs} empty={<p>No organizations.</p>}>
        {(rows) =>
          rows.map((org) => (
            <Row
              key={org.id}
              name={org.name}
              detail={
                <>
                  {org.member_count} {org.member_count === 1 ? "member" : "members"} · Created{" "}
                  <Time at={org.created_at} />
                  <div>
                    Owners · <Foreign value={org.owners.join(", ")} />
                  </div>
                </>
              }
            />
          ))
        }
      </Results>
    </>
  );
}

export function Users() {
  const users = usePages(["access", "users"], (query, signal) =>
    api.GET("/admin/users", { params: { query }, signal }),
  );
  return (
    <>
      <h2>Users</h2>
      <Results query={users} empty={<p>No users.</p>}>
        {(rows) =>
          rows.map((user) => (
            <Row
              key={user.id}
              name={user.name}
              detail={
                <>
                  <Foreign value={user.email} /> · {user.two_step ? "Two-step sign-in" : "No second step"} ·
                  Created <Time at={user.created_at} />
                </>
              }
            >
              {user.instance_admin && "Instance administrator"}
            </Row>
          ))
        }
      </Results>
    </>
  );
}

export function System() {
  const system = useRecord(["system"], (signal) => api.GET("/admin/system", { signal }).then(payload));
  return (
    <>
      <h2>System</h2>
      <RecordView query={system}>
        {(info) => (
          <>
            <Row name="Ark server" detail={<Foreign value={info.public_url} />}>
              <Foreign value={info.version} />
            </Row>
            <Row name="Database">
              <Foreign value={info.database_version} />
            </Row>
          </>
        )}
      </RecordView>
    </>
  );
}
