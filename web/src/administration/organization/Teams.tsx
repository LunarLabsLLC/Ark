import { useContext, useState } from "react";
import { Button } from "react-aria-components";
import { api, type Organization, type Schema } from "../../api/client";
import { denied, usePages } from "../../api/data";
import { Results, Time } from "../../storage/Status";
import { ReturnDraft, usePageState, useSaved } from "../../auth/resume";
import { Change, read } from "../../ui/Change";
import { Foreign, visible } from "../../ui/Foreign";
import { LabelFields, Row } from "../../ui/Records";
import { useMembers } from "./Members";

function TeamForm({ org, team }: { org: string; team?: Schema["Team"] }) {
  return (
    <Change
      target={team?.id}
      label={team ? "Edit team" : "Create team"}
      primary={!team}
      submit={team ? "Save changes" : "Create team"}
      save={(form, headers) => {
        const body = { name: read(form, "name").trim(), description: read(form, "description").trim() };
        return team
          ? api.PATCH("/orgs/{org}/teams/{team}", { params: { path: { org, team: team.id } }, headers, body })
          : api.POST("/orgs/{org}/teams", { params: { path: { org } }, headers, body });
      }}
    >
      <LabelFields item={team} />
    </Change>
  );
}

function MemberChoice({ org, existing }: { org: string; existing: Schema["TeamMember"][] }) {
  const members = useMembers(org);
  const saved = useSaved(
    "member",
    members.rows.map((member) => member.user_id),
  );
  return (
    <>
      <label className="field">
        <span>Member</span>
        <select name="member" key={saved} required defaultValue={saved}>
          <option value="" disabled>
            Choose a member
          </option>
          {!denied(members.error) &&
            members.rows
              .filter((person) => !existing.some((member) => member.user_id === person.user_id))
              .map((person) => (
                <option key={person.user_id} value={person.user_id}>
                  {visible(person.name)} · {visible(person.email)}
                </option>
              ))}
        </select>
      </label>
      <Results query={members} empty={<p>No organization members.</p>}>
        {() => null}
      </Results>
    </>
  );
}

function Roster({ org, team, manage }: { org: string; team: Schema["Team"]; manage: boolean }) {
  const path = { org, team: team.id };
  const roster = usePages(["access", org, "teams", team.id], (query, signal) =>
    api.GET("/orgs/{org}/teams/{team}/members", { params: { path, query }, signal }),
  );
  return (
    <section className="roster">
      <div className="storage-row list-tools">
        <h3>Team members</h3>
        {manage && !roster.isPending && !roster.error && (
          <Change
            target={team.id}
            label="Add member"
            title={
              <>
                Add to <Foreign value={team.name} />
              </>
            }
            save={(form, headers) =>
              api.POST("/orgs/{org}/teams/{team}/members", {
                params: { path },
                headers,
                body: { user_id: read(form, "member") },
              })
            }
          >
            <MemberChoice org={org} existing={roster.rows} />
          </Change>
        )}
      </div>
      <Results query={roster} empty={<p>Nobody belongs to this team yet.</p>}>
        {(rows) =>
          rows.map((person) => (
            <Row
              key={person.user_id}
              name={person.name}
              detail={
                <>
                  <Foreign value={person.email} /> · Added <Time at={person.added_at} />
                </>
              }
            >
              {manage && (
                <Change
                  label="Remove from team"
                  danger
                  save={(_, headers) =>
                    api.DELETE("/orgs/{org}/teams/{team}/members/{member}", {
                      params: { path: { ...path, member: person.user_id } },
                      headers,
                    })
                  }
                >
                  <p>
                    <Foreign value={person.name} /> will lose access granted by <Foreign value={team.name} />.
                  </p>
                </Change>
              )}
            </Row>
          ))
        }
      </Results>
    </section>
  );
}

export function useTeams(org: string, enabled = true) {
  return usePages(
    ["access", org, "teams"],
    (query, signal) => api.GET("/orgs/{org}/teams", { params: { path: { org }, query }, signal }),
    undefined,
    enabled,
  );
}

export function Teams({ org }: { org: Organization }) {
  const [selected, select] = useState(useContext(ReturnDraft)?.selected ?? "");
  usePageState({ selected });
  const canRead = org.permissions.includes("member:read");
  const teams = useTeams(org.id, canRead);
  const manage = org.permissions.includes("team:manage");
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Teams</h2>
        {manage && <TeamForm org={org.id} />}
      </div>
      {!canRead ? (
        <p>You do not have permission to list teams.</p>
      ) : (
        <Results query={teams} empty={<p>No teams.</p>}>
          {(rows) =>
            rows.map((team) => (
              <div className="team" key={team.id}>
                <Row
                  name={team.name}
                  detail={
                    <>
                      {team.member_count} {team.member_count === 1 ? "member" : "members"}
                      {team.description && (
                        <p>
                          <Foreign value={team.description} />
                        </p>
                      )}
                    </>
                  }
                >
                  <Button
                    className="secondary"
                    aria-expanded={selected === team.id}
                    onPress={() => select(selected === team.id ? "" : team.id)}
                  >
                    {selected === team.id ? "Hide members" : "View members"}
                  </Button>
                  {manage && (
                    <>
                      <TeamForm org={org.id} team={team} />
                      <Change
                        label="Delete team"
                        danger
                        title={
                          <>
                            Delete <Foreign value={team.name} />?
                          </>
                        }
                        save={(_, headers) =>
                          api.DELETE("/orgs/{org}/teams/{team}", {
                            params: { path: { org: org.id, team: team.id } },
                            headers,
                          })
                        }
                      >
                        <p>Everyone on this team will lose the access it grants.</p>
                      </Change>
                    </>
                  )}
                </Row>
                {selected === team.id && <Roster org={org.id} team={team} manage={manage} />}
              </div>
            ))
          }
        </Results>
      )}
    </>
  );
}
