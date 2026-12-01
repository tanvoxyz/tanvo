// The console server's route to the Data API, served by the analytics
// service rather than the core: the proxy exchanges the member's session
// for a short-lived service token (AnalyticsService.CreateDataApiToken)
// and forwards the call with it, so that the browser never holds either.
import { fromJson, type JsonValue } from "@bufbuild/protobuf";
import { timestampMs } from "@bufbuild/protobuf/wkt";
import { AnalyticsService, CreateDataApiTokenResponseSchema } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { DataApiService } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { resolveAccess } from "./access.ts";
import { organizationBase, serviceBase } from "./cloud.ts";
import { proxyConnect } from "./proxy.ts";
import { fetchUpstream } from "./upstream.ts";

/** Whether procedure is a method of the Data API. */
export function isDataApi(procedure: string): boolean {
  return procedure.startsWith(`${DataApiService.typeName}/`);
}

const limit = 1000;

/** A cache of service tokens by session and organization. */
export class TokenCache {
  #tokens = new Map<string, { token: string; expires: number }>();
  #margin: number;

  /** A cache that stops reusing a token margin ms before it expires, a minute by default. */
  constructor(margin = 60_000) {
    this.#margin = margin;
  }

  /** The token of key, if one is valid for longer than the margin. */
  get(key: string, now = Date.now()): string | undefined {
    const t = this.#tokens.get(key);
    if (t && t.expires - this.#margin > now) return t.token;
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

/**
 * Mints a service token by calling procedure on the core with the session
 * of request and body, a JSON request; a Response when the core refuses.
 */
export async function mint(
  request: Request,
  session: string,
  org: string,
  procedure: string,
  body = "{}",
): Promise<{ token: string; expires: number } | Response> {
  const res = await fetchUpstream(`${await organizationBase(session, org)}/${procedure}`, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      "connect-protocol-version": "1",
      authorization: `Bearer ${session}`,
      "x-tanvo-organization": org,
      ...(request.headers.get("traceparent") ? { traceparent: request.headers.get("traceparent") as string } : {}),
    },
    body,
  });
  if (!res.ok) {
    return new Response(res.body, {
      status: res.status,
      headers: { "content-type": res.headers.get("content-type") ?? "application/json", "cache-control": "no-store" },
    });
  }
  // The API writes JSON with the proto names (expires_at): read with the schema.
  const out = fromJson(CreateDataApiTokenResponseSchema, (await res.json()) as JsonValue, {
    ignoreUnknownFields: true,
  });
  const expires = out.expiresAt ? timestampMs(out.expiresAt) : Date.now() + 5 * 60_000;
  return { token: out.token, expires };
}

/**
 * The session of a request to the proxy: its access token, the key its
 * service tokens are cached under (the hash of the refresh token, which
 * outlives access tokens), its organization and the cookies to set; a
 * Response when it has none.
 */
export async function caller(
  request: Request,
): Promise<{ session: string; key: string; org: string; cookies: string[] } | Response> {
  const access = await resolveAccess(request);
  const org = request.headers.get("x-tanvo-organization");
  if (!access.token || !access.refresh || !org) {
    return Response.json(
      { code: "unauthenticated", message: "no session" },
      { status: 401, headers: access.cookies.map((c): [string, string] => ["set-cookie", c]) },
    );
  }
  return { session: access.token, key: await digest(access.refresh), org, cookies: access.cookies };
}

/** The member's Data API token, from cache or minted; a Response when the core refuses. */
export async function dataApiToken(
  request: Request,
  c: { session: string; key: string; org: string },
  cache: TokenCache,
): Promise<string | Response> {
  const { session, org } = c;
  const key = `${c.key}:${org}`;
  const cached = cache.get(key);
  if (cached) return cached;
  const minted = await mint(request, session, org, procedure);
  if (minted instanceof Response) return minted;
  cache.set(key, minted.token, minted.expires);
  return minted.token;
}

/** Forwards a Data API call to the analytics service with a token for the member's session. */
export async function proxyDataApi(request: Request, procedure: string, cache: TokenCache): Promise<Response> {
  const c = await caller(request);
  if (c instanceof Response) return c;
  const token = await dataApiToken(request, c, cache);
  if (token instanceof Response) return token;
  const base = await serviceBase(process.env.TANVO_ANALYTICS_URL, c.session, c.org);
  return proxyConnect(request, procedure, { credential: token, base, cookies: c.cookies });
}

/** The hex SHA-256 of s: caches key sessions by their hash, never by the token itself. */
export async function digest(s: string): Promise<string> {
  const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s));
  return Array.from(new Uint8Array(hash), (b) => b.toString(16).padStart(2, "0")).join("");
}
