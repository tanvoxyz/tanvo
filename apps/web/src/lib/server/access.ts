// The two credentials of a console session (cloud §4.1): the refresh
// token, kept in the session cookie for the session's lifetime, and a
// short-lived access token, kept in its own cookie until shortly before it
// expires. The API is called with the access token; when its cookie is
// gone, the console server gets a new one with the refresh token
// (AuthService.RefreshSession).
import { fromJson, type JsonValue } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { type RefreshSessionResponse, RefreshSessionResponseSchema } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { apiUrl } from "./config.ts";
import { accessCookie, clearCookieHeader, cookieHeader, readCookie, sessionCookie } from "./session.ts";
import { fetchUpstream } from "./upstream.ts";

/** How long before its expiry an access token stops being used. */
export const accessMargin = 30_000;

/** A session as the API returns it, in its JSON or binary form. */
export type SessionTokens = {
  refreshToken?: string;
  accessToken?: string;
  expiresAt?: Date;
  accessTokenExpiresAt?: Date;
};

/** The Set-Cookie headers storing session. */
export function sessionCookies(request: Request, session: SessionTokens): string[] {
  const out: string[] = [];
  if (session.refreshToken) {
    out.push(cookieHeader(request, sessionCookie, session.refreshToken, { expires: session.expiresAt }));
  }
  if (session.accessToken) {
    out.push(accessCookieHeader(request, session.accessToken, session.accessTokenExpiresAt));
  }
  return out;
}

/** The Set-Cookie header of an access token, expiring accessMargin before it does. */
function accessCookieHeader(request: Request, token: string, expiresAt?: Date): string {
  const expires = expiresAt ? new Date(expiresAt.getTime() - accessMargin) : undefined;
  return cookieHeader(request, accessCookie, token, { expires });
}

/** The Set-Cookie headers deleting both cookies of a session. */
export function clearSessionCookies(request: Request): string[] {
  return [clearCookieHeader(request, sessionCookie), clearCookieHeader(request, accessCookie)];
}

/** The access token of a request and the cookies to set with the response. */
export type Access = { token?: string; refresh?: string; cookies: string[] };

const refreshProcedure = "tanvo.access.v1.AuthService/RefreshSession";

/**
 * The access token of request: its cookie's, or a new one got with the
 * refresh token. A refresh the API refuses (revoked or expired session)
 * clears both cookies; one that fails otherwise leaves them.
 */
export async function resolveAccess(request: Request, fetcher: typeof fetch = fetchUpstream): Promise<Access> {
  const refresh = readCookie(request, sessionCookie);
  const token = readCookie(request, accessCookie);
  if (token || !refresh) return { token, refresh, cookies: [] };
  const res = await fetcher(`${apiUrl()}/${refreshProcedure}`, {
    method: "POST",
    headers: { "content-type": "application/json", "connect-protocol-version": "1" },
    body: JSON.stringify({ refreshToken: refresh }),
  });
  if (res.status === 401) return { refresh, cookies: clearSessionCookies(request) };
  if (!res.ok) return { refresh, cookies: [] };
  // Parsed with the schema: the API writes JSON with the proto names
  // (access_token), which the schema reads as it reads the JSON names.
  let session: RefreshSessionResponse["session"];
  try {
    session = fromJson(RefreshSessionResponseSchema, (await res.json()) as JsonValue, {
      ignoreUnknownFields: true,
    }).session;
  } catch {
    return { refresh, cookies: [] };
  }
  const access = session?.accessToken;
  if (!access) return { refresh, cookies: [] };
  const at = session?.accessTokenExpiresAt;
  const expires = at ? timestampDate(at) : undefined;
  return { token: access, refresh, cookies: [accessCookieHeader(request, access, expires)] };
}
