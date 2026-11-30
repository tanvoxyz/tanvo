import { create } from "@bufbuild/protobuf";
import { PortalPlanSchema } from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { describe, expect, it } from "vitest";
import { subscriptionName } from "./-lib.tsx";

describe("subscriptionName", () => {
  // lago front components/customerPortal/usage/UsageSubscriptionItem.tsx itemName
  const plan = create(PortalPlanSchema, { name: "Premium", invoiceDisplayName: "Premium plan" });
  it.each([
    ["its own name", { name: "Team", externalId: "sub_1" }, plan, "Team"],
    ["the plan's invoice name", { name: "", externalId: "sub_1" }, plan, "Premium plan"],
    ["the plan's name", { name: "", externalId: "sub_1" }, create(PortalPlanSchema, { name: "Premium" }), "Premium"],
    ["the external ID", { name: "", externalId: "sub_1" }, undefined, "sub_1"],
  ])("uses %s", (_, s, p, want) => {
    expect(subscriptionName(s, p)).toBe(want);
  });
});
