// The browser's endpoint of the Connect API (see lib/server/proxy.ts and
// lib/server/dataapi.ts).
import { createFileRoute } from "@tanstack/react-router";
import { isDataApi, proxyDataApi, TokenCache } from "~/lib/server/dataapi.ts";
import { proxyConnect } from "~/lib/server/proxy.ts";

const tokens = new TokenCache();

function handle({ request, params }: { request: Request; params: { _splat?: string } }) {
  const procedure = params._splat ?? "";
  return isDataApi(procedure) ? proxyDataApi(request, procedure, tokens) : proxyConnect(request, procedure);
}

export const Route = createFileRoute("/api/connect/$")({
  server: { handlers: { GET: handle, POST: handle } },
});
