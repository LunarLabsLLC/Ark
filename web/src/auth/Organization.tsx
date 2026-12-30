import { useMutation } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { Form } from "react-aria-components";
import { type Account, api, client, csrf, payload, requiresSignIn } from "../api/client";
import { Failure } from "../ui/Feedback";
import { Stage } from "../ui/Stage";
import { accountPath } from "../shell/pages";
import { AccountMenu } from "../shell/AccountMenu";
import { useEntries } from "./resume";
import { Field, Submit } from "./Fields";

export function createOrganization(name: string, headers: ReturnType<typeof csrf>) {
  return api.POST("/admin/organizations", { headers, body: { name } });
}

export function OrganizationName({ name }: { name?: string }) {
  return (
    <Field
      label="Organization name"
      name="name"
      defaultValue={name}
      autoComplete="organization"
      maxLength={100}
      autoFocus
    />
  );
}

export function FirstOrganization({ account, leave }: { account: Account; leave: () => Promise<void> }) {
  const navigate = useNavigate();
  const [restored] = useEntries("organization");
  const create = useMutation({
    networkMode: "always",
    mutationFn: (name: string) => createOrganization(name, csrf(account.csrf_token)).then(payload),
    onSuccess: async (org) => {
      await navigate({ to: "/o/$org/overview", params: { org: org.id }, replace: true });
      await client.invalidateQueries({ queryKey: ["orgs"] });
    },
  });
  return (
    <Stage tools={<AccountMenu account={account} leave={leave} />}>
      {account.instance_admin ? (
        <>
          <title>Create organization · Ark</title>
          <h1>Create organization</h1>
          <p>You’ll be the owner of this organization.</p>
          <Form
            data-resume="organization"
            onSubmit={(event) => {
              event.preventDefault();
              create.mutate(String(new FormData(event.currentTarget).get("name")).trim());
            }}
          >
            <OrganizationName name={restored?.name?.[0]} />
            {create.isError && !requiresSignIn(create.error) && <Failure error={create.error} />}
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
      <Link to={accountPath}>Settings</Link>
    </Stage>
  );
}
