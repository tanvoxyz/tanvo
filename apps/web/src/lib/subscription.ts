// Dates of subscriptions, shared by the console and the customer portal.
import type { Subscription } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { dateOf } from "./proto.ts";

/**
 * When s next bills: the end of its current period, when the period's
 * invoice is issued, unless a change is scheduled earlier.
 */
export function nextBilling(s: Subscription): Date | undefined {
  const end = dateOf(s.currentPeriodEndedAt);
  const change = dateOf(s.nextBillingAt);
  return change && (!end || change < end) ? change : end;
}

/** The last instant of a period ending (exclusively) at end, to show the period's last day. */
export function lastInstant(end: Date): Date {
  return new Date(end.getTime() - 1);
}
