import { useMutation } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { Form } from "react-aria-components";
import { type Account, api, client, csrf, payload, Problem } from "../api/client";
import { Failure } from "../ui/Feedback";
import { Stage } from "../ui/Stage";
import { AccountMenu } from "../shell/AccountMenu";
import { Field, Submit } from "./Fields";

export function FirstOrganization({ account, leave }: { account: Account; leave: () => Promise<void> }) {
  const navigate = useNavigate();
  const create = useMutation({
    networkMode: "always",
    mutationFn: (name: string) =>
      api
        .POST("/admin/organizations", {
          headers: csrf(account.csrf_token),
          body: { name },
        })
        .then(payload),
    onSuccess: async (org) => {
      await navigate({ to: "/o/$org/overview", params: { org: org.id }, replace: true });
      await client.invalidateQueries({ queryKey: ["orgs"] });
    },
  });
  const refused =
    create.error instanceof Problem &&
    (create.error.code === "recent_sign_in_required" || create.error.status === 401);
  return (
    <Stage tools={<AccountMenu account={account} leave={leave} />}>
      {account.instance_admin ? (
        <>
          <title>Create organization · Ark</title>
          <h1>Create organization</h1>
          <p>You’ll be the owner of this organization.</p>
          <Form
            onSubmit={(event) => {
              event.preventDefault();
              create.mutate(String(new FormData(event.currentTarget).get("name")).trim());
            }}
          >
            <Field
              label="Organization name"
              name="name"
              autoComplete="organization"
              maxLength={100}
              autoFocus
            />
            {create.isError && !refused && <Failure error={create.error} />}
            <Submit label="Create organization" busy={create.isPending} />
          </Form>
          <Link to="/admin/organizations">Administration</Link>
        </>
      ) : (
        <>
          <title>No organization · Ark</title>
          <h1>No organization</h1>
          <p>No organization has you as a member. Ask for an invitation.</p>
        </>
      )}
    </Stage>
  );
}
