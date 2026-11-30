// The console server's proxy of the Connect API: the browser calls
// /api/connect/<service>/<method> on the console's origin, and the proxy
// forwards the call to the API server with the session token of the
// cookie. The RPCs that open a session have their token moved from the
// response into the cookie; SignOut clears it.
import { type DescMessage, fromBinary, fromJsonString, type Message, toBinary, toJsonString } from "@bufbuild/protobuf";
import {
  AcceptInviteResponseSchema,
  AuthService,
  CompleteOidcSignInResponseSchema,
  ResetPasswordResponseSchema,
  SignInWithPasswordResponseSchema,
  SignUpResponseSchema,
} from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { apiUrl } from "./config.ts";
import { clearCookieHeader, cookieHeader, readCookie, sessionCookie } from "./session.ts";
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
 * session cookie, base the server, and headers are added to the request.
 */
export async function proxyConnect(
  request: Request,
  procedure: string,
  opts: { credential?: string; base?: string; headers?: Record<string, string> } = {},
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
  const token = opts.credential ?? readCookie(request, sessionCookie);
  if (token) headers.set("authorization", `Bearer ${token}`);

  const url = new URL(request.url);
  const target = `${opts.base ?? apiUrl()}/${procedure}${url.search}`;
  const upstream = await fetchUpstream(target, {
    method: request.method,
    headers,
    body: request.method === "POST" ? request.body : undefined,
    // @ts-expect-error: duplex is required by Node's fetch for a streamed body.
    duplex: "half",
    redirect: "manual",
  });

  const out = new Headers();
  upstream.headers.forEach((v, k) => {
    if (!dropped.has(k)) out.set(k, v);
  });
  out.set("cache-control", "no-store");

  const schema = sessionResponses[procedure];
  if (schema && upstream.ok) return withSession(request, upstream, out, schema);
  if (procedure === signOut) out.append("set-cookie", clearCookieHeader(request, sessionCookie));
  if (upstream.status === 401 && token && !opts.credential) {
    // The session expired or was revoked: drop the stale cookie.
    out.append("set-cookie", clearCookieHeader(request, sessionCookie));
  }
  return new Response(upstream.body, { status: upstream.status, statusText: upstream.statusText, headers: out });
}

// Moves the session of a response into the cookie, the response sent
// without it.
async function withSession(request: Request, upstream: Response, out: Headers, schema: DescMessage): Promise<Response> {
  const type = upstream.headers.get("content-type") ?? "";
  const json = type.includes("json");
  const body = new Uint8Array(await upstream.arrayBuffer());
  const msg = (json ? fromJsonString(schema, new TextDecoder().decode(body)) : fromBinary(schema, body)) as Message & {
    session?: { token: string; expiresAt?: { seconds: bigint } };
  };
  const session = msg.session;
  if (session?.token) {
    const expires = session.expiresAt ? new Date(Number(session.expiresAt.seconds) * 1000) : undefined;
    out.append("set-cookie", cookieHeader(request, sessionCookie, session.token, { expires }));
    msg.session = undefined;
  }
  const encoded = json ? new TextEncoder().encode(toJsonString(schema, msg)) : toBinary(schema, msg);
  return new Response(encoded, { status: upstream.status, headers: out });
}
