import { usePages } from "../../api/data";
import { useContext, useRef, useState } from "react";
import { Button } from "react-aria-components";
import { api, client, type Schema } from "../../api/client";
import { ReturnDraft, usePageState } from "../../auth/resume";
import { Foreign } from "../../ui/Foreign";
import { type Access, type Credential, identities, names, type Storage, storageKey } from "../data";
import { KeyState, Results, Time } from "../Status";
import { CredentialForm } from "./CredentialForm";

export function useKeys(path: Access["path"], item: Storage, allowed: boolean) {
  return usePages(
    ["storages", path.org, path.storage, "keys", item.last_test?.id, item.state],
    (query, signal) =>
      api.GET("/orgs/{org}/storages/{storage}/credentials", { params: { path, query }, signal }),
    undefined,
    allowed,
  );
}

function RecordRow({ item }: { item: Credential }) {
  return (
    <div className="key-record">
      <KeyState item={item} />
      <span>
        Stored <Time at={item.created_at} seconds /> by <Foreign value={item.created_by} />
      </span>
      <span>
        {item.tested_at ? (
          <>
            Tested <Time at={item.tested_at} seconds />
          </>
        ) : (
          "No test recorded"
        )}
      </span>
      <span>
        {item.expires_at ? (
          <>
            Ends <Time at={item.expires_at} />
          </>
        ) : (
          "No end date"
        )}
      </span>
    </div>
  );
}

function focus(element: HTMLElement | null) {
  element?.focus();
}

export function Keys({
  access,
  item,
  query,
  ready,
}: {
  access: Access;
  item: Storage;
  query: ReturnType<typeof useKeys>;
  ready: () => void;
}) {
  const resumed = useContext(ReturnDraft)?.selected;
  const [editing, edit] = useState<Schema["StorageIdentity"] | undefined>(
    identities.find((id) => id === resumed),
  );
  usePageState({ selected: editing });
  const cancelled = useRef<Schema["StorageIdentity"]>(undefined);
  const allowed = !["testing", "stopped", "removed"].includes(item.state);
  if (allowed && editing)
    return (
      <section className="block replace">
        <div className="storage-row">
          <h2 tabIndex={-1} ref={focus}>
            Replace {editing}
          </h2>
          <Button
            className="secondary"
            onPress={() => {
              cancelled.current = editing;
              edit(undefined);
            }}
          >
            Cancel
          </Button>
        </div>
        <p>
          Save the new key, then test both credentials. Ark switches keys only when the test passes. Any
          current key stays in force until then.
        </p>
        <CredentialForm
          {...access.path}
          token={access.token}
          identity={editing}
          replaced={() => {
            void client.invalidateQueries({ queryKey: storageKey(access.path) });
            edit(undefined);
            ready();
          }}
        />
      </section>
    );
  return (
    <Results query={query} empty={<p>No credentials recorded.</p>}>
      {(rows) => (
        <>
          {identities.map((role) => (
            <section key={role} className="block">
              <div className="storage-row">
                <h2>{names[role]}</h2>
                {allowed && (
                  <Button
                    className="secondary push"
                    onPress={() => edit(role)}
                    ref={(button) => {
                      if (!button || cancelled.current !== role) return;
                      cancelled.current = undefined;
                      button.focus();
                    }}
                  >
                    Replace {role}
                  </Button>
                )}
              </div>
              {rows
                .filter((key) => key.identity === role)
                .map((key) => (
                  <RecordRow key={key.id} item={key} />
                ))}
            </section>
          ))}
        </>
      )}
    </Results>
  );
}
