// Tanvo Cloud in the console server (cloud §12). With TANVO_CLOUD_URL
// set, the console serves Tanvo Cloud: the control plane answers the
// member's account (AccountService), TANVO_API_URL is the home region's
// endpoint, which sends the requests naming no organization to identity,
// and each organization's requests go to its region's endpoint, read from
// the directory. Without it, everything goes to TANVO_API_URL, as in a
// self-hosted installation.
import { BinaryReader } from "@bufbuild/protobuf/wire";
import { apiUrl } from "./config.ts";
import { fetchUpstream } from "./upstream.ts";

/** The control plane's origin, or undefined when the console is self-hosted. */
export function cloudUrl(): string | undefined {
  const url = process.env.TANVO_CLOUD_URL?.replace(/\/+$/, "");
  return url || undefined;
}

/** The prefix of the procedures the control plane serves. */
export const accountService = "tanvo.cloud.v1.AccountService/";

/** A region an organization can live in. */
export type Region = { code: string; city: string; endpoint: string; home: boolean };

/** What the deployment offers the console. */
export type Capabilities = {
  /** Whether the console serves Tanvo Cloud. */
  cloud: boolean;
  /** The regions, home first; none when self-hosted. */
  regions: Region[];
  /** Whether the Plan and billing page is shown. */
  billing: boolean;
};

/** The capabilities of a self-hosted installation. */
export const selfHosted: Capabilities = { cloud: false, regions: [], billing: false };

/** How long the control plane's answers are kept. */
const ttl = 60_000;

/** Calls procedure of the control plane's AccountService with the member's access token. */
async function account<T>(token: string, method: string, body: unknown = {}): Promise<T | undefined> {
  const res = await fetchUpstream(`${cloudUrl()}/${accountService}${method}`, {
    method: "POST",
    headers: { "content-type": "application/json", "connect-protocol-version": "1", authorization: `Bearer ${token}` },
    body: JSON.stringify(body),
  });
  if (!res.ok) return undefined;
  return (await res.json()) as T;
}

let cached: { value: Capabilities; expires: number } | undefined;

/**
 * The deployment's capabilities, as the control plane tells them to a
 * signed-in member; without a token, the Cloud's with no region yet.
 */
export async function capabilities(token: string | undefined, now = Date.now()): Promise<Capabilities> {
  if (!cloudUrl()) return selfHosted;
  if (cached && cached.expires > now) return cached.value;
  if (!token) return { cloud: true, regions: [], billing: false };
  const out = await account<{ regions?: Partial<Region>[]; billing?: boolean }>(token, "GetCapabilities");
  if (!out) return { cloud: true, regions: [], billing: false };
  const value: Capabilities = {
    cloud: true,
    regions: (out.regions ?? []).map((r) => ({
      code: r.code ?? "",
      city: r.city ?? "",
      endpoint: r.endpoint ?? "",
      home: r.home ?? false,
    })),
    billing: out.billing ?? false,
  };
  cached = { value, expires: now + ttl };
  return value;
}

/** An organization of the member's, as the control plane lists it. */
export type AccountOrganization = {
  id: string;
  name: string;
  slug: string;
  region?: Partial<Region>;
  state?: string;
};

// The endpoints of the organizations by ID. An organization's region is
// public in the directory and changes only by a move between regions, so
// one cache serves every member.
const endpoints = new Map<string, { endpoint: string; expires: number }>();

/** Lists the member's organizations, and notes their endpoints. */
export async function listOrganizations(token: string, now = Date.now()): Promise<AccountOrganization[] | undefined> {
  const out = await account<{ organizations?: AccountOrganization[] }>(token, "ListOrganizations");
  if (!out) return undefined;
  const orgs = out.organizations ?? [];
  for (const o of orgs) {
    if (o.region?.endpoint)
      endpoints.set(o.id, { endpoint: o.region.endpoint.replace(/\/+$/, ""), expires: now + ttl });
  }
  return orgs;
}

/**
 * The origin serving the requests of organization org: its region's
 * endpoint in the Cloud, read from the member's organizations; the API
 * server's when self-hosted or when the endpoint is unknown, where the
 * router answers why.
 */
export async function organizationBase(token: string | undefined, org: string, now = Date.now()): Promise<string> {
  if (!cloudUrl()) return apiUrl();
  const hit = endpoints.get(org);
  if (hit && hit.expires > now) return hit.endpoint;
  if (token) await listOrganizations(token, now);
  return endpoints.get(org)?.endpoint ?? apiUrl();
}

/**
 * The origin a proxied call of procedure goes to: the control plane for
 * the member's account, the organization's region for a call naming one,
 * else the API server.
 */
export async function upstreamFor(
  procedure: string,
  token: string | undefined,
  org: string | null,
  credential?: string,
): Promise<string> {
  const cloud = cloudUrl();
  if (!cloud) return apiUrl();
  if (procedure.startsWith(accountService)) return cloud;
  if (org) return organizationBase(token, org);
  // A routable credential, such as a customer portal token, names its
  // organization; its endpoint is known once a router has told it.
  const named = credential && tokenOrganization(credential);
  if (named) return organizationBase(undefined, named);
  return apiUrl();
}

/**
 * The organization a routable token names (an API key or a customer portal
 * token): the ID before its first dot.
 */
export function tokenOrganization(token: string): string | undefined {
  const i = token.indexOf(".");
  return i > 0 ? token.slice(0, i) : undefined;
}

/** Notes that organization org is served at endpoint. */
export function noteEndpoint(org: string, endpoint: string, now = Date.now()): void {
  endpoints.set(org, { endpoint: endpoint.replace(/\/+$/, ""), expires: now + ttl });
}

/** The entries of the map field no of a message, keyed by their field 1. */
function mapField(bytes: Uint8Array, no: number): Record<string, string> {
  const out: Record<string, string> = {};
  const r = new BinaryReader(bytes);
  while (r.pos < r.len) {
    const [n, wire] = r.tag();
    if (n !== no || wire !== 2) {
      r.skip(wire);
      continue;
    }
    const e = new BinaryReader(r.bytes());
    let k = "";
    let v = "";
    while (e.pos < e.len) {
      const [f, w] = e.tag();
      if (f === 1 && w === 2) k = e.string();
      else if (f === 2 && w === 2) v = e.string();
      else e.skip(w);
    }
    out[k] = v;
  }
  return out;
}

/**
 * The endpoint named by a router's wrong_region refusal (cloud §5), read
 * from the ErrorInfo of its Connect error body; undefined for any other
 * error.
 */
export function wrongRegionEndpoint(body: unknown): string | undefined {
  const details = (body as { details?: { type?: string; value?: string }[] } | null)?.details ?? [];
  for (const d of details) {
    if (d.type !== "google.rpc.ErrorInfo" || !d.value) continue;
    const bytes = Uint8Array.from(Buffer.from(d.value, "base64"));
    const r = new BinaryReader(bytes);
    let reason = "";
    while (r.pos < r.len) {
      const [n, wire] = r.tag();
      if (n === 1 && wire === 2) reason = r.string();
      else r.skip(wire);
    }
    if (reason !== "wrong_region") continue;
    const endpoint = mapField(bytes, 3).endpoint;
    if (endpoint) return endpoint;
  }
  return undefined;
}

/** Forgets the cached answers; for tests. */
export function resetCloudCache(): void {
  cached = undefined;
  endpoints.clear();
}

/**
 * The origin of a service behind each cell's ingress, the analytics or the
 * assistant service: explicit when its variable is set, else the
 * organization's, as the API's.
 */
export async function serviceBase(explicit: string | undefined, token: string, org: string): Promise<string> {
  const url = explicit?.replace(/\/+$/, "");
  return url || organizationBase(token, org);
}
