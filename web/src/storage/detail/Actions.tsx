import { useMutation } from "@tanstack/react-query";
import { Button, Dialog, DialogTrigger, Form, Heading, Modal, ModalOverlay } from "react-aria-components";
import { api, client, csrf, requiresSignIn, type Schema } from "../../api/client";
import { Field, Submit } from "../../auth/Fields";
import { FormFields, useEntries } from "../../auth/resume";
import { Failure } from "../../ui/Feedback";
import { Foreign } from "../../ui/Foreign";
import { type Access, type Storage, storageKey } from "../data";
import { Address } from "../setup/Where";

export function Actions({ access, item }: { access: Access; item: Storage }) {
  const { path, token } = access;
  const [restored, reset] = useEntries("storage");
  const options = { params: { path }, headers: csrf(token) };
  const update = useMutation({
    networkMode: "always",
    mutationFn: async (body: Schema["StorageChange"] | null) => {
      if (!body) return void (await api.DELETE("/orgs/{org}/storages/{storage}", options));
      return (await api.PATCH("/orgs/{org}/storages/{storage}", { ...options, body })).data;
    },
    onSuccess: async (data) => {
      if (data) client.setQueryData(storageKey(path), data);
      await client.invalidateQueries({ queryKey: storageKey(path) });
    },
  });
  return (
    <>
      {(["Change", "Remove"] as const).map((action) => (
        <DialogTrigger
          key={action}
          defaultOpen={action === "Change" && !!restored && item.state !== "testing"}
          onOpenChange={(open) => {
            update.reset();
            if (!open) reset(undefined);
          }}
        >
          <Button
            className={action === "Remove" ? "quiet danger" : "secondary"}
            isDisabled={action === "Change" && item.state === "testing"}
          >
            {action}
          </Button>
          <ModalOverlay isDismissable={!update.isPending} isKeyboardDismissDisabled={update.isPending}>
            <Modal>
              <Dialog>
                {({ close }) => (
                  <>
                    <Heading slot="title">
                      {action} <Foreign value={item.name} />
                    </Heading>
                    <Form
                      data-resume="storage"
                      onSubmit={(event) => {
                        event.preventDefault();
                        const data = new FormData(event.currentTarget);
                        const body: Schema["StorageChange"] = {};
                        if (data.get("name") !== item.name) body.name = String(data.get("name")).trim();
                        if (data.has("address") && data.get("address") !== item.address)
                          body.address = String(data.get("address")).trim();
                        if (action === "Change" && !Object.keys(body).length) return close();
                        update.mutate(action === "Change" ? body : null, { onSuccess: close });
                      }}
                    >
                      {action === "Change" ? (
                        <FormFields value={restored ?? {}}>
                          <Field name="name" label="Name" defaultValue={item.name} maxLength={100} />
                          {item.state !== "stopped" && (
                            <Address value={item.address} help="Changing the address requires a new test." />
                          )}
                          <p>To use another bucket or prefix, add a new storage.</p>
                        </FormFields>
                      ) : (
                        <p>
                          Ark stops using this storage. Its record stays, and the bucket stays recorded for
                          this organization. Ark deletes nothing in the bucket. You cannot undo removal.
                        </p>
                      )}
                      {update.error && !requiresSignIn(update.error) && <Failure error={update.error} />}
                      <div className="storage-row end">
                        <Button className="secondary" onPress={close} isDisabled={update.isPending}>
                          Cancel
                        </Button>
                        <Submit
                          label={action === "Change" ? "Save changes" : "Remove storage"}
                          busy={update.isPending}
                          danger={action === "Remove"}
                        />
                      </div>
                    </Form>
                  </>
                )}
              </Dialog>
            </Modal>
          </ModalOverlay>
        </DialogTrigger>
      ))}
    </>
  );
}
