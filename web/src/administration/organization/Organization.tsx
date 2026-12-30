import { api, type Organization, payload } from "../../api/client";
import { OrganizationName } from "../../auth/Organization";
import { Results, Status } from "../../storage/Status";
import { Change, read } from "../../ui/Change";
import { refusalReason, SecurityLink } from "../../ui/Feedback";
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

export function Security({ org, user }: { org: Organization; user: string }) {
  const read = org.permissions.includes("member:read");
  const members = useMembers(org.id, read);
  const required = org.two_step_required;
  const complete = read && !members.isPending && !members.error && !members.hasNextPage;
  const without = members.rows.filter((person) => !person.two_step);
  const blocked = complete && without.some((person) => person.administrator);
  const impact =
    without.length === 1 ? "1 member has no second step." : `${without.length} members have no second step.`;
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Security</h2>
      </div>
      <section className="block">
        {org.permissions.includes("member:manage") ? (
          <Change
            key={String(required)}
            label="Require two-step sign-in"
            toggle={{ selected: required, disabled: !required && read && (!complete || blocked) }}
            title={required ? "Stop requiring two-step sign-in?" : "Require two-step sign-in?"}
            submit={required ? "Stop requiring" : "Require two-step sign-in"}
            danger={required}
            save={(_, headers) =>
              api.PUT("/orgs/{org}/two-step", {
                params: { path: { org: org.id } },
                headers,
                body: { required: !required },
              })
            }
          >
            {required ? (
              <p>Members will be able to open this organization without a second step.</p>
            ) : (
              <p>
                {complete ? impact : "The number of members without a second step is unavailable."}{" "}
                Members without one keep their membership but lose access until they add a passkey or an
                authenticator app. Their personal API keys stop working here too.
              </p>
            )}
            <p>Service accounts are unaffected.</p>
          </Change>
        ) : (
          <h3>Two-step sign-in {required ? "required" : "optional"}</h3>
        )}
        {complete && <p>{without.length ? impact : "Everyone has a second step."}</p>}
        {!required && blocked && <p>{refusalReason("administrator_without_two_step")}</p>}
        {!required && members.hasNextPage && <p>Load all members to check who needs a second step.</p>}
        {read && (
          <Results query={members} empty={<p>No members.</p>}>
            {(rows) =>
              rows.map((person) => (
                <Row
                  key={person.user_id}
                  name={person.name}
                  detail={
                    <>
                      <Foreign value={person.email} />
                      {person.administrator && " · Administrator"}
                    </>
                  }
                >
                  {person.two_step ? (
                    "Two-step sign-in"
                  ) : (
                    <>
                      <Status mark={required || person.administrator ? "caution" : "normal"}>
                        No second step
                      </Status>
                      {person.user_id === user && <SecurityLink org={org.id} />}
                    </>
                  )}
                </Row>
              ))
            }
          </Results>
        )}
      </section>
    </>
  );
}
