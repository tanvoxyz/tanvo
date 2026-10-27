import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchUpstream } from "./upstream.ts";

describe("fetchUpstream", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("answers an unreachable server with a Connect unavailable error", async () => {
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("fetch failed")));
    const res = await fetchUpstream("http://127.0.0.1:9/x");
    expect(res.status).toBe(503);
    expect(await res.json()).toEqual({ code: "unavailable", message: "the API server is unreachable" });
  });

  it("passes responses through", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(new Response("ok", { status: 418 })));
    const res = await fetchUpstream("http://api/x");
    expect(res.status).toBe(418);
  });

  it("rethrows an aborted call", async () => {
    const abort = new AbortController();
    abort.abort();
    vi.stubGlobal("fetch", () => Promise.reject(new DOMException("aborted", "AbortError")));
    await expect(fetchUpstream("http://api/x", { signal: abort.signal })).rejects.toThrow("aborted");
  });
});
