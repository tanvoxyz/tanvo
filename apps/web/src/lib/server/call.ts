// Calls of the API from the console server's own handlers, through the
// proxy, so that the RPCs opening a session set its cookie.
import { proxyConnect } from "./proxy.ts";

/** The result of a call: its JSON body and the cookies to set. */
export type CallResult = { ok: boolean; status: number; body: unknown; cookies: string[] };

/** Calls procedure with a JSON body, with the session and the client of request. */
export async function proxyCall(request: Request, procedure: string, body: unknown): Promise<CallResult> {
  const headers = new Headers({ "content-type": "application/json", "connect-protocol-version": "1" });
  for (const name of ["cookie", "user-agent", "x-forwarded-for", "cf-connecting-ip", "x-real-ip", "accept-language"]) {
    const v = request.headers.get(name);
    if (v) headers.set(name, v);
  }
  const call = new Request(new URL(`/api/connect/${procedure}`, request.url), {
    method: "POST",
    headers,
    body: JSON.stringify(body),
  });
  const res = await proxyConnect(call, procedure);
  const text = await res.text();
  return { ok: res.ok, status: res.status, body: text ? JSON.parse(text) : {}, cookies: res.headers.getSetCookie() };
}
