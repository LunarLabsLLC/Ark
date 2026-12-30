import { skipToken, useQuery } from "@tanstack/react-query";
import { Fragment, useState, type ReactNode } from "react";
import { Checkbox, Form } from "react-aria-components";
import { api, csrf, payload, type Prompt, type Schema } from "../../api/client";
import { Field, Submit } from "../../auth/Fields";
import { Failure } from "../../ui/Feedback";
import { Icon } from "../../ui/Icon";
import { identities, names, type Storage } from "../data";

export type Place = Omit<Schema["NewStorage"], "reader" | "maintenance" | "bypass_denied">;
type Props = { org: string; token: string; before?: ReactNode } & (
  | { place: Place; added: (item: Storage) => void; identity?: never }
  | { storage: string; identity: Schema["StorageIdentity"]; replaced: () => void }
);

function readKey(data: FormData, role: string): Schema["NewStorageCredential"] {
  const read = (field: string) => String(data.get(`${role}.${field}`) ?? "");
  const end = read("expires_at");
  return {
    access_key_id: read("access_key_id"),
    secret_access_key: read("secret_access_key"),
    session_token: read("session_token") || null,
    expires_at: end ? new Date(end).toISOString() : null,
  };
}

export function CredentialForm(props: Props) {
  const [generation, clear] = useState(0);
  const [error, fail] = useState<unknown>();
  const [busy, pending] = useState(false);
  const { data: prompt } = useQuery<Prompt | null>({ queryKey: ["prompt"], queryFn: skipToken });
  const { org, identity, token } = props;
  async function submit(data: FormData) {
    if (busy) return;
    pending(true);
    fail(undefined);
    clear((value) => value + 1);
    const headers = csrf(token);
    const bypass_denied = data.has("bypass_denied");
    try {
      if (identity) {
        await api.POST("/orgs/{org}/storages/{storage}/credentials", {
          params: { path: { org, storage: props.storage } },
          headers,
          body: { identity, key: readKey(data, identity), bypass_denied },
        });
        props.replaced();
      } else {
        const item = await api
          .POST("/orgs/{org}/storages", {
            params: { path: { org } },
            headers,
            body: {
              ...props.place,
              reader: readKey(data, "reader"),
              maintenance: readKey(data, "maintenance"),
              bypass_denied,
            },
          })
          .then(payload);
        props.added(item);
      }
    } catch (reason) {
      fail(reason);
    } finally {
      pending(false);
    }
  }
  return (
    <Form
      autoComplete="off"
      onSubmit={(event) => {
        event.preventDefault();
        void submit(new FormData(event.currentTarget));
      }}
    >
      <p>Reader must only read. Maintenance can write and delete objects. Ark cannot use one key for both.</p>
      {props.before}
      <div className="key-fields">
        {(identity ? [identity] : identities).map((role) => (
          <fieldset key={role} disabled={busy || !!prompt}>
            <legend>{names[role]}</legend>
            <Fragment key={`${generation}-${!!prompt}`}>
              <Field
                name={`${role}.access_key_id`}
                label="Access key ID"
                type="password"
                autoComplete="off"
              />
              <Field
                name={`${role}.secret_access_key`}
                label="Secret access key"
                type="password"
                autoComplete="off"
              />
              <Field
                name={`${role}.session_token`}
                label="Session token (optional)"
                type="password"
                autoComplete="off"
                isRequired={false}
              />
            </Fragment>
            <label className="field">
              <span>End date (optional, local time)</span>
              <input name={`${role}.expires_at`} type="datetime-local" />
            </label>
          </fieldset>
        ))}
      </div>
      <Checkbox isRequired name="bypass_denied" className="consent">
        {({ isInvalid }) => (
          <>
            <span className="check" aria-hidden="true">
              <Icon name="check" />
            </span>
            <span>
              Both policies deny <code>s3:BypassGovernanceRetention</code>. Ark cannot test this.
              {isInvalid && <small>Confirm that both policies deny this.</small>}
            </span>
          </>
        )}
      </Checkbox>
      {error != null && <Failure error={error} hint="Enter the credentials again before saving." />}
      <Submit busy={busy} label={identity ? "Save replacement" : "Register storage"} />
    </Form>
  );
}
