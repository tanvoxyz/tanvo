// The router of the console.
import { createRouter } from "@tanstack/react-router";
import { setupRouterSsrQueryIntegration } from "@tanstack/react-router-ssr-query";
import { ErrorPage, NotFound } from "./components/errors.tsx";
import { createQueryClient } from "./lib/query.ts";
import { routeTree } from "./routeTree.gen.ts";

/** The router of a request on the server, or of the browser. */
export function getRouter() {
  const queryClient = createQueryClient();
  const router = createRouter({
    routeTree,
    context: { queryClient },
    scrollRestoration: true,
    defaultPreload: "intent",
    defaultPreloadStaleTime: 0,
    defaultNotFoundComponent: NotFound,
    // A route without its own error component, such as a redirecting one, shows the console's.
    defaultErrorComponent: ({ error, reset }) => <ErrorPage error={error} reset={reset} />,
  });
  setupRouterSsrQueryIntegration({ router, queryClient });
  return router;
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof getRouter>;
  }
  interface StaticDataRouteOption {
    /** A page in focus mode: the console's sidebar and top bar give way to the page's own bar. */
    focus?: boolean;
  }
}
