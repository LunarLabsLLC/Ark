import { api, type Organization, payload } from "../../api/client";
import { OrganizationName } from "../../auth/Organization";
import { Results } from "../../storage/Status";
import { Change, read } from "../../ui/Change";
import { Foreign } from "../../ui/Foreign";
import { RecordView, Row, useRecord } from "../../ui/Records";
import { useMembers } from "./Members";

export function General({ org }: { org: Organization }) {
  const params = { path: { org: org.id } };
  const record = useRecord([org.id, "general"], (signal) =>
    api.GET("/orgs/{org}", { params, signal }).then(payload),
  );
  return (
    <>
      <div className="storage-row list-tools">
        <h2>General</h2>
      </div>
      <RecordView query={record}>
        {(item) => (
          <>
            <Row name="Organization name" detail={<Foreign value={item.name} />}>
              {org.permissions.includes("org:update") && item.permissions.includes("org:update") && (
                <Change
                  label="Rename organization"
                  submit="Save name"
                  save={(form, headers) =>
                    api.PATCH("/orgs/{org}", { params, headers, body: { name: read(form, "name").trim() } })
                  }
                >
                  <OrganizationName name={item.name} />
                </Change>
              )}
            </Row>
            <Row name="Your role" detail={<Foreign value={item.role.name} />} />
          </>
        )}
      </RecordView>
    </>
  );
}

export function Security({ org }: { org: Organization }) {
  const members = useMembers(org.id);
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Security</h2>
      </div>
      <section className="block">
        <h3>Two-step sign-in</h3>
        <p>Members manage their own sign-in methods. Ark cannot require a second step for everyone yet.</p>
        <Results query={members} empty={<p>No members.</p>}>
          {(rows) =>
            rows.map((person) => (
              <Row key={person.user_id} name={person.name} detail={<Foreign value={person.email} />}>
                {person.two_step ? "Two-step sign-in" : "No second step"}
              </Row>
            ))
          }
        </Results>
      </section>
    </>
  );
}
