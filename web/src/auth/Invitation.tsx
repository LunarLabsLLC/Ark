import { useEffect, useState } from "react";
import { Button, Form } from "react-aria-components";
import { type Account, api, csrf, payload, Problem, type Schema } from "../api/client";
import { Failure, Waiting } from "../ui/Feedback";
import { Foreign } from "../ui/Foreign";
import { Field, Submit } from "./Fields";
import { SignIn } from "./SignIn";

type Props = {
  token: string;
  account?: Account | null;
  complete: (id: string) => Promise<void>;
  leave: () => Promise<void>;
};

export function Invitation({ token, account, complete, leave }: Props) {
  const [offer, setOffer] = useState<Schema["Offer"]>();
  const [error, fail] = useState<unknown>();
  const [controller, retry] = useState(() => new AbortController());
  const [busy, pending] = useState(false);
  const [signIn, select] = useState(false);
  const [generation, clear] = useState(0);

  useEffect(() => {
    if (!token) return;
    const signal = controller.signal;
    void api
      .POST("/auth/invitations/preview", { body: { token }, signal })
      .then(payload)
      .then(setOffer)
      .catch((reason) => {
        if (!signal.aborted) fail(reason);
      });
    return () => controller.abort();
  }, [token, controller]);

  async function join(form: FormData) {
    if (busy) return;
    pending(true);
    fail(undefined);
    clear((n) => n + 1);
    try {
      if (account) {
        if (account.email !== offer?.email) return await leave();
        await api.POST("/invitations/accept", { body: { token }, headers: csrf(account.csrf_token) });
      } else {
        await api.POST("/auth/invitations/register", {
          body: { token, name: String(form.get("name")).trim(), password: String(form.get("password")) },
        });
      }
      location.replace("/");
    } catch (reason) {
      fail(reason);
    } finally {
      pending(false);
    }
  }
  if (!token || (error instanceof Problem && error.code === "invitation_invalid"))
    return (
      <>
        <title>Invitation · Ark</title>
        <h1>This invitation no longer works.</h1>
        <a href="/">Return to Ark</a>
      </>
    );
  if (!offer) {
    const again = () => {
      fail(undefined);
      retry(new AbortController());
    };
    return error ? (
      <>
        <title>Invitation · Ark</title>
        <Failure error={error} retry={again} />
      </>
    ) : (
      <Waiting retry={again} />
    );
  }
  const wrong = account && account.email !== offer.email;
  return (
    <>
      {signIn && !account ? (
        <SignIn email={offer.email} invitation={token} complete={complete} />
      ) : (
        <>
          <title>Invitation · Ark</title>
          <h1>
            Join <Foreign value={offer.organization_name} />
          </h1>
          <p>
            <Foreign value={offer.email} /> was invited as <Foreign value={offer.role_name} />.
          </p>
          <Form
            onSubmit={(e) => {
              e.preventDefault();
              void join(new FormData(e.currentTarget));
            }}
          >
            {wrong && (
              <p>
                You’re signed in as <Foreign value={account.email} />. Sign out and open the invitation again.
              </p>
            )}
            {!account && (
              <>
                <Field name="name" label="Name" autoComplete="name" maxLength={100} autoFocus />
                <Field
                  key={generation}
                  label="Password"
                  name="password"
                  autoComplete="new-password"
                  type="password"
                  minLength={12}
                  autoFocus={generation > 0}
                  help="Use at least 12 characters and at most 256 bytes."
                />
              </>
            )}
            {error != null && <Failure error={error} />}
            <Submit
              label={wrong ? "Sign out" : account ? "Accept invitation" : "Create account and join"}
              busy={busy}
            />
          </Form>
        </>
      )}
      {!account && (
        <Button
          isDisabled={busy}
          onPress={() => {
            select(!signIn);
            fail(undefined);
          }}
        >
          {signIn ? "Create account" : "Sign in with an existing account"}
        </Button>
      )}
      <a href="/">Return to Ark</a>
    </>
  );
}
