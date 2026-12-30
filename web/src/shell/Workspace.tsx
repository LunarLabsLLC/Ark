import { Activity } from "../activity/Activity";
import { Administration } from "../administration/Administration";
import { Settings } from "../account/Settings";
import "../ui/access.css";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link, Navigate, useLocation, useParams } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { Button } from "react-aria-components";
import { type Account, api, client, type Organization, payload, Problem } from "../api/client";
import { FirstOrganization } from "../auth/Organization";
import { StoragePage } from "../storage/detail/StoragePage";
import { StorageList } from "../storage/list/StorageList";
import { Setup } from "../storage/setup/Setup";
import "../storage/storage.css";
import { Failure, missing, refusalReason, SecurityLink, Waiting } from "../ui/Feedback";
import { Foreign, pageTitle } from "../ui/Foreign";
import { Icon } from "../ui/Icon";
import { Stage } from "../ui/Stage";
import { AccountMenu } from "./AccountMenu";
import { MobileNav, Navigation, Palette, Switcher } from "./Navigation";
import { accountPath, instance, legacyPath, pages, settings } from "./pages";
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
  const { pathname: path, search } = useLocation();
  const { org: id, storage: storageId } = useParams({ strict: false });
  const [lastOrg, remember] = useState<string>();
  useEffect(() => {
    if (id) remember(id);
  }, [id]);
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
  const accountPage = path === accountPath;
  const scope = id ?? (accountPage ? search.org : lastOrg);
  const accountMenu = <AccountMenu account={account} org={scope} leave={leave} />;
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
  const org = items.find((item) => item.id === scope) ?? (id ? undefined : items[0]);
  const needsSecondStep = id && org?.two_step_required && !org.permissions.length;
  const storage = needsSecondStep ? undefined : storageId;
  const section = path.split("/").at(-1) ?? "";
  const instanceArea = path === `/admin/${section}` && Object.hasOwn(instance, section);
  const organizationArea = path === `/o/${id}/settings/${section}` && Object.hasOwn(settings, section);
  if ((id && org && path === legacyPath.replace("$org", id)) || (instanceArea && search.section)) {
    const previous = search.section === "services" ? "service-accounts" : search.section;
    if (typeof previous === "string" && Object.hasOwn(instance, previous))
      return <Navigate to={`/admin/${previous}`} replace />;
    if (org && typeof previous === "string" && Object.hasOwn(settings, previous))
      return <Navigate to={`/o/${org.id}/settings/${previous}`} replace />;
    if (!previous && org) {
      const first = org.permissions.includes("member:read") ? "members" : "general";
      return <Navigate to={`/o/${org.id}/settings/${first}`} replace />;
    }
  }
  const allowed = pages.filter((p) => {
    if (p.name === "settings") return !needsSecondStep;
    if (p.name === "administration") return account.instance_admin;
    if (p.name === "activity") return org?.permissions.includes("audit:read");
    if (p.name === "storage") return org?.permissions.includes("backup:read");
    return !!org;
  });
  const current = allowed.find((p) => {
    if (needsSecondStep) return p.name === "overview";
    if (accountPage || organizationArea) return p.name === "settings";
    if (instanceArea) return p.name === "administration";
    return storage ? p.name === "storage" : p.path.replace("$org", id) === path;
  });
  if (["/", "/sign-in", "/setup"].includes(path)) {
    if (!org) return <FirstOrganization account={account} leave={leave} />;
    return <Navigate to="/o/$org/overview" params={{ org: org.id }} replace />;
  }
  if (
    !current ||
    (id && !org) ||
    (storage === "new" && (section !== "new" || !org?.permissions.includes("repository:manage")))
  )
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
  const title = instanceArea
    ? instance[section as keyof typeof instance]
    : organizationArea && !needsSecondStep
      ? settings[section as keyof typeof settings]
      : accountPage
        ? "Account"
        : storage
          ? section === "credentials"
            ? "Credentials"
            : section === "history"
              ? "History"
              : "Summary"
          : current.title;
  const nav = { pages: allowed, current, org };
  const switcher = org && <Switcher items={items} org={org} />;
  const error =
    sessionError ??
    (orgs.error instanceof Problem && orgs.error.status === 401 ? null : orgs.error) ??
    partial;
  return (
    <div className="workspace">
      <title>{pageTitle(title, instanceArea ? undefined : org?.name)}</title>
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
            <span>{instanceArea ? "Instance" : accountPage ? "Account" : "Organization"}</span>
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
          {needsSecondStep ? (
            <p>
              {refusalReason("two_step_required")} <SecurityLink org={id} />
            </p>
          ) : current.name === "storage" && storage && org ? (
            <StoragePage key={`${id}/${storage}`} org={org} id={storage} account={account} />
          ) : (current.name === "overview" || current.name === "storage") && org ? (
            <StorageList key={path} org={org} overview={current.name === "overview"} />
          ) : current.name === "activity" && org ? (
            <Activity key={path} org={org} />
          ) : accountPage ? (
            <Settings
              key={org?.id}
              org={org}
              account={account}
              requiresTwoStep={items.some((item) => item.two_step_required)}
            />
          ) : organizationArea || instanceArea ? (
            <Administration section={section} account={account} org={instanceArea ? undefined : org} />
          ) : null}
          {org && !needsSecondStep && !storage && current.name !== "administration" && current.name !== "settings" && (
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
