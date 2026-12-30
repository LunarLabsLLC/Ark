import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link, Navigate, useLocation, useParams } from "@tanstack/react-router";
import { Button } from "react-aria-components";
import { type Account, api, client, type Organization, payload, Problem } from "../api/client";
import { FirstOrganization } from "../auth/Organization";
import { Failure, missing, Waiting } from "../ui/Feedback";
import { Foreign } from "../ui/Foreign";
import { Icon } from "../ui/Icon";
import { Stage } from "../ui/Stage";
import { AccountMenu } from "./AccountMenu";
import { MobileNav, Navigation, Palette, Switcher } from "./Navigation";
import { pages } from "./pages";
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
  const { org: id } = useParams({ strict: false });
  const orgs = useQuery({
    queryKey: ["orgs", account.id, path],
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) => memberships(signal),
  });
  const refresh = () => {
    void client.invalidateQueries({ queryKey: ["me"] });
    void orgs.refetch();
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
  const allowed = pages.filter((p) =>
    p.name === "administration" ? account.instance_admin : !!items.length,
  );
  const current = allowed.find((p) => p.path.replace("$org", id) === path);
  const org = id ? items.find((item) => item.id === id) : items[0];
  if (["/", "/sign-in", "/setup"].includes(path)) {
    if (!org) return <FirstOrganization account={account} leave={leave} />;
    return <Navigate to="/o/$org/overview" params={{ org: org.id }} replace />;
  }
  if (!current || (id && !org))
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
        <div className="scope">
          <span className="mark" role="img" aria-label="Ark" />
          {switcher}
        </div>
        <Navigation {...nav} />
      </aside>
      <div className="area">
        <header>
          <MobileNav {...nav} />
          <div className="small-scope">{switcher}</div>
          <div className="breadcrumb">
            <span>{current.name === "administration" ? "Instance" : "Organization"}</span>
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
            <h1>{current.title}</h1>
            <Button className="quiet" aria-label="Refresh" onPress={refresh} isPending={orgs.isFetching}>
              {orgs.isFetching ? <span className="spinner" /> : <Icon name="refresh" />}
            </Button>
          </div>
          {current.name === "overview" && <h2>Needs attention</h2>}
          <section className="unavailable">
            <span className="tile">
              <Icon name={current.name === "overview" ? "storage" : current.name} weight="duotone" />
            </span>
            <div>
              {current.name === "overview" ? <h3>{current.section}</h3> : <h2>{current.section}</h2>}
              <p>{current.message}</p>
              {current.name === "administration" && !org && <Link to="/setup">Create organization</Link>}
            </div>
          </section>
          {org && current.name !== "administration" && (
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
