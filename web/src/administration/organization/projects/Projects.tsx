import { useContext, useState } from "react";
import { Button } from "react-aria-components";
import type { useProjects } from "../../../access/projects";
import { api, type Organization, type Schema } from "../../../api/client";
import { Field } from "../../../auth/Fields";
import { Results } from "../../../storage/Status";
import { ReturnDraft, usePageState } from "../../../auth/resume";
import { Change, read } from "../../../ui/Change";
import { Foreign } from "../../../ui/Foreign";
import { LabelFields, Row } from "../../../ui/Records";
import { ProjectAccess } from "./ProjectAccess";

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
  const grant = org.permissions.includes("project:grant");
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
                {grant && (
                  <Button
                    className="secondary"
                    aria-expanded={selected === item.id}
                    onPress={() => select(selected === item.id ? "" : item.id)}
                  >
                    {selected === item.id ? "Hide access" : "View access"}
                  </Button>
                )}
                {org.permissions.includes("project:update") && <Editor org={org.id} item={item} />}
              </Row>
              {grant && selected === item.id && <ProjectAccess org={org} project={item} />}
            </div>
          ))
        }
      </Results>
    </>
  );
}
