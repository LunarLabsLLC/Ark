import { skipToken, useQuery } from "@tanstack/react-query";
import { Navigate, useLocation, useNavigate } from "@tanstack/react-router";
import { lazy, Suspense, useLayoutEffect, useState } from "react";
import { Button, Dialog, Modal, ModalOverlay } from "react-aria-components";
import { api, client, csrf, payload, Problem, type Prompt, session } from "../api/client";
import { Invitation } from "../auth/Invitation";
import { SignIn } from "../auth/SignIn";
import { ReturnDraft, takeReturn } from "../auth/resume";
import { Failure, Waiting } from "../ui/Feedback";
import { Stage } from "../ui/Stage";

const Workspace = lazy(() => import("./Workspace"));

export function App() {
  const [invitation, clearInvitation] = useState(() =>
    location.pathname === "/invite" ? location.hash.slice(1) : null,
  );
  useLayoutEffect(() => {
    if (invitation === null) return;
    history.replaceState(null, "", "/invite");
    const clear = () => clearInvitation("");
    const reopen = () => location.reload();
    window.addEventListener("pagehide", clear);
    window.addEventListener("hashchange", reopen);
    return () => {
      window.removeEventListener("pagehide", clear);
      window.removeEventListener("hashchange", reopen);
    };
  }, [invitation]);
  const navigate = useNavigate();
  const path = useLocation({ select: (location) => location.pathname });
  const { data: prompt } = useQuery<Prompt | null>({ queryKey: ["prompt"], queryFn: skipToken });
  const me = useQuery({ queryKey: ["me"], queryFn: ({ signal }) => session(signal), enabled: !prompt });
  const account = me.data;
  const providerReturn = location.pathname === "/sign-in";
  const [draft, discard] = useState(takeReturn);
  const [returning, setReturning] = useState(!!draft);
  const resume = account && draft && (draft.user ?? account.id) === account.id ? draft : undefined;
  useLayoutEffect(() => {
    if (!draft || !account) return;
    if (path === draft.path) setReturning(false);
    if (!resume || (path !== draft.path && (!returning || path !== "/"))) discard(undefined);
  }, [draft, resume, path, returning, account]);

  async function leave() {
    if (account) {
      try {
        await api.POST("/auth/sign-out", { headers: csrf(account.csrf_token) });
      } catch (error) {
        if (!(error instanceof Problem && error.status === 401)) throw error;
      }
    }
    client.clear();
    window.history.replaceState(null, "", "/#/sign-in");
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
    void client.invalidateQueries({ queryKey: ["access"] });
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
  if ((!account && invitation === null) || providerReturn)
    return (
      <Stage>
        <SignIn setup={path === "/setup"} complete={complete} />
        {account && <a href="/">Return to Ark</a>}
      </Stage>
    );
  if (returning && resume && path === "/" && resume.path !== "/")
    return (
      <Navigate to={resume.path} search={{ org: resume.org, removed: resume.removed || undefined }} replace />
    );
  const dismiss = () => {
    if (prompt === "recent") client.setQueryData(["prompt"], null);
  };
  return (
    <>
      {invitation !== null ? (
        <Stage>
          <Invitation token={invitation} account={account} complete={complete} leave={leave} />
        </Stage>
      ) : (
        account && (
          <ReturnDraft value={resume?.path === path ? resume : undefined}>
            <Suspense fallback={<Stage />}>
              <Workspace
                key={account.id}
                account={account}
                leave={leave}
                sessionError={prompt ? null : me.error}
                home={() => navigate({ to: "/", replace: true })}
              />
            </Suspense>
          </ReturnDraft>
        )
      )}
      {prompt && account && (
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
