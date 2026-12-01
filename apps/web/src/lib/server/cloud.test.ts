import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { capabilities, organizationBase, resetCloudCache, selfHosted, upstreamFor } from "./cloud.ts";

const orgs = {
  organizations: [
    { id: "o-fra", name: "Acme", slug: "acme", region: { code: "fra", endpoint: "https://fra.tanvo.cloud/" } },
    { id: "o-sin", name: "Initech", slug: "initech", region: { code: "sin", endpoint: "https://sin.tanvo.cloud" } },
  ],
};

/** Stubs fetch with the control plane, recording the calls. */
function controlPlane(calls: string[]) {
  vi.stubGlobal("fetch", async (input: string, init?: RequestInit) => {
    calls.push(`${input} ${(init?.headers as Record<string, string>).authorization}`);
    if (input.endsWith("/ListOrganizations")) return Response.json(orgs);
    if (input.endsWith("/GetCapabilities")) {
      return Response.json({
        regions: [{ code: "fra", city: "Frankfurt", endpoint: "https://fra", home: true }],
        billing: true,
      });
    }
    return Response.json({ code: "not_found" }, { status: 404 });
  });
}

describe("self-hosted", () => {
  beforeEach(() => {
    resetCloudCache();
    vi.stubEnv("TANVO_CLOUD_URL", "");
    vi.stubEnv("TANVO_API_URL", "http://api:8080");
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("has no capabilities and sends everything to the API server", async () => {
    const calls: string[] = [];
    controlPlane(calls);
    expect(await capabilities("t")).toEqual(selfHosted);
    expect(await upstreamFor("tanvo.cloud.v1.AccountService/ListOrganizations", "t", null)).toBe("http://api:8080");
    expect(await upstreamFor("tanvo.customer.v1.CustomerService/ListCustomers", "t", "o-fra")).toBe("http://api:8080");
    expect(calls).toEqual([]);
  });
});

describe("Tanvo Cloud", () => {
  beforeEach(() => {
    resetCloudCache();
    vi.stubEnv("TANVO_CLOUD_URL", "https://cloud.tanvo.internal/");
    vi.stubEnv("TANVO_API_URL", "https://fra.tanvo.cloud");
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it.each([
    ["the member's account", "tanvo.cloud.v1.AccountService/ListOrganizations", null, "https://cloud.tanvo.internal"],
    ["identity", "tanvo.access.v1.AuthService/GetCurrentUser", null, "https://fra.tanvo.cloud"],
    [
      "an organization in another region",
      "tanvo.customer.v1.CustomerService/ListCustomers",
      "o-sin",
      "https://sin.tanvo.cloud",
    ],
    [
      "an organization in the home region",
      "tanvo.customer.v1.CustomerService/ListCustomers",
      "o-fra",
      "https://fra.tanvo.cloud",
    ],
    [
      "an unknown organization",
      "tanvo.customer.v1.CustomerService/ListCustomers",
      "o-unknown",
      "https://fra.tanvo.cloud",
    ],
  ])("routes %s", async (_, procedure, org, want) => {
    controlPlane([]);
    expect(await upstreamFor(procedure, "t", org)).toBe(want);
  });

  it("keeps the endpoints for a minute", async () => {
    const calls: string[] = [];
    controlPlane(calls);
    expect(await organizationBase("t", "o-sin", 0)).toBe("https://sin.tanvo.cloud");
    expect(await organizationBase("t", "o-fra", 1_000)).toBe("https://fra.tanvo.cloud");
    expect(calls).toEqual(["https://cloud.tanvo.internal/tanvo.cloud.v1.AccountService/ListOrganizations Bearer t"]);
    await organizationBase("t", "o-sin", 61_000);
    expect(calls.length).toBe(2);
  });

  it("reads the capabilities of a signed-in member, and none before sign-in", async () => {
    const calls: string[] = [];
    controlPlane(calls);
    expect(await capabilities(undefined, 0)).toEqual({ cloud: true, regions: [], billing: false });
    const got = await capabilities("t", 0);
    expect(got).toEqual({
      cloud: true,
      regions: [{ code: "fra", city: "Frankfurt", endpoint: "https://fra", home: true }],
      billing: true,
    });
    expect(await capabilities(undefined, 1_000)).toBe(got);
    expect(calls.length).toBe(1);
  });
});
