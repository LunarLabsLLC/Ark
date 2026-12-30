import { Activity } from "../activity/Activity";
import { Administration, canAdminister, instanceSection } from "../administration/Administration";
import { Settings } from "../account/Settings";
import "../ui/access.css";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link, Navigate, useLocation, useParams, useSearch } from "@tanstack/react-router";
import { Button } from "react-aria-components";
import { type Account, api, client, type Organization, payload, Problem } from "../api/client";
import { FirstOrganization } from "../auth/Organization";
import { StoragePage } from "../storage/detail/StoragePage";
import { StorageList } from "../storage/list/StorageList";
import { Setup } from "../storage/setup/Setup";
import "../storage/storage.css";
import { Failure, missing, Waiting } from "../ui/Feedback";
import { Foreign } from "../ui/Foreign";
import { Icon } from "../ui/Icon";
import { Stage } from "../ui/Stage";
import { AccountMenu } from "./AccountMenu";
import { MobileNav, Navigation, Palette, Switcher } from "./Navigation";
import { accountPath, instancePath, pages } from "./pages";
import "./shell.css";

async function memberships(signal: AbortSignal) {
  const items: Organization[] = [];
  let cursor: string | undefined;
  do {
    try {
      const data = await api
        .GET("/orgs", { params: { query: { limit: 200, cursor } }, signal })
        .then(payload);
      items.push(...data.data);
      cursor = data.next_cursor ?? undefined;
    } catch (error) {
      if (!items.length || (error instanceof Problem && [401, 403].includes(error.status))) throw error;
      return { items, partial: error };
    }
  } while (cursor);
  return { items };
}

type Props = { account: Account; leave: () => Promise<void>; sessionError: Error | null; home: () => void };

export default function Workspace({ account, leave, sessionError, home }: Props) {
  const path = useLocation({ select: (location) => location.pathname });
  const { section } = useSearch({ strict: false });
  const { org: id, storage } = useParams({ strict: false });
  const orgs = useQuery({
    queryKey: ["orgs", account.id, path],
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) => memberships(signal),
  });
  const refresh = () => {
    void client.invalidateQueries({ queryKey: ["me"] });
    void orgs.refetch();
    void client.invalidateQueries({ queryKey: ["access"] });
    if (id) void client.invalidateQueries({ queryKey: ["storages", id] });
  };
  const accountMenu = <AccountMenu account={account} leave={leave} />;
  if (orgs.isPending || (orgs.isPlaceholderData && id && !orgs.data.items.some((item) => item.id === id)))
    return (
      <Stage tools={accountMenu}>
        <Waiting retry={refresh} />
      </Stage>
    );
  if (orgs.isError && (!orgs.data || (orgs.error instanceof Problem && orgs.error.status === 403))) {
    return (
      <Stage tools={accountMenu}>
        <title>Organizations · Ark</title>
        <Failure error={orgs.error} retry={refresh} />
      </Stage>
    );
  }
  const { items, partial } = orgs.data ?? { items: [] };
  const org = id ? items.find((item) => item.id === id) : items[0];
  const allowed = pages.filter((p) => {
    if (p.name === "settings") return true;
    if (p.name === "administration") return account.instance_admin || canAdminister(org);
    if (p.name === "activity") return org?.permissions.includes("audit:read");
    if (p.name === "storage") return org?.permissions.includes("backup:read");
    return !!org;
  });
  const instance = path === instancePath;
  const current = allowed.find((p) => {
    if (path === accountPath) return p.name === "settings";
    if (instance) return account.instance_admin && p.name === "administration";
    return storage ? p.name === "storage" : p.path.replace("$org", id) === path;
  });
  if (["/", "/sign-in", "/setup"].includes(path)) {
    if (!org) return <FirstOrganization account={account} leave={leave} />;
    return <Navigate to="/o/$org/overview" params={{ org: org.id }} replace />;
  }
  if (!current || (id && !org) || (storage === "new" && !org?.permissions.includes("repository:manage")))
    return (
      <Stage tools={accountMenu}>
        <title>Page not found · Ark</title>
        {partial ? (
          <Failure error={partial} partial="Only some organizations loaded." retry={refresh} />
        ) : (
          <>
            <h1>Page not found</h1>
            <p>{missing}</p>
            <Button className="secondary" onPress={home}>
              Go back
            </Button>
          </>
        )}
      </Stage>
    );
  if (org && storage === "new") return <Setup key={org.id} org={org} account={account} />;
  const instanceArea =
    instance || (current.name === "administration" && (!canAdminister(org) || instanceSection(section)));
  const nav = { pages: allowed, current, org };
  const switcher = org && <Switcher items={items} org={org} />;
  const error =
    sessionError ??
    (orgs.error instanceof Problem && orgs.error.status === 401 ? null : orgs.error) ??
    partial;
  return (
    <div className="workspace">
      <title>{`${current.title} · Ark`}</title>
      <Button className="skip" onPress={() => document.querySelector("main")?.focus()}>
        Skip to content
      </Button>
      <aside>
        <div className="sidebar">
          <div className="scope">
            <span className="mark" role="img" aria-label="Ark" />
            {switcher}
          </div>
          <Navigation {...nav} />
        </div>
      </aside>
      <div className="area">
        <header>
          <MobileNav {...nav} />
          <div className="small-scope">{switcher}</div>
          <div className="breadcrumb">
            <span>
              {instanceArea ? "Instance" : current.name === "settings" ? "Account" : "Organization"}
            </span>
            <span aria-hidden="true">/</span>
            {current.title}
          </div>
          <Palette {...nav} />
          {accountMenu}
        </header>
        <main tabIndex={-1}>
          {error ? (
            <Failure
              error={error}
              partial={
                partial ? "Only some organizations loaded." : "Refresh failed. Showing the last response."
              }
              retry={refresh}
            />
          ) : null}
          <div className="page-title">
            {storage && org ? (
              <Link to="/o/$org/storages" params={{ org: org.id }}>
                Storage
              </Link>
            ) : (
              <h1 tabIndex={-1}>{current.title}</h1>
            )}
            <Button className="quiet" aria-label="Refresh" onPress={refresh} isPending={orgs.isFetching}>
              {orgs.isFetching ? <span className="spinner" /> : <Icon name="refresh" />}
            </Button>
          </div>
          {current.name === "storage" && storage && org ? (
            <StoragePage key={path} org={org} id={storage} account={account} />
          ) : (current.name === "overview" || current.name === "storage") && org ? (
            <StorageList key={path} org={org} overview={current.name === "overview"} />
          ) : current.name === "activity" && org ? (
            <Activity key={path} org={org} />
          ) : current.name === "settings" ? (
            <Settings key={org?.id} org={org} account={account} />
          ) : current.name === "administration" ? (
            <Administration key={path} account={account} org={instance ? undefined : org} />
          ) : null}
          {org && !storage && current.name !== "administration" && current.name !== "settings" && (
            <dl>
              <div>
                <dt>Organization</dt>
                <dd>
                  <Foreign value={org.name} />
                </dd>
              </div>
              <div>
                <dt>Your role</dt>
                <dd>
                  <Foreign value={org.role.name} />
                </dd>
              </div>
            </dl>
          )}
        </main>
      </div>
    </div>
  );
}
