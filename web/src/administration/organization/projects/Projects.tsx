import { useContext, useEffect, useState } from "react";
import { Button } from "react-aria-components";
import { useKeys } from "../../../access/Keys";
import type { useProjects } from "../../../access/projects";
import { api, type Organization, type Schema } from "../../../api/client";
import type { usePages } from "../../../api/data";
import { Field } from "../../../auth/Fields";
import { Results } from "../../../storage/Status";
import { ReturnDraft, usePageState } from "../../../auth/resume";
import { Change, read } from "../../../ui/Change";
import { Foreign } from "../../../ui/Foreign";
import { LabelFields, Row } from "../../../ui/Records";
import { ProjectAccess, useProjectAccess } from "./ProjectAccess";

function useTotal<T>(query: ReturnType<typeof usePages<T>>, include?: (row: T) => boolean) {
  const { isEnabled, hasNextPage, isFetching, error, fetchNextPage, rows } = query;
  useEffect(() => {
    if (isEnabled && hasNextPage && !isFetching && !error) void fetchNextPage();
  }, [isEnabled, hasNextPage, isFetching, error, fetchNextPage]);
  if (!isEnabled || error) return "Count unavailable";
  if (query.isPending || hasNextPage || isFetching) return "Counting…";
  return include ? rows.filter(include).length : rows.length;
}

function DeletionImpact({ org, project }: { org: Organization; project: Schema["Project"] }) {
  const access = useTotal(useProjectAccess(org.id, project));
  const keys = useTotal(
    useKeys(org),
    (key) => key.project_id === project.id && !key.revoked_at && Date.parse(key.expires_at) > Date.now(),
  );
  return (
    <>
      <p>
        All access to this project ends immediately. API keys limited to it stop working. You cannot undo this.
      </p>
      <div aria-live="polite">
        <div>Project role assignments · {access}</div>
        <div>Active project keys · {keys}</div>
      </div>
    </>
  );
}

function Editor({ org, item }: { org: string; item?: Schema["Project"] }) {
  return (
    <Change
      target={item?.id}
      label={item ? "Edit project" : "Create project"}
      primary={!item}
      submit={item ? "Save changes" : "Create project"}
      save={(form, headers) => {
        const body = { name: read(form, "name").trim(), description: read(form, "description").trim() };
        return item
          ? api.PATCH("/orgs/{org}/projects/{project}", {
              params: { path: { org, project: item.id } },
              headers,
              body,
            })
          : api.POST("/orgs/{org}/projects", {
              params: { path: { org } },
              headers,
              body: { ...body, slug: read(form, "slug").trim() },
            });
      }}
    >
      <LabelFields item={item} />
      {!item && (
        <Field
          name="slug"
          label="Short name"
          minLength={2}
          maxLength={48}
          pattern="[a-z0-9][a-z0-9\-]*[a-z0-9]"
          help="Use lowercase letters, digits and hyphens between them. You cannot change this later."
        />
      )}
    </Change>
  );
}

export function Projects({ org, projects }: { org: Organization; projects: ReturnType<typeof useProjects> }) {
  const [selected, select] = useState(useContext(ReturnDraft)?.selected ?? "");
  usePageState({ selected });
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Projects</h2>
        {org.permissions.includes("project:create") && <Editor org={org.id} />}
      </div>
      <Results
        query={projects}
        empty={
          <p>
            {org.permissions.includes("project:read")
              ? "No projects yet. In this release a project holds access and nothing else."
              : "You do not have permission to list projects."}
          </p>
        }
      >
        {(rows) =>
          rows.map((item) => (
            <div className="team" key={item.id}>
              <Row
                name={item.name}
                detail={
                  <>
                    <code>
                      <Foreign value={item.slug} />
                    </code>
                    {item.description && (
                      <p>
                        <Foreign value={item.description} />
                      </p>
                    )}
                  </>
                }
              >
                {item.permissions.includes("project:grant") && (
                  <Button
                    className="secondary"
                    aria-expanded={selected === item.id}
                    onPress={() => select(selected === item.id ? "" : item.id)}
                  >
                    {selected === item.id ? "Hide access" : "View access"}
                  </Button>
                )}
                {item.permissions.includes("project:update") && <Editor org={org.id} item={item} />}
                {item.permissions.includes("project:delete") && (
                  <Change
                    target={item.id}
                    label="Delete project"
                    danger
                    title={
                      <>
                        Delete <Foreign value={item.name} />?
                      </>
                    }
                    save={(_, headers) =>
                      api.DELETE("/orgs/{org}/projects/{project}", {
                        params: { path: { org: org.id, project: item.id } },
                        headers,
                      })
                    }
                  >
                    <DeletionImpact org={org} project={item} />
                  </Change>
                )}
              </Row>
              {selected === item.id && item.permissions.includes("project:grant") && (
                <ProjectAccess org={org} project={item} />
              )}
            </div>
          ))
        }
      </Results>
    </>
  );
}
