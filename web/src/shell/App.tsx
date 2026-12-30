import { skipToken, useQuery } from "@tanstack/react-query";
import { useLocation, useNavigate } from "@tanstack/react-router";
import { lazy, Suspense } from "react";
import { Button, Dialog, Modal, ModalOverlay } from "react-aria-components";
import { api, client, csrf, payload, Problem, type Prompt, session } from "../api/client";
import { SignIn } from "../auth/SignIn";
import { Failure, Waiting } from "../ui/Feedback";
import { Stage } from "../ui/Stage";

const Workspace = lazy(() => import("./Workspace"));

export function App() {
  const navigate = useNavigate();
  const path = useLocation({ select: (location) => location.pathname });
  const { data: prompt } = useQuery<Prompt | null>({ queryKey: ["prompt"], queryFn: skipToken });
  const me = useQuery({ queryKey: ["me"], queryFn: ({ signal }) => session(signal), enabled: !prompt });
  const account = me.data;
  const providerReturn = location.pathname === "/sign-in";

  async function leave() {
    if (account) {
      try {
        await api.POST("/auth/sign-out", { headers: csrf(account.csrf_token) });
      } catch (error) {
        if (!(error instanceof Problem && error.status === 401)) throw error;
      }
    }
    client.clear();
    window.location.replace("/#/sign-in");
    window.location.reload();
  }

  async function complete(id: string) {
    await client.cancelQueries();
    if (providerReturn || (account && account.id !== id)) {
      client.clear();
      window.history.replaceState(null, "", "/");
      window.location.reload();
      return;
    }
    const current = await api.GET("/me").then(payload);
    if (current.id !== id) {
      window.location.reload();
      return;
    }
    client.setQueryData(["me"], current);
    client.setQueryData(["prompt"], null);
    void client.invalidateQueries({ queryKey: ["storages"] });
    await client.invalidateQueries({ queryKey: ["orgs"] });
  }

  if (me.isPending)
    return (
      <Stage>
        <Waiting retry={me.refetch} />
      </Stage>
    );
  if (me.isError && !prompt && (!account || (me.error instanceof Problem && me.error.status === 403))) {
    return (
      <Stage>
        <title>Account · Ark</title>
        <Failure error={me.error} retry={me.refetch} />
      </Stage>
    );
  }
  if (!account || providerReturn)
    return (
      <Stage>
        <SignIn setup={path === "/setup"} complete={complete} />
        {account && <a href="/">Return to Ark</a>}
      </Stage>
    );
  const dismiss = () => {
    if (prompt === "recent") client.setQueryData(["prompt"], null);
  };
  return (
    <>
      <Suspense fallback={<Stage />}>
        <Workspace
          key={account.id}
          account={account}
          leave={leave}
          sessionError={prompt ? null : me.error}
          home={() => navigate({ to: "/", replace: true })}
        />
      </Suspense>
      {prompt && (
        <ModalOverlay
          isOpen
          isDismissable={prompt === "recent"}
          isKeyboardDismissDisabled={prompt === "expired"}
          onOpenChange={dismiss}
        >
          <Modal>
            <Dialog aria-label="Sign in again">
              <SignIn prompt={prompt} email={account.email} complete={complete} />
              {prompt === "recent" && (
                <Button className="quiet" onPress={dismiss}>
                  Cancel
                </Button>
              )}
            </Dialog>
          </Modal>
        </ModalOverlay>
      )}
    </>
  );
}
