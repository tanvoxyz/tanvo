// The Connect transport of the console. In the browser it calls the
// console server's proxy (/api/connect), which adds the session; during
// server rendering it calls the API server directly with the session of
// the request's cookie.
import type { Interceptor, Transport } from "@connectrpc/connect";
import { addStaticKeyToTransport } from "@connectrpc/connect-query";
import { createConnectTransport } from "@connectrpc/connect-web";
import { createIsomorphicFn } from "@tanstack/react-start";
import { getRequest } from "@tanstack/react-start/server";
import { apiUrl } from "./server/config.ts";
import { readCookie, sessionCookie } from "./server/session.ts";

/** The header naming the organization a session acts in. */
export const organizationHeader = "X-Tanvo-Organization";

function withOrganization(organizationId: string | undefined): Interceptor {
  return (next) => (req) => {
    if (organizationId) req.header.set(organizationHeader, organizationId);
    return next(req);
  };
}

// Cloudflare Workers rejects redirect: "error", which connect-web sets; the
// API never redirects, and a redirect it sent would fail as a bad response.
const serverFetch: typeof fetch = (input, init) => fetch(input, { ...init, redirect: "manual" });

const serverTransport = (organizationId?: string): Transport => {
  const request = getRequest();
  const token = readCookie(request, sessionCookie);
  const forward: Interceptor = (next) => (req) => {
    if (token) req.header.set("authorization", `Bearer ${token}`);
    const lang = request.headers.get("accept-language");
    if (lang) req.header.set("accept-language", lang);
    return next(req);
  };
  return createConnectTransport({
    baseUrl: apiUrl(),
    useBinaryFormat: true,
    interceptors: [forward, withOrganization(organizationId)],
    fetch: serverFetch,
  });
};

const browserTransport = (organizationId?: string): Transport =>
  createConnectTransport({
    baseUrl: "/api/connect",
    useBinaryFormat: true,
    interceptors: [withOrganization(organizationId)],
  });

const create = createIsomorphicFn().server(serverTransport).client(browserTransport);

/**
 * A transport acting in organizationId, or outside any organization. Its
 * query key is the organization's, so that the queries of server
 * rendering hydrate the browser's.
 */
export function createTransport(organizationId?: string): Transport {
  return addStaticKeyToTransport(create(organizationId), organizationId ? `org:${organizationId}` : "user");
}
