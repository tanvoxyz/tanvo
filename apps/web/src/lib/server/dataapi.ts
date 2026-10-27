// The console server's route to the Data API, served by the analytics
// service rather than the core: the proxy exchanges the member's session
// for a short-lived service token (AnalyticsService.CreateDataApiToken)
// and forwards the call with it, so that the browser never holds either.
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { DataApiService } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { analyticsUrl, apiUrl } from "./config.ts";
import { proxyConnect } from "./proxy.ts";
import { readCookie, sessionCookie } from "./session.ts";
import { fetchUpstream } from "./upstream.ts";

/** Whether procedure is a method of the Data API. */
export function isDataApi(procedure: string): boolean {
  return procedure.startsWith(`${DataApiService.typeName}/`);
}

// Tokens are reused until a minute before they expire.
const margin = 60_000;
const limit = 1000;

/** A cache of service tokens by session and organization. */
export class TokenCache {
  #tokens = new Map<string, { token: string; expires: number }>();

  /** The token of key, if one is valid for another minute. */
  get(key: string, now = Date.now()): string | undefined {
    const t = this.#tokens.get(key);
    if (t && t.expires - margin > now) return t.token;
    this.#tokens.delete(key);
    return undefined;
  }

  /** Keeps token for key until expires (epoch ms), dropping the oldest entry past the limit. */
  set(key: string, token: string, expires: number): void {
    this.#tokens.delete(key);
    this.#tokens.set(key, { token, expires });
    if (this.#tokens.size > limit) {
      const oldest = this.#tokens.keys().next().value;
      if (oldest !== undefined) this.#tokens.delete(oldest);
    }
  }
}

const procedure = `${AnalyticsService.typeName}/${AnalyticsService.method.createDataApiToken.name}`;

/** Mints a Data API token with the session of request; a Response when the core refuses. */
async function mint(
  request: Request,
  session: string,
  org: string,
): Promise<{ token: string; expires: number } | Response> {
  const res = await fetchUpstream(`${apiUrl()}/${procedure}`, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      "connect-protocol-version": "1",
      authorization: `Bearer ${session}`,
      "x-tanvo-organization": org,
      ...(request.headers.get("traceparent") ? { traceparent: request.headers.get("traceparent") as string } : {}),
    },
    body: "{}",
  });
  if (!res.ok) {
    return new Response(res.body, {
      status: res.status,
      headers: { "content-type": res.headers.get("content-type") ?? "application/json", "cache-control": "no-store" },
    });
  }
  const body = (await res.json()) as { token?: string; expiresAt?: string };
  const expires = body.expiresAt ? Date.parse(body.expiresAt) : Date.now() + 5 * 60_000;
  return { token: body.token ?? "", expires };
}

/** Forwards a Data API call to the analytics service with a token for the member's session. */
export async function proxyDataApi(request: Request, procedure: string, cache: TokenCache): Promise<Response> {
  const session = readCookie(request, sessionCookie);
  const org = request.headers.get("x-tanvo-organization");
  if (!session || !org) {
    return Response.json({ code: "unauthenticated", message: "no session" }, { status: 401 });
  }
  const key = `${await digest(session)}:${org}`;
  let token = cache.get(key);
  if (!token) {
    const minted = await mint(request, session, org);
    if (minted instanceof Response) return minted;
    cache.set(key, minted.token, minted.expires);
    token = minted.token;
  }
  return proxyConnect(request, procedure, { credential: token, base: analyticsUrl() });
}

// The cache keys sessions by their hash, never by the token itself.
async function digest(s: string): Promise<string> {
  const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s));
  return Array.from(new Uint8Array(hash), (b) => b.toString(16).padStart(2, "0")).join("");
}
