import { useQuery } from "@tanstack/react-query";
import { Link, Navigate, useLocation } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import { Button, Form } from "react-aria-components";
import { api, client, csrf, payload, Problem, type Prompt, type Schema, type Account } from "../api/client";
import { Failure, refusalReason, Waiting } from "../ui/Feedback";
import { Foreign } from "../ui/Foreign";
import { Icon } from "../ui/Icon";
import { Field, Submit } from "./Fields";
import { passkey, supportsPasskeys } from "./passkey";
import { rememberPage } from "./resume";

const providerSession = "ark.providerSession";
const returningWithSession = location.pathname === "/sign-in" && sessionStorage.getItem(providerSession);
sessionStorage.removeItem(providerSession);

export function leaveForProvider(address: string, expired = false) {
  const target = new URL(address);
  if (target.protocol !== "https:" || target.username || target.password)
    throw new Problem(502, "provider_failed");
  const account = client.getQueryData<Account>(["me"]);
  if (!expired && account) sessionStorage.setItem(providerSession, "1");
  const prompt = client.getQueryData<Prompt>(["prompt"]);
  if (!account || prompt) rememberPage(account?.id, prompt === "recent");
  location.assign(target);
}

type Props = {
  setup?: boolean;
  prompt?: Prompt;
  invitation?: string;
  email?: string;
  complete: (id: string) => Promise<void>;
};

export function SignIn(props: Props) {
  const path = useLocation({ select: (location) => location.pathname });
  const config = useQuery({
    queryKey: ["sign-in"],
    queryFn: async ({ signal }) => {
      const data = await api.GET("/auth/config", { signal }).then(payload);
      const attempt =
        data.setup_open || props.prompt ? null : (await api.GET("/auth/attempt", { signal })).data;
      return { ...data, attempt };
    },
    refetchOnWindowFocus: false,
  });
  if (config.isPending) return <Waiting retry={config.refetch} />;
  if (config.isError)
    return (
      <>
        <title>Sign in · Ark</title>
        <Failure error={config.error} retry={config.refetch} />
      </>
    );
  if (path === "/" && !props.prompt && location.pathname !== "/sign-in")
    return <Navigate replace to={config.data.setup_open ? "/setup" : "/sign-in"} />;
  if (props.setup && !config.data.setup_open) return <Closed />;
  return (
    <Credentials
      key={String(config.data.setup_open)}
      {...props}
      setup={config.data.setup_open}
      initial={config.data.attempt}
      providers={config.data.providers}
      keys={config.data.passkeys}
    />
  );
}

function Closed() {
  return (
    <>
      <title>Already set up · Ark</title>
      <h1>Already set up</h1>
      <Link to="/sign-in" onClick={() => void client.invalidateQueries({ queryKey: ["sign-in"] })}>
        Sign in
      </Link>
    </>
  );
}

function Credentials({
  setup,
  initial,
  invitation,
  prompt,
  email,
  complete,
  keys,
  providers,
}: Props & {
  initial?: Schema["SignInAttempt"] | null;
  keys: boolean;
  providers: Schema["SignInConfig"]["providers"];
}) {
  const [step, setStep] = useState<Schema["Arrival"] | Schema["SignInAttempt"] | undefined>(
    initial?.step === "second_step" || initial?.step === "register" ? initial : undefined,
  );
  const [recovery, setRecovery] = useState(false);
  const [failure, setFailure] = useState<{ error: unknown; hint?: string } | undefined>(() =>
    initial?.step === "refused"
      ? { error: new Problem(403, initial.reason ?? "provider_failed") }
      : undefined,
  );
  const [busy, setBusy] = useState("");
  const [generation, clear] = useState(0);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const registration = step?.step === "register";
  const code =
    step && (recovery || !step.methods.includes("authenticator_app")) ? "recovery_code" : "authenticator_app";
  const canUseKey = keys && supportsPasskeys() && (!step || step.methods.includes("passkey"));
  const title = registration
    ? "Create account"
    : step
      ? "Second step"
      : setup
        ? "Create administrator"
        : prompt === "expired"
          ? "Session expired"
          : prompt
            ? "Sign in again"
            : "Sign in to Ark";

  async function run(action: string, send: (signal: AbortSignal) => Promise<Schema["Arrival"] | undefined>) {
    if (controller.current) return;
    const attempt = new AbortController();
    controller.current = attempt;
    clear((key) => key + 1);
    setBusy(action);
    setFailure(undefined);
    try {
      const result = await send(attempt.signal);
      if (attempt.signal.aborted) return;
      if (result?.step === "signed_in" && result.account) await complete(result.account.id);
      else {
        setStep(result);
        setRecovery(false);
      }
    } catch (reason) {
      if (reason instanceof Problem) {
        const ended =
          registration &&
          ["email_taken", "invitation_invalid", "provider_connected_elsewhere"].includes(reason.code);
        if (ended || reason.code === "sign_in_stopped" || reason.code === "csrf_token_invalid")
          setStep(undefined);
      }
      const limited = reason instanceof Problem && reason.status === 429 && !step && action !== "submit";
      setFailure({
        error:
          reason instanceof DOMException && action === "key" ? new Problem(401, "passkey_refused") : reason,
        hint: limited ? "You can try your password instead." : undefined,
      });
    } finally {
      controller.current = null;
      setBusy("");
    }
  }

  function submit(form: HTMLFormElement) {
    const data = new FormData(form);
    const get = (name: string) => String(data.get(name) ?? "");
    void run("submit", async (signal) => {
      if (registration)
        return api
          .POST("/auth/attempt/register", {
            body: { name: get("name").trim() },
            headers: csrf(step.csrf_token),
            signal,
          })
          .then(payload);
      if (step)
        return (
          await api.POST("/auth/attempt/code", {
            body: { method: code, code: get("code").trim() },
            headers: csrf(step.csrf_token),
            signal,
          })
        ).data;
      const body = { email: get("email").trim(), password: get("password") };
      if (setup)
        return (
          await api.POST("/setup", {
            body: { ...body, name: get("name").trim(), secret: get("secret") },
            signal,
          })
        ).data;
      return (await api.POST("/auth/sign-in", { body, signal })).data;
    });
  }

  if (failure?.error instanceof Problem && failure.error.code === "already_set_up") return <Closed />;
  return (
    <>
      {!prompt && <title>{`${title} · Ark`}</title>}
      <h1>{title}</h1>
      {returningWithSession && initial?.step === "none" && generation === 0 && (
        <p role="status">{refusalReason("signed_out")}</p>
      )}
      {setup && (
        <p>
          The operator of this server made a setup secret and gave it to the server. Enter it here. Ark does
          not make one and never shows one.
        </p>
      )}
      {prompt && !step && (
        <p>
          {prompt === "recent"
            ? "This action needs a sign-in from the last hour."
            : "Sign in again to return to this page."}
        </p>
      )}
      <Form
        key={step ? code : title}
        onSubmit={(event) => {
          event.preventDefault();
          submit(event.currentTarget);
        }}
      >
        {registration ? (
          <>
            {step.reported && (
              <p>
                Use <Foreign value={step.reported.email} /> for your Ark account.
              </p>
            )}
            <Field label="Name" name="name" autoComplete="name" maxLength={100} autoFocus />
          </>
        ) : step ? (
          step.methods.includes(code) && (
            <Field
              key={generation}
              label={code === "recovery_code" ? "Recovery code" : "Authenticator code"}
              name="code"
              type="password"
              autoComplete="one-time-code"
              autoFocus
              inputMode={code === "authenticator_app" ? "numeric" : "text"}
            />
          )
        ) : (
          <>
            {setup && (
              <Field
                key={`secret-${generation}`}
                label="Setup secret"
                name="secret"
                type="password"
                autoComplete="off"
                autoFocus
              />
            )}
            <Field
              label="Email address"
              name="email"
              type="email"
              autoComplete="username"
              defaultValue={email}
              autoFocus={!setup && !email}
            />
            {setup && <Field label="Name" name="name" autoComplete="name" maxLength={100} />}
            <Field
              key={`password-${generation}`}
              label="Password"
              name="password"
              type="password"
              autoFocus={!!email || (!setup && busy === "submit")}
              autoComplete={setup ? "new-password" : "current-password"}
              help={setup ? "Use at least 12 characters and at most 256 bytes." : undefined}
            />
          </>
        )}
        {failure && <Failure {...failure} />}
        {(!step || registration || step.methods.includes(code)) && (
          <Submit label={registration || setup ? title : step ? "Continue" : "Sign in"} busy={busy !== ""} />
        )}
        {!setup && canUseKey && (
          <Button
            className="secondary"
            isPending={busy !== ""}
            onPress={() => {
              void run("key", (signal) => passkey(step?.csrf_token, signal));
            }}
          >
            {busy === "key" ? <span className="spinner" /> : <Icon name="fingerprint" />}Use a passkey
          </Button>
        )}
        {!setup &&
          !step &&
          providers.map(({ id, name }) => (
            <Button
              className="secondary"
              key={id}
              isPending={busy === id}
              isDisabled={!!busy && busy !== id}
              onPress={() =>
                run(id, async (signal) => {
                  const { address } = await api
                    .POST("/auth/providers/{provider}/start", {
                      params: { path: { provider: id } },
                      body: { invitation },
                      signal,
                    })
                    .then(payload);
                  leaveForProvider(address, prompt === "expired");
                  return undefined;
                })
              }
            >
              {busy === id && <span className="spinner" />}Continue with <Foreign value={name} />
            </Button>
          ))}
        {step && (
          <>
            {!registration && !canUseKey && !step.methods.includes(code) && (
              <p>Passkeys are unavailable in this browser.</p>
            )}
            {step.methods.includes("authenticator_app") && step.methods.includes("recovery_code") && (
              <Button
                className="quiet"
                isDisabled={!!busy}
                onPress={() => {
                  setRecovery(!recovery);
                  setFailure(undefined);
                }}
              >
                {recovery ? "Use an authenticator code" : "Use a recovery code"}
              </Button>
            )}
            <Button
              className="quiet"
              isDisabled={!!busy}
              onPress={() =>
                run("reset", async (signal) => {
                  await api.DELETE("/auth/attempt", { headers: csrf(step.csrf_token), signal });
                  return undefined;
                })
              }
            >
              Start again
            </Button>
          </>
        )}
      </Form>
    </>
  );
}
