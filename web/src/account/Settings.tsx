import { useSearch } from "@tanstack/react-router";
import { type Account, api, type Organization, payload, Problem, type Schema } from "../api/client";
import { usePages } from "../api/data";
import { Keys } from "../access/Keys";
import { Field } from "../auth/Fields";
import { createPasskey, supportsPasskeys } from "../auth/passkey";
import { leaveForProvider } from "../auth/SignIn";
import { Results, Status, Time } from "../storage/Status";
import { Change, endsSessions, read, reveal } from "../ui/Change";
import { Failure } from "../ui/Feedback";
import { Foreign } from "../ui/Foreign";
import { RecordView, Row, useRecord } from "../ui/Records";

const lostCodes = "If you lose the codes, replace them here.";
const saveCodes = "Save any recovery codes that follow.";

export function Settings({
  account,
  org,
  requiresTwoStep,
}: {
  account: Account;
  org?: Organization;
  requiresTwoStep: boolean;
}) {
  const methods = useRecord(["methods"], (signal) =>
    api.GET("/me/sign-in-methods", { signal }).then(payload),
  );
  const { returned } = useSearch({ strict: false });
  const attempt = useRecord(
    ["attempt"],
    (signal) => api.GET("/auth/attempt", { signal }).then(payload),
    !!returned,
  );
  return (
    <div className="settings">
      <section className="block">
        <h2>Account</h2>
        <Row name={account.name} detail={<Foreign value={account.email} />}>
          <Change
            label="Edit name"
            submit="Save name"
            save={(form, headers) => api.PATCH("/me", { headers, body: { name: read(form, "name").trim() } })}
          >
            <Field name="name" label="Name" defaultValue={account.name} maxLength={100} autoComplete="name" />
          </Change>
        </Row>
      </section>
      <section className="block">
        <h2 id="security" tabIndex={-1}>
          Sign-in methods
        </h2>
        {attempt.data?.step === "refused" && (
          <Failure error={new Problem(403, attempt.data.reason ?? "provider_failed")} />
        )}
        <RecordView query={methods}>
          {(data) => <Methods methods={data} requiresTwoStep={requiresTwoStep} />}
        </RecordView>
      </section>
      <Sessions />
      <section className="block">
        <h2>Personal API keys</h2>
        {org?.two_step_required && !org.permissions.length ? (
          <p>
            Add a second step to use your keys in <Foreign value={org.name} />.
          </p>
        ) : org ? (
          <Keys org={org} user={account.id} />
        ) : (
          <p>Join an organization to use API keys.</p>
        )}
      </section>
    </div>
  );
}

function Methods({ methods, requiresTwoStep }: { methods: Schema["SignInMethods"]; requiresTwoStep: boolean }) {
  const {
    password_changed_at: password,
    authenticator_app: app,
    passkeys,
    providers,
    recovery_codes_left: left,
  } = methods;
  const second = !!app || !!passkeys.length;
  const warning = requiresTwoStep && passkeys.length + Number(!!app) === 1 && (
    <Status mark="caution">
      This is your last second step. You and your personal API keys will lose access to organizations that
      require two-step sign-in until you add another.
    </Status>
  );
  const supported =
    supportsPasskeys() && typeof PublicKeyCredential.parseCreationOptionsFromJSON === "function";
  return (
    <>
      {!second && <p>No second step. Add a passkey or an authenticator app.</p>}
      <Row
        name="Password"
        detail={
          password ? (
            <>
              Changed <Time at={password} />
            </>
          ) : (
            "No password set"
          )
        }
      >
        <Change
          label={password ? "Change password" : "Set password"}
          submit="Save password"
          save={(form, headers) =>
            api.PUT("/me/password", {
              headers,
              body: { current_password: read(form, "current"), new_password: read(form, "next") },
            })
          }
        >
          {password && (
            <Field
              name="current"
              label="Current password"
              type="password"
              autoComplete="current-password"
              autoFocus
            />
          )}
          <Field
            name="next"
            label="New password"
            type="password"
            autoComplete="new-password"
            minLength={12}
            help="At least 12 characters, up to 256 bytes."
          />
          <p>{endsSessions}</p>
        </Change>
      </Row>
      <Row
        name="Passkeys"
        detail={
          !methods.passkeys_available
            ? "Passkeys are unavailable at this address."
            : !supported
              ? "This browser cannot create passkeys."
              : !passkeys.length
                ? "No passkeys yet"
                : undefined
        }
      >
        {methods.passkeys_available && supported && (
          <Change
            label="Add passkey"
            submit="Continue"
            delivery={lostCodes}
            save={(form, headers, signal) =>
              createPasskey(read(form, "name").trim(), headers, signal).then(reveal)
            }
          >
            <Field label="Passkey name" name="name" maxLength={100} autoFocus />
            <p>
              {endsSessions} {saveCodes}
            </p>
          </Change>
        )}
      </Row>
      {passkeys.map((key) => {
        const params = { path: { passkey: key.id } };
        return (
          <Row
            key={key.id}
            name={key.name}
            detail={
              key.last_used_at ? (
                <>
                  Last used <Time at={key.last_used_at} />
                </>
              ) : (
                <>
                  Added <Time at={key.created_at} /> · Never used
                </>
              )
            }
          >
            <Change
              target={key.id}
              label="Rename"
              title={
                <>
                  Rename <Foreign value={key.name} />
                </>
              }
              submit="Save name"
              save={(form, headers) =>
                api.PATCH("/me/passkeys/{passkey}", {
                  params,
                  headers,
                  body: { name: read(form, "name").trim() },
                })
              }
            >
              <Field label="Passkey name" name="name" defaultValue={key.name} maxLength={100} />
            </Change>
            <Change
              danger
              label="Remove passkey"
              title={
                <>
                  Remove <Foreign value={key.name} />?
                </>
              }
              save={(_, headers) => api.DELETE("/me/passkeys/{passkey}", { params, headers })}
            >
              <p>You won’t be able to sign in with this passkey. {endsSessions}</p>
              {warning}
            </Change>
          </Row>
        );
      })}
      <Row
        name="Authenticator app"
        detail={
          app ? (
            <>
              Added <Time at={app.added_at} />
            </>
          ) : (
            "No app connected"
          )
        }
      >
        <Change
          label={app ? "Replace app" : "Set up app"}
          submit="Show setup code"
          delivery={`If lost, restart setup. ${lostCodes}`}
          save={(_, headers) => api.POST("/me/authenticator-app", { headers }).then(reveal)}
        >
          <p>
            Confirm with a code from your new app. {app && "Your previous app will stop working. "}
            {endsSessions} {saveCodes}
          </p>
        </Change>
        {app && (
          <Change
            label="Remove app"
            danger
            save={(_, headers) => api.DELETE("/me/authenticator-app", { headers })}
          >
            <p>Codes from this app will stop working. {endsSessions}</p>
            {warning}
          </Change>
        )}
      </Row>
      <Row
        name="Recovery codes"
        detail={
          second ? (
            <Status mark={left ? "normal" : "caution"}>{left} of 10 left</Status>
          ) : (
            "Available after you add a second step"
          )
        }
      >
        {second && (
          <Change
            label="Replace codes"
            danger
            delivery={lostCodes}
            save={(_, headers) => api.POST("/me/recovery-codes", { headers }).then(reveal)}
          >
            <p>All previous recovery codes will stop working. {endsSessions}</p>
          </Change>
        )}
      </Row>
      {providers.map((provider) => {
        const params = { path: { provider: provider.id } };
        return (
          <Row
            key={provider.id}
            name={provider.name}
            detail={provider.email ? <Foreign value={provider.email} /> : "Not connected"}
          >
            {!provider.enabled && <Status mark="caution">Disabled</Status>}
            {provider.connected_at ? (
              <Change
                label="Disconnect"
                danger
                title={
                  <>
                    Disconnect <Foreign value={provider.name} />?
                  </>
                }
                save={(_, headers) => api.DELETE("/me/providers/{provider}", { headers, params })}
              >
                <p>You won’t be able to sign in through this provider. {endsSessions}</p>
              </Change>
            ) : (
              provider.enabled && (
                <Change
                  label="Connect"
                  title={
                    <>
                      Connect <Foreign value={provider.name} />?
                    </>
                  }
                  save={async (_, headers) => {
                    const { address } = await api
                      .POST("/me/providers/{provider}/connect", { headers, params })
                      .then(payload);
                    leaveForProvider(address);
                    return undefined;
                  }}
                >
                  <p>Continue to the provider to confirm your identity.</p>
                </Change>
              )
            )}
          </Row>
        );
      })}
    </>
  );
}

function Browser({ name }: { name: string }) {
  const characters = [...name];
  if (characters.length <= 48)
    return (
      <div>
        <Foreign value={name} />
      </div>
    );
  return (
    <details>
      <summary>
        <Foreign value={`${characters.slice(0, 16).join("")}…${characters.slice(-31).join("")}`} />
      </summary>
      <Foreign value={name} />
    </details>
  );
}

function Sessions() {
  const sessions = usePages(["access", "sessions"], (query, signal) =>
    api.GET("/me/sessions", { params: { query }, signal }),
  );
  return (
    <section className="block">
      <h2>Sessions</h2>
      <Results query={sessions} empty={<p>No active sessions.</p>}>
        {(rows) => (
          <>
            {rows.map((session) => (
              <Row
                key={session.id}
                name={session.current ? "This session" : "Other session"}
                detail={
                  <>
                    <Foreign value={session.ip ?? "Unknown address"} /> · Last active{" "}
                    <Time at={session.last_seen_at} />
                    <Browser name={session.browser ?? "Unknown browser"} />
                  </>
                }
              >
                {!session.current && (
                  <Change
                    label="End session"
                    danger
                    save={(_, headers) =>
                      api.DELETE("/me/sessions/{session}", {
                        headers,
                        params: { path: { session: session.id } },
                      })
                    }
                  >
                    <p>
                      Sign out the session at <Foreign value={session.ip ?? "Unknown address"} /> started{" "}
                      <Time at={session.created_at} />?
                    </p>
                  </Change>
                )}
              </Row>
            ))}
            {rows.some((session) => !session.current) || sessions.hasNextPage ? (
              <Change
                label="Sign out everywhere else"
                danger
                save={(_, headers) => api.DELETE("/me/sessions", { headers })}
              >
                <p>{endsSessions} You’ll stay signed in here.</p>
              </Change>
            ) : (
              <p>No other sessions.</p>
            )}
          </>
        )}
      </Results>
    </section>
  );
}
