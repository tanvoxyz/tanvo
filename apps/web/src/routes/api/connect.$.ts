// The browser's endpoint of the Connect API (see lib/server/proxy.ts and
// lib/server/dataapi.ts); the customer portal's calls carry their portal token.
import { createFileRoute } from "@tanstack/react-router";
import { CustomerPortalService } from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { isDataApi, proxyDataApi, TokenCache } from "~/lib/server/dataapi.ts";
import { proxyConnect } from "~/lib/server/proxy.ts";
import { portalTokenHeader } from "~/lib/transport.ts";

const tokens = new TokenCache();

function handle({ request, params }: { request: Request; params: { _splat?: string } }) {
  const procedure = params._splat ?? "";
  if (isDataApi(procedure)) return proxyDataApi(request, procedure, tokens);
  // The customer portal authenticates with the token of its link, and
  // only for its own service.
  const portal = request.headers.get(portalTokenHeader);
  if (portal && procedure.startsWith(`${CustomerPortalService.typeName}/`)) {
    return proxyConnect(request, procedure, { credential: portal });
  }
  return proxyConnect(request, procedure);
}

export const Route = createFileRoute("/api/connect/$")({
  server: { handlers: { GET: handle, POST: handle } },
});
