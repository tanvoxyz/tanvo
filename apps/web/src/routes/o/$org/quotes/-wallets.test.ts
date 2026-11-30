import { Interval } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { describe, expect, it } from "vitest";
import type { RuleEdit } from "../customers/$customerId/-wallet.tsx";
import { ruleEditOf, ruleJson } from "./-wallets.ts";

const base: RuleEdit = {
  key: 1,
  id: "",
  trigger: "interval",
  interval: Interval.SEMIANNUAL,
  thresholdCredits: "",
  method: "fixed",
  paidCredits: "10",
  grantedCredits: "",
  targetOngoingBalance: "",
  grantsTargetTopUp: false,
  invoiceRequiresSuccessfulPayment: true,
  startedAt: "2026-12-01",
  expiresAt: "",
  transactionName: " Top-up ",
};

describe("ruleJson", () => {
  // lago api app/services/orders/subscription_creation/execute_service.rb:293
  // reads these keys of a quoted wallet's recurring rules.
  it.each<[string, RuleEdit, object]>([
    [
      "an interval rule of fixed credits",
      base,
      {
        trigger: "interval",
        interval: "semiannual",
        method: "fixed",
        paidCredits: "10",
        invoiceRequiresSuccessfulPayment: true,
        startedAt: "2026-12-01T00:00:00Z",
        transactionName: "Top-up",
      },
    ],
    [
      "a threshold rule to a target balance",
      {
        ...base,
        trigger: "threshold",
        thresholdCredits: "5",
        method: "target",
        targetOngoingBalance: "50",
        grantsTargetTopUp: true,
        invoiceRequiresSuccessfulPayment: false,
        startedAt: "",
        expiresAt: "2027-01-31",
        transactionName: "",
      },
      {
        trigger: "threshold",
        thresholdCredits: "5",
        method: "target",
        targetOngoingBalance: "50",
        grantsTargetTopUp: true,
        expirationAt: "2027-01-31T23:59:59Z",
      },
    ],
  ])("writes %s", (_, r, want) => {
    expect(JSON.parse(JSON.stringify(ruleJson(r)))).toEqual(want);
  });

  it("reads back what it writes", () => {
    const r = { ...base, transactionName: "Top-up" };
    expect(ruleEditOf(ruleJson(r), 1)).toEqual(r);
  });
});
