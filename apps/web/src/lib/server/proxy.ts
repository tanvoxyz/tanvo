// The console server's proxy of the Connect API: the browser calls
// /api/connect/<service>/<method> on the console's origin, and the proxy
// forwards the call to the API server with the session's access token,
// refreshed when its cookie expired (access.ts). The RPCs that open a
// session have its tokens moved from the response into the cookies;
// SignOut clears them.
import { type DescMessage, fromBinary, fromJsonString, type Message, toBinary, toJsonString } from "@bufbuild/protobuf";
import {
  AcceptInviteResponseSchema,
  AuthService,
  CompleteOidcSignInResponseSchema,
  ResetPasswordResponseSchema,
  SignInWithPasswordResponseSchema,
  SignUpResponseSchema,
} from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { type Access, clearSessionCookies, resolveAccess, sessionCookies } from "./access.ts";
import { cloudUrl, noteEndpoint, tokenOrganization, upstreamFor, wrongRegionEndpoint } from "./cloud.ts";
import { fetchUpstream } from "./upstream.ts";

/** The path the browser calls the API on. */
export const connectPrefix = "/api/connect/";

const service = AuthService.typeName;

// The responses carrying a session, by procedure; each has the Session in
// its field "session".
const sessionResponses: Record<string, DescMessage> = {
  [`${service}/SignUp`]: SignUpResponseSchema,
  [`${service}/SignInWithPassword`]: SignInWithPasswordResponseSchema,
  [`${service}/CompleteOidcSignIn`]: CompleteOidcSignInResponseSchema,
  [`${service}/AcceptInvite`]: AcceptInviteResponseSchema,
  [`${service}/ResetPassword`]: ResetPasswordResponseSchema,
};

const signOut = `${service}/SignOut`;

// The request headers forwarded to the API server.
const forwarded = [
  "content-type",
  "accept",
  "accept-encoding",
  "connect-protocol-version",
  "connect-timeout-ms",
  "connect-accept-encoding",
  "connect-content-encoding",
  "content-encoding",
  "x-tanvo-organization",
  "idempotency-key",
  "traceparent",
  "tracestate",
  "user-agent",
  "accept-language",
];

// The response headers not passed back: the runtime recomputes them.
const dropped = new Set(["content-length", "content-encoding", "transfer-encoding", "connection", "set-cookie"]);

/** Whether a state-changing request comes from another site: the CSRF check of the cookie session. */
function crossSite(request: Request): boolean {
  const origin = request.headers.get("origin");
  const site = request.headers.get("sec-fetch-site");
  if (site && site !== "same-origin" && site !== "none") return true;
  if (!origin) return false;
  return origin !== new URL(request.url).origin;
}

/**
 * Forwards a Connect call to the API server; credential overrides the
 * session's access token, base the server, headers are added to the
 * request and cookies to the response.
 */
export async function proxyConnect(
  request: Request,
  procedure: string,
  opts: { credential?: string; base?: string; headers?: Record<string, string>; cookies?: string[] } = {},
): Promise<Response> {
  if (request.method !== "GET" && request.method !== "POST") return new Response(null, { status: 405 });
  if (request.method === "POST" && crossSite(request)) {
    return Response.json({ code: "permission_denied", message: "cross-site request" }, { status: 403 });
  }
  const headers = new Headers();
  for (const name of forwarded) {
    const v = request.headers.get(name);
    if (v) headers.set(name, v);
  }
  // The caller's address, as the API server logs it (security logs, events).
  const ip = request.headers.get("cf-connecting-ip") ?? request.headers.get("x-real-ip");
  const xff = request.headers.get("x-forwarded-for");
  if (ip || xff) headers.set("x-forwarded-for", xff ? (ip ? `${xff}, ${ip}` : xff) : (ip as string));
  for (const [k, v] of Object.entries(opts.headers ?? {})) headers.set(k, v);
  const access: Access = opts.credential
    ? { token: opts.credential, cookies: opts.cookies ?? [] }
    : await resolveAccess(request);
  if (access.token) headers.set("authorization", `Bearer ${access.token}`);

  const url = new URL(request.url);
  const org = headers.get("x-tanvo-organization");
  const base = opts.base ?? (await upstreamFor(procedure, access.token, org, opts.credential));
  // In Tanvo Cloud a router refuses an organization of another region,
  // naming its endpoint; the call is sent there once, so the body is kept.
  const follow = !opts.base && cloudUrl() !== undefined;
  const body =
    request.method !== "POST" ? undefined : follow ? new Uint8Array(await request.arrayBuffer()) : request.body;
  const send = (origin: string) =>
    fetchUpstream(`${origin}/${procedure}${url.search}`, {
      method: request.method,
      headers,
      body,
      // @ts-expect-error: duplex is required by Node's fetch for a streamed body.
      duplex: "half",
      redirect: "manual",
    });
  let upstream = await send(base);
  if (follow && upstream.status === 400 && (upstream.headers.get("content-type") ?? "").includes("json")) {
    const text = await upstream.text();
    let parsed: unknown;
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = undefined;
    }
    const endpoint = wrongRegionEndpoint(parsed);
    const named = org ?? (opts.credential && tokenOrganization(opts.credential));
    if (endpoint && named) {
      noteEndpoint(named, endpoint);
      upstream = await send(endpoint.replace(/\/+$/, ""));
    } else {
      upstream = new Response(text, {
        status: upstream.status,
        statusText: upstream.statusText,
        headers: upstream.headers,
      });
    }
  }

  const out = new Headers();
  upstream.headers.forEach((v, k) => {
    if (!dropped.has(k)) out.set(k, v);
  });
  out.set("cache-control", "no-store");

  const schema = sessionResponses[procedure];
  if (schema && upstream.ok) return withSession(request, upstream, out, schema);
  if (procedure === signOut || (upstream.status === 401 && access.token && !opts.credential)) {
    // Signed out, or the session expired or was revoked: drop its cookies.
    for (const c of clearSessionCookies(request)) out.append("set-cookie", c);
  } else {
    for (const c of access.cookies) out.append("set-cookie", c);
  }
  return new Response(upstream.body, { status: upstream.status, statusText: upstream.statusText, headers: out });
}

// Moves the session of a response into the cookies, the response sent
// without it.
async function withSession(request: Request, upstream: Response, out: Headers, schema: DescMessage): Promise<Response> {
  const type = upstream.headers.get("content-type") ?? "";
  const json = type.includes("json");
  const body = new Uint8Array(await upstream.arrayBuffer());
  const msg = (json ? fromJsonString(schema, new TextDecoder().decode(body)) : fromBinary(schema, body)) as Message & {
    session?: {
      refreshToken: string;
      accessToken: string;
      expiresAt?: { seconds: bigint };
      accessTokenExpiresAt?: { seconds: bigint };
    };
  };
  const session = msg.session;
  if (session?.refreshToken) {
    const date = (t?: { seconds: bigint }) => (t ? new Date(Number(t.seconds) * 1000) : undefined);
    const cookies = sessionCookies(request, {
      refreshToken: session.refreshToken,
      accessToken: session.accessToken,
      expiresAt: date(session.expiresAt),
      accessTokenExpiresAt: date(session.accessTokenExpiresAt),
    });
    for (const c of cookies) out.append("set-cookie", c);
    msg.session = undefined;
  }
  const encoded = json ? new TextEncoder().encode(toJsonString(schema, msg)) : toBinary(schema, msg);
  return new Response(encoded, { status: upstream.status, headers: out });
}
