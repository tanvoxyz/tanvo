// The recurring rules of a quoted wallet credit: the console's wallet rule
// edits as the quote's JSON (camelCase keys, as Lago's quote schema takes
// them), and read back from it.
import { Interval } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import type { RuleEdit } from "../customers/$customerId/-wallet.tsx";
import { dayEnd, dayOfIso, dayStart } from "./-items.ts";

/** A recurring transaction rule of a quoted wallet, created with the wallet at execution. */
export type WalletRuleJson = {
  trigger: "interval" | "threshold";
  interval?: string;
  thresholdCredits?: string;
  method: "fixed" | "target";
  paidCredits?: string;
  grantedCredits?: string;
  targetOngoingBalance?: string;
  grantsTargetTopUp?: boolean;
  invoiceRequiresSuccessfulPayment?: boolean;
  startedAt?: string;
  expirationAt?: string;
  transactionName?: string;
};

/** An interval as the API's snake_case name, such as semiannual. */
const intervalName = (i: Interval) => (Interval[i] ?? "monthly").toLowerCase();

/** The interval of a snake_case name; monthly when unknown. */
const intervalOf = (s: string | undefined) =>
  (Object.values(Interval).find((v) => typeof v === "number" && intervalName(v) === s) as Interval | undefined) ??
  Interval.MONTHLY;

/** A form rule as the quote's JSON; the fields of the other trigger and method are left out. */
export function ruleJson(r: RuleEdit): WalletRuleJson {
  const threshold = r.trigger === "threshold";
  const target = r.method === "target";
  const opt = (s: string) => s.trim() || undefined;
  return {
    trigger: r.trigger,
    interval: threshold ? undefined : intervalName(r.interval),
    thresholdCredits: threshold ? r.thresholdCredits.trim() : undefined,
    method: r.method,
    paidCredits: target ? undefined : opt(r.paidCredits),
    grantedCredits: target ? undefined : opt(r.grantedCredits),
    targetOngoingBalance: target ? r.targetOngoingBalance.trim() : undefined,
    grantsTargetTopUp: target ? r.grantsTargetTopUp : undefined,
    invoiceRequiresSuccessfulPayment: r.invoiceRequiresSuccessfulPayment || undefined,
    startedAt: dayStart(r.startedAt),
    expirationAt: dayEnd(r.expiresAt),
    transactionName: opt(r.transactionName),
  };
}

/** A quoted rule as a form rule. */
export function ruleEditOf(j: WalletRuleJson, key: number): RuleEdit {
  return {
    key,
    id: "",
    trigger: j.trigger === "threshold" ? "threshold" : "interval",
    interval: intervalOf(j.interval),
    thresholdCredits: j.thresholdCredits ?? "",
    method: j.method === "target" ? "target" : "fixed",
    paidCredits: j.paidCredits ?? "",
    grantedCredits: j.grantedCredits ?? "",
    targetOngoingBalance: j.targetOngoingBalance ?? "",
    grantsTargetTopUp: j.grantsTargetTopUp ?? false,
    invoiceRequiresSuccessfulPayment: j.invoiceRequiresSuccessfulPayment ?? false,
    startedAt: dayOfIso(j.startedAt),
    expiresAt: dayOfIso(j.expirationAt),
    transactionName: j.transactionName ?? "",
  };
}
