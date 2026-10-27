import { describe, expect, it } from "vitest";
import { isDataApi, TokenCache } from "./dataapi.ts";

describe("isDataApi", () => {
  it.each([
    ["tanvo.dataapi.v1.DataApiService/GetUsage", true],
    ["tanvo.analytics.v1.AnalyticsService/GetMrr", false],
    ["tanvo.dataapi.v1.DataApiServiceX/GetUsage", false],
  ])("%s", (procedure, want) => {
    expect(isDataApi(procedure)).toBe(want);
  });
});

describe("TokenCache", () => {
  const now = 1_000_000;

  it("returns a token until a minute before it expires", () => {
    const cache = new TokenCache();
    cache.set("k", "t", now + 120_000);
    expect(cache.get("k", now)).toBe("t");
    expect(cache.get("k", now + 59_999)).toBe("t");
    expect(cache.get("k", now + 60_000)).toBeUndefined();
    // An expired entry is dropped, not only hidden.
    expect(cache.get("k", now)).toBeUndefined();
  });

  it("drops the oldest entry past its limit", () => {
    const cache = new TokenCache();
    for (let i = 0; i <= 1000; i++) cache.set(`k${i}`, `t${i}`, now + 600_000);
    expect(cache.get("k0", now)).toBeUndefined();
    expect(cache.get("k1", now)).toBe("t1");
    expect(cache.get("k1000", now)).toBe("t1000");
  });

  it("counts a renewed key as the newest", () => {
    const cache = new TokenCache();
    for (let i = 0; i < 1000; i++) cache.set(`k${i}`, `t${i}`, now + 600_000);
    cache.set("k0", "renewed", now + 600_000);
    cache.set("k1000", "t1000", now + 600_000);
    expect(cache.get("k0", now)).toBe("renewed");
    expect(cache.get("k1", now)).toBeUndefined();
  });
});
