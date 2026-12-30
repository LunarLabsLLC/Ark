import { api, payload, type Schema } from "../../api/client";
import { Field } from "../../auth/Fields";
import { Status } from "../../storage/Status";
import { Change, read } from "../../ui/Change";
import { Copy } from "../../ui/Feedback";
import { Foreign } from "../../ui/Foreign";
import { RecordView, Row, useRecord } from "../../ui/Records";

function Editor({ item }: { item?: Schema["SignInProvider"] }) {
  return (
    <Change
      target={item?.id}
      label={item ? "Edit provider" : "Add provider"}
      primary={!item}
      submit={item ? "Save changes" : "Add provider"}
      save={async (form, headers) => {
        const name = read(form, "name").trim();
        const client_id = read(form, "client_id");
        const client_secret = read(form, "client_secret");
        if (!item)
          return api.POST("/admin/sign-in-providers", {
            headers,
            body: { name, client_id, client_secret, issuer: read(form, "issuer").trim() },
          });
        const body: Schema["ProviderChange"] = {};
        if (name !== item.name) body.name = name;
        if (client_id !== item.client_id) body.client_id = client_id;
        if (client_secret) body.client_secret = client_secret;
        if (Object.keys(body).length)
          return api.PATCH("/admin/sign-in-providers/{provider}", {
            params: { path: { provider: item.id } },
            headers,
            body,
          });
      }}
    >
      <Field name="name" label="Provider name" maxLength={100} defaultValue={item?.name} autoFocus />
      {item ? (
        <p>
          <Foreign value={item.issuer} />
        </p>
      ) : (
        <Field
          name="issuer"
          type="url"
          label="Issuer URL"
          help="Use the HTTPS address without a query or credentials."
        />
      )}
      <Field name="client_id" label="Client ID" maxLength={255} defaultValue={item?.client_id} />
      <Field
        name="client_secret"
        type="password"
        label={item ? "New client secret (optional)" : "Client secret"}
        maxLength={1024}
        isRequired={!item}
        autoComplete="off"
      />
      <p>
        {item
          ? "Leave the secret blank to keep it. Changing the client ID or secret ends other sessions that started here."
          : "The provider starts disabled. Register its redirect address before enabling sign-in."}
      </p>
    </Change>
  );
}

export function Providers() {
  const providers = useRecord(["providers"], (signal) =>
    api.GET("/admin/sign-in-providers", { signal }).then(payload),
  );
  return (
    <>
      <div className="storage-row list-tools">
        <h2>Sign-in providers</h2>
        <Editor />
      </div>
      <RecordView query={providers}>
        {({ data }) =>
          data.length ? (
            data.map((item) => {
              const params = { path: { provider: item.id } };
              return (
                <Row
                  key={item.id}
                  name={item.name}
                  detail={
                    <>
                      <Status mark={item.enabled ? "normal" : "caution"}>
                        {item.enabled ? "Enabled" : "Disabled"}
                      </Status>{" "}
                      · {item.account_count} connected
                      {item.registration === "invitation" && <div>Registration by invitation only</div>}
                      <div>
                        <Foreign value={item.issuer} />
                      </div>
                      <div className="request">
                        Redirect{" "}
                        <code>
                          <Foreign value={item.redirect_url} />
                        </code>
                        <Copy label="redirect URL" value={item.redirect_url} />
                      </div>
                    </>
                  }
                >
                  <Editor item={item} />
                  <Change
                    label="Test connection"
                    done="Ark connected to the provider."
                    title={
                      <>
                        Test <Foreign value={item.name} />?
                      </>
                    }
                    save={(_, headers) =>
                      api.POST("/admin/sign-in-providers/{provider}/test", { params, headers })
                    }
                  >
                    <p>
                      Ark will connect to <Foreign value={item.issuer} />.
                    </p>
                  </Change>
                  <Change
                    label={item.enabled ? "Disable provider" : "Enable provider"}
                    danger={item.enabled}
                    save={(_, headers) =>
                      api.PATCH("/admin/sign-in-providers/{provider}", {
                        params,
                        headers,
                        body: { enabled: !item.enabled },
                      })
                    }
                  >
                    <p>
                      <Foreign value={item.name} /> ·{" "}
                      {item.enabled
                        ? "All sessions that started here will end."
                        : "People can use this provider to sign in."}
                    </p>
                  </Change>
                  <Change
                    label="Remove provider"
                    danger
                    title={
                      <>
                        Remove <Foreign value={item.name} />?
                      </>
                    }
                    save={(_, headers) =>
                      api.DELETE("/admin/sign-in-providers/{provider}", { params, headers })
                    }
                  >
                    <p>
                      All sessions that started here will end. Everyone using this provider needs another way
                      to sign in.
                    </p>
                  </Change>
                </Row>
              );
            })
          ) : (
            <p>No sign-in providers.</p>
          )
        }
      </RecordView>
    </>
  );
}
