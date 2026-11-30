// The billing items of a quote version: what the deal sells, kept as the
// JSON object the API stores (camelCase keys, amounts in the currency's
// minor unit), and the conversions between them and the form's text.
import type { JsonObject } from "@bufbuild/protobuf";
import { OrderType } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import type { ChargeOverrideJson, ChargeSnapshot, FixedChargeOverrideJson, FixedChargeSnapshot } from "./-charges.ts";
import type { WalletRuleJson } from "./-wallets.ts";

/** A quoted plan: the subscription it creates or the plan an amendment moves to. */
export type PlanItem = {
  id: string;
  localId?: string;
  type: "plan";
  payload: {
    code: string;
    subscriptionExternalId?: string;
    subscriptionName?: string;
    billingTime?: "calendar" | "anniversary";
    startDate?: string;
    endDate?: string;
    /** The plan's charges when the quote was written, which the overrides name. */
    charges?: ChargeSnapshot[];
    /** The plan's fixed charges when the quote was written. */
    fixedCharges?: FixedChargeSnapshot[];
  };
  overrides?: {
    amountCents?: number;
    amountCurrency?: string;
    invoiceDisplayName?: string;
    trialPeriod?: number;
    minimumCommitment?: { amountCents?: number; invoiceDisplayName?: string };
    charges?: ChargeOverrideJson[];
    fixedCharges?: FixedChargeOverrideJson[];
  };
};

/** A quoted coupon, applied to the customer at execution. */
export type CouponItem = {
  id: string;
  localId: string;
  type: "coupon";
  payload: {
    code: string;
    name?: string;
    type: "fixed_amount" | "percentage";
    amountCents?: number;
    currency?: string;
    percentageRate?: number;
    frequency?: "once" | "recurring" | "forever";
    frequencyDuration?: number;
  };
  overrides?: {
    amountCents?: number;
    amountCurrency?: string;
    percentageRate?: number;
    frequency?: "once" | "recurring" | "forever";
    frequencyDuration?: number;
  };
};

/** A quoted wallet credit: a wallet created with credits at execution. */
export type WalletItem = {
  localId: string;
  type: "wallet_credit";
  payload: {
    name?: string;
    paidCredits: string;
    grantedCredits: string;
    rateAmount: string;
    currency?: string;
    expirationAt?: string;
    /** The wallet's recurring top-up rules. */
    recurringTransactionRules?: WalletRuleJson[];
  };
};

/** A quoted add-on, invoiced once by a one-off order. */
export type AddOnItem = {
  id: string;
  localId: string;
  type: "add_on";
  payload: {
    code: string;
    name?: string;
    units: number;
    unitAmountCents: number;
    totalAmountCents: number;
    description?: string;
    invoiceDisplayName?: string;
    fromDatetime?: string;
    toDatetime?: string;
  };
  overrides?: {
    description?: string;
    invoiceDisplayName?: string;
    units?: number;
    unitAmountCents?: number;
    totalAmountCents?: number;
    fromDatetime?: string;
    toDatetime?: string;
  };
};

/** The billing items of a version. */
export type Items = {
  plans?: PlanItem[];
  coupons?: CouponItem[];
  walletCredits?: WalletItem[];
  addOns?: AddOnItem[];
};

/** The items of a version's billing_items, empty when unset. */
export function itemsOf(json: JsonObject | undefined): Items {
  return (json ?? {}) as unknown as Items;
}

/** The billing_items of items, keeping only the lists the order type takes. */
export function jsonOf(items: Items, type: OrderType): JsonObject {
  const out: Items =
    type === OrderType.ONE_OFF
      ? { addOns: items.addOns ?? [] }
      : { plans: items.plans ?? [], coupons: items.coupons ?? [], walletCredits: items.walletCredits ?? [] };
  return JSON.parse(JSON.stringify(out)) as JsonObject;
}

/** The number of items sold. */
export function itemCount(items: Items): number {
  return (
    (items.plans?.length ?? 0) +
    (items.coupons?.length ?? 0) +
    (items.walletCredits?.length ?? 0) +
    (items.addOns?.length ?? 0)
  );
}

/** A new local ID: the stable key of an item, reused by retries of the execution. */
export const localId = () => crypto.randomUUID();

/** The number of decimals of a currency's minor unit (2 for USD, 0 for JPY). */
export function minorDigits(currency: string | undefined): number {
  if (!currency) return 2;
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    return 2;
  }
}

const DECIMAL = /^\d+(\.\d+)?$/;

/** A decimal amount as an integer in the currency's minor unit; undefined when blank or not exact. */
export function toCents(text: string, currency: string | undefined): number | undefined {
  const s = text.trim();
  if (!DECIMAL.test(s)) return undefined;
  const digits = minorDigits(currency);
  const [int, frac = ""] = s.split(".");
  if (frac.replace(/0+$/, "").length > digits) return undefined;
  const cents = BigInt(int + frac.padEnd(digits, "0").slice(0, digits));
  return cents > BigInt(Number.MAX_SAFE_INTEGER) ? undefined : Number(cents);
}

/** An amount in the currency's minor unit as a decimal string; empty when unset. */
export function fromCents(cents: number | undefined, currency: string | undefined): string {
  if (cents === undefined || cents === null || !Number.isFinite(cents)) return "";
  const digits = minorDigits(currency);
  const s = String(Math.trunc(cents)).padStart(digits + 1, "0");
  return digits ? `${s.slice(0, -digits)}.${s.slice(-digits)}` : s;
}

/** True when text is blank or a decimal amount the currency can hold exactly. */
export const centsValid = (text: string, currency: string | undefined) =>
  !text.trim() || toCents(text, currency) !== undefined;

/** True when text is a non-negative decimal. */
export const isDecimalText = (text: string) => DECIMAL.test(text.trim());

/** True when text is blank or a positive whole number. */
export const isCountText = (text: string) => !text.trim() || /^[1-9]\d*$/.test(text.trim());

/** A YYYY-MM-DD day as an ISO instant at the start of the day in UTC; undefined when blank. */
export const dayStart = (d: string) => (d ? `${d}T00:00:00Z` : undefined);

/** A YYYY-MM-DD day as an ISO instant at the end of the day in UTC; undefined when blank. */
export const dayEnd = (d: string) => (d ? `${d}T23:59:59Z` : undefined);

/** The YYYY-MM-DD day of an ISO date or instant; empty when unset. */
export const dayOfIso = (s: string | undefined) => (s ? s.slice(0, 10) : "");

/** A blank string as undefined. */
export const opt = (s: string) => s.trim() || undefined;

/** The total of an add-on: units times the unit amount, in minor units. */
export function addOnTotal(units: number, unitAmountCents: number): number {
  return Math.round(units * unitAmountCents);
}

/** The effective value of an add-on's field: its override, else its payload's. */
export function addOnValue<K extends keyof AddOnItem["payload"] & keyof NonNullable<AddOnItem["overrides"]>>(
  a: AddOnItem,
  key: K,
): AddOnItem["payload"][K] {
  return (a.overrides?.[key] ?? a.payload[key]) as AddOnItem["payload"][K];
}

/** The total of a one-off quote, in minor units. */
export function oneOffTotal(items: Items): number {
  return (items.addOns ?? []).reduce((s, a) => s + (addOnValue(a, "totalAmountCents") ?? 0), 0);
}
