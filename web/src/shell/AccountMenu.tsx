import { useNavigate } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { Button, Dialog, DialogTrigger, Popover } from "react-aria-components";
import type { Account } from "../api/client";
import { changeDensity, changeTheme } from "../ui/Appearance";
import { Failure } from "../ui/Feedback";
import { Foreign } from "../ui/Foreign";
import { Icon } from "../ui/Icon";
import { accountPath } from "./pages";

export function AccountMenu({
  account,
  leave,
  org,
}: {
  account: Account;
  org?: string;
  leave: () => Promise<void>;
}) {
  const navigate = useNavigate();
  const signOut = useMutation({ mutationFn: leave, networkMode: "always" });
  return (
    <DialogTrigger>
      <Button className="quiet" aria-label="Account">
        <span className="avatar">
          <Icon name="user" />
        </span>
      </Button>
      <Popover placement="bottom end">
        <Dialog aria-label="Account">
          {({ close }) => (
            <>
              <div className="identity">
                <strong>
                  <Foreign value={account.name} />
                </strong>
                <span>
                  <Foreign value={account.email} />
                </span>
              </div>
              <Button
                className="option"
                onPress={() => {
                  close();
                  void navigate({ to: accountPath, search: { org } });
                }}
              >
                <Icon name="settings" />
                Account settings
              </Button>
              <Button
                className="option"
                onPress={() => {
                  changeTheme();
                  close();
                }}
              >
                <Icon name="theme" />
                Switch theme
              </Button>
              <Button
                className="option density"
                onPress={() => {
                  changeDensity();
                  close();
                }}
              >
                {document.documentElement.dataset.density === "compact"
                  ? "Use standard spacing"
                  : "Use compact spacing"}
              </Button>
              <Button className="option" isPending={signOut.isPending} onPress={() => signOut.mutate()}>
                {signOut.isPending ? <span className="spinner" /> : <Icon name="signOut" />}Sign out
              </Button>
              {signOut.isError && <Failure error={signOut.error} />}
            </>
          )}
        </Dialog>
      </Popover>
    </DialogTrigger>
  );
}
