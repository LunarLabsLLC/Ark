import { QueryClientProvider } from "@tanstack/react-query";
import {
  createHashHistory,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { createRoot } from "react-dom/client";
import "../../packages/tokens/tokens.css";
import "./ui/base.css";
import { client } from "./api/client";
import { App } from "./shell/App";
import { accountPath, paths } from "./shell/pages";
import { Stage } from "./ui/Stage";

const root = createRootRoute({ component: App });
const routes = paths.map((path) => createRoute({ getParentRoute: () => root, path }));
if (location.pathname === accountPath)
  window.history.replaceState(null, "", `/#${accountPath}?returned=true`);
const history =
  location.pathname === "/invite"
    ? createMemoryHistory({ initialEntries: ["/sign-in"] })
    : createHashHistory();
const router = createRouter({ history, routeTree: root.addChildren(routes) });

const container = document.getElementById("root");
if (!container) throw new Error("Missing application root");
document.head.querySelector("title")?.remove();
createRoot(container).render(
  <QueryClientProvider client={client}>
    {location.protocol === "https:" ? (
      <RouterProvider router={router} />
    ) : (
      <Stage>
        <title>HTTPS required · Ark</title>
        <h1>HTTPS required</h1>
        <p>Ark answers only over HTTPS.</p>
      </Stage>
    )}
  </QueryClientProvider>,
);
