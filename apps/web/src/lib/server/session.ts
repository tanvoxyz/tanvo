// The user session of the console: its refresh and access tokens live in
// httpOnly cookies on the console's origin, which the browser cannot read;
// the console server adds the access token to the API calls it forwards
// (see access.ts).
import { secureCookies } from "./config.ts";

/** The cookie holding the session's refresh token. */
export const sessionCookie = "tanvo_session";

/** The cookie holding the session's current access token. */
export const accessCookie = "tanvo_access";

/** The cookie holding a customer portal token, scoped to the portal. */
export const portalCookie = "tanvo_portal";

/** Reads a cookie of a request. */
export function readCookie(request: Request, name: string): string | undefined {
  const header = request.headers.get("cookie");
  if (!header) return undefined;
  for (const part of header.split(";")) {
    const i = part.indexOf("=");
    if (i < 0) continue;
    if (part.slice(0, i).trim() === name) return decodeURIComponent(part.slice(i + 1).trim());
  }
  return undefined;
}

/** A Set-Cookie header value. */
export function cookieHeader(
  request: Request,
  name: string,
  value: string,
  opts: { expires?: Date; path?: string; httpOnly?: boolean } = {},
): string {
  const parts = [`${name}=${encodeURIComponent(value)}`, `Path=${opts.path ?? "/"}`, "SameSite=Lax"];
  if (opts.httpOnly !== false) parts.push("HttpOnly");
  if (secureCookies(request)) parts.push("Secure");
  if (opts.expires) parts.push(`Expires=${opts.expires.toUTCString()}`);
  return parts.join("; ");
}

/** A Set-Cookie header value deleting a cookie. */
export function clearCookieHeader(request: Request, name: string, path = "/"): string {
  return cookieHeader(request, name, "", { expires: new Date(0), path });
}
