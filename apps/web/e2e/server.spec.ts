import { expect, test } from "@playwright/test";

test.describe("pages served without the API", () => {
  for (const path of ["/sign-in", "/sign-up", "/forgot-password"]) {
    test(path, async ({ request }) => {
      const res = await request.get(path);
      expect(res.status()).toBe(200);
      const html = await res.text();
      expect(html).toContain("<form");
      expect(html).toContain('type="email"');
    });
  }

  test("the language of the browser", async ({ request }) => {
    const res = await request.get("/sign-in", { headers: { "accept-language": "zh-TW,zh;q=0.9" } });
    expect(await res.text()).toContain('lang="zh-Hant"');
  });

  test("an unknown page", async ({ request }) => {
    const res = await request.get("/no-such-page");
    expect(res.status()).toBe(404);
  });

  test("a page needing the API says it is unreachable", async ({ request }) => {
    const res = await request.get("/o/01a17c5c-6e1b-796e-b679-1a96ddd6e67d");
    expect(await res.text()).toContain("the API server is unreachable");
  });
});

test.describe("documentation", () => {
  test("redirects to English", async ({ request }) => {
    const res = await request.get("/docs", { maxRedirects: 0 });
    expect(res.status()).toBe(307);
    expect(res.headers().location).toMatch(/\/docs\/en$/);
  });

  for (const lang of ["en", "zh-Hans", "zh-Hant"]) {
    for (const page of ["", "/quickstart", "/concepts"]) {
      test(`/docs/${lang}${page}`, async ({ request }) => {
        const res = await request.get(`/docs/${lang}${page}`);
        expect(res.status()).toBe(200);
        expect(await res.text()).toContain("<article");
      });
    }
  }

  test("an unknown language", async ({ request }) => {
    const res = await request.get("/docs/fr/quickstart");
    expect(res.status()).toBe(404);
  });
});

test.describe("Connect proxy", () => {
  const listCustomers = "/api/connect/tanvo.customer.v1.CustomerService/ListCustomers";

  test("answers an unreachable API server as unavailable", async ({ request }) => {
    const res = await request.post(listCustomers, { data: {}, headers: { "connect-protocol-version": "1" } });
    expect(res.status()).toBe(503);
    expect(await res.json()).toMatchObject({ code: "unavailable" });
  });

  test("refuses cross-site calls", async ({ request }) => {
    const res = await request.post(listCustomers, { data: {}, headers: { origin: "https://evil.example" } });
    expect(res.status()).toBe(403);
    expect(await res.json()).toMatchObject({ code: "permission_denied" });
  });

  test("refuses the Data API without a session", async ({ request }) => {
    const res = await request.post("/api/connect/tanvo.dataapi.v1.DataApiService/GetUsage", {
      data: {},
      headers: { "x-tanvo-organization": "01a17c5c-6e1b-796e-b679-1a96ddd6e67d" },
    });
    expect(res.status()).toBe(401);
  });
});

test("fingerprinted assets are immutable", async ({ request }) => {
  const html = await (await request.get("/sign-in")).text();
  const asset = html.match(/\/assets\/[^"]+\.css/)?.[0];
  expect(asset).toBeTruthy();
  const res = await request.get(asset as string);
  expect(res.status()).toBe(200);
  expect(res.headers()["cache-control"]).toContain("immutable");
});
