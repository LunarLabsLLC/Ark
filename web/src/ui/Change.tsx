import { skipToken, useQuery } from "@tanstack/react-query";
import { type ReactNode, useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Button, Dialog, DialogTrigger, Form, Heading, Modal, ModalOverlay, Switch } from "react-aria-components";
import {
  type Account,
  api,
  client,
  csrf,
  payload,
  Problem,
  requiresSignIn,
  type Prompt,
  type Schema,
} from "../api/client";
import { Field, SecretGeneration, Submit } from "../auth/Fields";
import { FormFields, ReturnDraft, useEntries } from "../auth/resume";
import { Time } from "../storage/Status";
import { Copy, Failure } from "./Feedback";

type Issued =
  Schema["RecoveryCodes"] | Schema["MadeInvitation"] | Schema["MadeAPIKey"] | Schema["AuthenticatorAppSetup"];
type Delivery = {
  label: string;
  value: string;
  setup?: Pick<Schema["AuthenticatorAppSetup"], "qr_code" | "expires_at">;
};

export function reveal(answer: { data?: Issued }): Delivery | undefined {
  const data = payload(answer);
  if ("link" in data) return { label: "Invitation link", value: data.link };
  if ("qr_code" in data)
    return {
      label: "Authenticator secret",
      value: data.secret,
      setup: { qr_code: data.qr_code, expires_at: data.expires_at },
    };
  if ("secret" in data) return { label: "API key", value: data.secret };
  if (data.recovery_codes.length) return { label: "Recovery codes", value: data.recovery_codes.join("\n") };
}

export const read = (form: FormData, name: string) => String(form.get(name) ?? "");
const entries = (form: HTMLFormElement) => JSON.stringify([...new FormData(form)]);
export const endsSessions = "This ends your other sessions.";
const once = "Ark shows this one time. It cannot be shown again.";

type Props = {
  label: string;
  target?: string;
  submit?: string;
  title?: ReactNode;
  children?: ReactNode;
  danger?: boolean;
  primary?: boolean;
  toggle?: { selected: boolean; disabled: boolean };
  delivery?: string;
  done?: string;
  save: (
    form: FormData,
    headers: ReturnType<typeof csrf>,
    signal: AbortSignal,
  ) => Promise<{ data?: unknown } | Delivery | undefined>;
};

function QR({ png }: { png: string }) {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const canvas = ref.current;
    if (!canvas || !png.startsWith("data:image/png;base64,")) return;
    const bytes = Uint8Array.from(atob(png.slice(png.indexOf(",") + 1)), (char) => char.charCodeAt(0));
    void createImageBitmap(new Blob([bytes], { type: "image/png" }))
      .then((image) => {
        if (canvas.isConnected) canvas.getContext("2d")?.drawImage(image, 0, 0, canvas.width, canvas.height);
        image.close();
      })
      .catch(() => {
        canvas.hidden = true;
      });
  }, [png]);
  return <canvas ref={ref} role="img" width={400} height={400} aria-label="Authenticator QR code" />;
}

export function Change(props: Props) {
  const key = `${props.label}:${props.target ?? ""}`;
  const [restored, reset] = useEntries(key);
  const cleared = useContext(ReturnDraft)?.cleared === key;
  const [open, setOpen] = useState(!!restored || cleared);
  const [busy, pending] = useState(false);
  const [secret, show] = useState<Delivery>();
  const [confirm, ask] = useState(false);
  const clearedMessage = `The secret was cleared for sign-in. It cannot be shown again. ${props.delivery ?? ""}`;
  const [message, say] = useState(cleared ? clearedMessage : "");
  const [error, fail] = useState<unknown>();
  const controller = useRef<AbortController | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const initial = useRef("");
  const mount = useCallback((node: HTMLFormElement | null) => {
    form.current = node;
    if (node) initial.current = entries(node);
  }, []);
  const heading = useRef<HTMLHeadingElement>(null);
  const { data: prompt } = useQuery<Prompt | null>({
    queryKey: ["prompt"],
    queryFn: skipToken,
    subscribed: open,
  });
  const { label, title, submit, danger, primary, delivery, save, done } = props;
  const setup = secret?.setup;

  const [generation, clear] = useState(0);

  function refresh() {
    const opener = trigger.current;
    void Promise.all(
      ["access", "orgs", "me"].map((name) => client.invalidateQueries({ queryKey: [name] })),
    ).then(() => {
      requestAnimationFrame(() => {
        if (!opener?.isConnected && document.activeElement === document.body)
          document.querySelector<HTMLElement>(".page-title h1")?.focus();
      });
    });
  }

  function close() {
    setOpen(false);
    reset(undefined);
    show(undefined);
    ask(false);
    say("");
    fail(undefined);
    if (secret || message || error) refresh();
  }

  useLayoutEffect(() => {
    if (!open || !prompt) return;
    clear((n) => n + 1);
    controller.current?.abort();
    if (secret) {
      show(undefined);
      ask(false);
      say(clearedMessage);
    }
  }, [open, prompt, secret, clearedMessage]);

  useEffect(() => {
    if (!open) return;
    const stop = () => {
      controller.current?.abort();
      controller.current = null;
    };
    const leave = () => {
      clear((n) => n + 1);
      stop();
      setOpen(false);
      show(undefined);
    };
    window.addEventListener("pagehide", leave);
    return () => {
      window.removeEventListener("pagehide", leave);
      stop();
    };
  }, [open]);

  useLayoutEffect(() => {
    if (secret || confirm || message) heading.current?.focus();
  }, [secret, confirm, message]);

  useLayoutEffect(() => {
    if (error && matchMedia("(pointer: fine)").matches)
      form.current?.querySelector<HTMLInputElement>('input[type="password"]')?.focus();
  }, [error]);

  async function send(data: FormData) {
    if (busy || prompt || (secret && !setup)) return;
    clear((n) => n + 1);
    fail(undefined);
    const account = client.getQueryData<Account>(["me"]);
    if (!account) {
      client.setQueryData<Prompt>(["prompt"], "expired");
      return;
    }
    const headers = csrf(account.csrf_token);
    const attempt = new AbortController();
    controller.current = attempt;
    const { signal } = attempt;
    const left = () => controller.current !== attempt;
    pending(true);
    try {
      const answer = setup
        ? await api
            .POST("/me/authenticator-app/confirm", { body: { code: read(data, "code") }, headers, signal })
            .then(reveal)
        : await save(data, headers, signal);
      if (left()) return;
      if (answer && "value" in answer) show(answer);
      else if (done) say(done);
      else {
        close();
        if (!secret && !error) refresh();
      }
    } catch (reason) {
      if (left()) return;
      const answered = reason instanceof Problem && reason.status < 500;
      if (!answered && (delivery || signal.aborted)) {
        say(`Ark did not return a result. The change may have been saved. ${delivery ?? ""}`);
        show(undefined);
      } else {
        fail(reason);
      }
    } finally {
      pending(false);
    }
  }

  return (
    <DialogTrigger
      isOpen={open}
      onOpenChange={(next) => {
        if (next) setOpen(true);
        else if (secret) ask(true);
        else close();
      }}
    >
      {props.toggle ? (
        <Switch
          className="consent"
          isSelected={props.toggle.selected}
          isDisabled={props.toggle.disabled}
          onChange={() => setOpen(true)}
        >
          <span className="track" aria-hidden="true" />
          {label}
        </Switch>
      ) : (
        <Button ref={trigger} className={danger ? "quiet danger" : primary ? "primary" : "secondary"}>
          {label}
        </Button>
      )}
      <ModalOverlay isDismissable={!busy} isKeyboardDismissDisabled={busy}>
        <Modal>
          <Dialog>
            <Heading ref={heading} tabIndex={-1} slot="title">
              {confirm ? "Close? This cannot be shown again." : (secret?.label ?? title ?? label)}
            </Heading>
            {confirm ? (
              <div className="storage-row end">
                <Button className="secondary" onPress={() => ask(false)}>
                  Keep open
                </Button>
                <Button className="destructive" onPress={close}>
                  Close anyway
                </Button>
              </div>
            ) : message ? (
              <>
                <p role="status" data-cleared={message === clearedMessage ? key : undefined}>
                  {message}
                </p>
                <Button className="secondary" onPress={close}>
                  Close
                </Button>
              </>
            ) : (
              <SecretGeneration value={generation}>
                <Form
                  ref={mount}
                  data-resume={secret || !props.children ? undefined : key}
                  autoComplete="off"
                  onSubmit={(event) => {
                    event.preventDefault();
                    const filled = entries(event.currentTarget);
                    if (!restored && filled !== "[]" && filled === initial.current) return close();
                    void send(new FormData(event.currentTarget));
                  }}
                >
                  {secret ? (
                    <>
                      {setup && (
                        <>
                          <p>
                            Scan or enter this secret before <Time at={setup.expires_at} />.
                          </p>
                          <QR png={setup.qr_code} />
                        </>
                      )}
                      <div className="one-time">
                        <code>{secret.value}</code>
                        <Copy label={secret.label.toLowerCase()} value={secret.value} />
                      </div>
                      {setup && (
                        <Field
                          name="code"
                          label="Authenticator code"
                          type="password"
                          inputMode="numeric"
                          autoComplete="one-time-code"
                        />
                      )}
                    </>
                  ) : (
                    <FormFields value={restored ?? {}}>{props.children}</FormFields>
                  )}
                  {delivery && (
                    <p>
                      {once} {setup ? endsSessions : delivery}
                    </p>
                  )}
                  {requiresSignIn(error) ? (
                    <p role="status">The change was not saved. Review the form and submit it again.</p>
                  ) : (
                    error != null && <Failure error={error} />
                  )}
                  <div className="storage-row end">
                    {secret && !setup ? (
                      <Button className="primary" onPress={close}>
                        I have stored it
                      </Button>
                    ) : (
                      <>
                        <Button
                          className="secondary"
                          onPress={() => (secret ? ask(true) : close())}
                          isDisabled={busy}
                        >
                          Cancel
                        </Button>
                        <Submit
                          label={setup ? "Confirm app" : (submit ?? label)}
                          busy={busy}
                          danger={danger}
                        />
                      </>
                    )}
                  </div>
                </Form>
              </SecretGeneration>
            )}
          </Dialog>
        </Modal>
      </ModalOverlay>
    </DialogTrigger>
  );
}
