import { describe, expect, it } from "vitest";
import { accessMargin, clearSessionCookies, resolveAccess, sessionCookies } from "./access.ts";

const url = "https://app.tanvo.test/api/connect/x";

function request(cookie?: string): Request {
  return new Request(url, { headers: cookie ? { cookie } : {} });
}

function fetcher(status: number, body: unknown, calls: string[] = []): typeof fetch {
  return (async (input: string | URL | Request, init?: RequestInit) => {
    calls.push(`${input} ${init?.body}`);
    return Response.json(body, { status });
  }) as typeof fetch;
}

describe("resolveAccess", () => {
  it("uses the access cookie without refreshing", async () => {
    const calls: string[] = [];
    const got = await resolveAccess(request("tanvo_session=r; tanvo_access=a"), fetcher(200, {}, calls));
    expect(got).toEqual({ token: "a", refresh: "r", cookies: [] });
    expect(calls).toEqual([]);
  });

  it("has nothing without a session", async () => {
    const got = await resolveAccess(request(), fetcher(500, {}));
    expect(got).toEqual({ token: undefined, refresh: undefined, cookies: [] });
  });

  it("refreshes an expired access token", async () => {
    const calls: string[] = [];
    const expires = "2026-12-01T10:10:00Z";
    const got = await resolveAccess(
      request("tanvo_session=r"),
      fetcher(200, { session: { access_token: "new", access_token_expires_at: expires } }, calls),
    );
    expect(calls).toHaveLength(1);
    expect(calls[0]).toContain("AuthService/RefreshSession");
    expect(calls[0]).toContain('"refreshToken":"r"');
    expect(got.token).toBe("new");
    expect(got.cookies).toHaveLength(1);
    expect(got.cookies[0]).toContain("tanvo_access=new");
    expect(got.cookies[0]).toContain(new Date(Date.parse(expires) - accessMargin).toUTCString());
  });

  it("clears the cookies of a refused refresh", async () => {
    const got = await resolveAccess(request("tanvo_session=r"), fetcher(401, { code: "unauthenticated" }));
    expect(got.token).toBeUndefined();
    expect(got.cookies).toEqual(clearSessionCookies(request()));
  });

  it("keeps the cookies when the API is unavailable", async () => {
    const got = await resolveAccess(request("tanvo_session=r"), fetcher(503, { code: "unavailable" }));
    expect(got).toEqual({ refresh: "r", cookies: [] });
  });
});

describe("sessionCookies", () => {
  it("stores both tokens", () => {
    const got = sessionCookies(request(), {
      refreshToken: "r",
      accessToken: "a",
      expiresAt: new Date("2026-12-14T00:00:00Z"),
      accessTokenExpiresAt: new Date("2026-12-01T00:10:00Z"),
    });
    expect(got).toHaveLength(2);
    expect(got[0]).toMatch(/^tanvo_session=r;.*HttpOnly/);
    expect(got[1]).toMatch(/^tanvo_access=a;.*HttpOnly/);
  });
});
