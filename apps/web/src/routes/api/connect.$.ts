// The browser's endpoint of the Connect API (see lib/server/proxy.ts).
import { createFileRoute } from "@tanstack/react-router";
import { proxyConnect } from "~/lib/server/proxy.ts";

export const Route = createFileRoute("/api/connect/$")({
  server: {
    handlers: {
      GET: ({ request, params }) => proxyConnect(request, params._splat ?? ""),
      POST: ({ request, params }) => proxyConnect(request, params._splat ?? ""),
    },
  },
});
