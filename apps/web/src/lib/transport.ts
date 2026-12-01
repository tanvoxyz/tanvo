// The Connect transport of the console. In the browser it calls the
// console server's proxy (/api/connect), which adds the session; during
// server rendering it calls the API server directly with the session's
// access token, refreshed for the render when its cookie expired (the
// browser's next call through the proxy stores the new one). In Tanvo
// Cloud both go where cloud.ts routes them.
import type { Interceptor, Transport } from "@connectrpc/connect";
import { addStaticKeyToTransport } from "@connectrpc/connect-query";
import { createConnectTransport } from "@connectrpc/connect-web";
import { createIsomorphicFn } from "@tanstack/react-start";
import { getRequest } from "@tanstack/react-start/server";
import { type Access, resolveAccess } from "./server/access.ts";
import { upstreamFor } from "./server/cloud.ts";
import { apiUrl } from "./server/config.ts";
import { fetchUpstream } from "./server/upstream.ts";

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
// An unreachable API server is an "unavailable" error.
const serverFetch: typeof fetch = (input, init) => fetchUpstream(input, { ...init, redirect: "manual" });

const serverTransport = (organizationId?: string): Transport => {
  const request = getRequest();
  let access: Promise<Access> | undefined;
  const accessOf = () => {
    access ??= resolveAccess(request);
    return access;
  };
  const forward: Interceptor = (next) => async (req) => {
    const { token } = await accessOf();
    if (token) req.header.set("authorization", `Bearer ${token}`);
    const lang = request.headers.get("accept-language");
    if (lang) req.header.set("accept-language", lang);
    return next(req);
  };
  // In Tanvo Cloud a call goes to the control plane or to the
  // organization's region (cloud.ts); self-hosted, to the API server.
  const route: typeof fetch = async (input, init) => {
    const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
    const procedure = url.slice(apiUrl().length + 1);
    const base = await upstreamFor(procedure, (await accessOf()).token, organizationId ?? null);
    return serverFetch(`${base}/${procedure}`, init);
  };
  return createConnectTransport({
    baseUrl: apiUrl(),
    useBinaryFormat: true,
    interceptors: [forward, withOrganization(organizationId)],
    fetch: route,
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

/** The header carrying a customer portal token to the console server's proxy. */
export const portalTokenHeader = "X-Tanvo-Portal-Token";

const serverPortalTransport = (token: string): Transport =>
  createConnectTransport({
    baseUrl: apiUrl(),
    useBinaryFormat: true,
    interceptors: [
      (next) => (req) => {
        req.header.set("authorization", `Bearer ${token}`);
        const lang = getRequest().headers.get("accept-language");
        if (lang) req.header.set("accept-language", lang);
        return next(req);
      },
    ],
    fetch: serverFetch,
  });

const browserPortalTransport = (token: string): Transport =>
  createConnectTransport({
    baseUrl: "/api/connect",
    useBinaryFormat: true,
    interceptors: [
      (next) => (req) => {
        req.header.set(portalTokenHeader, token);
        return next(req);
      },
    ],
  });

const createPortal = createIsomorphicFn().server(serverPortalTransport).client(browserPortalTransport);

/**
 * A transport of the customer portal, authenticated by the portal token
 * of its link rather than a member's session. Its query key is the
 * token's, so that two portals never share a cache entry.
 */
export function createPortalTransport(token: string): Transport {
  return addStaticKeyToTransport(createPortal(token), `portal:${token.slice(-16)}`);
}
