// Value helpers of the product catalog: product types, rate statuses,
// billing intervals and the values of product filters.
import { type ProductFilterValue, ProductType } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { BillingTiming, IntervalUnit, RateStatus } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import { ALL_VALUES } from "../plans/-lib.ts";

/** The product types, by key. */
export const productTypeKeys = ["metered", "fixed"] as const;

/** A product type key. */
export type ProductTypeKey = (typeof productTypeKeys)[number];

/** The key of a product type. */
export function productTypeKey(t: ProductType): ProductTypeKey {
  return t === ProductType.FIXED ? "fixed" : "metered";
}

/** The product type of a key. */
export function productTypeEnum(k: ProductTypeKey): ProductType {
  return k === "fixed" ? ProductType.FIXED : ProductType.METERED;
}

/** The units of a billing interval, by key. */
export const intervalUnitKeys = ["day", "week", "month", "year"] as const;

/** An interval unit key. */
export type IntervalUnitKey = (typeof intervalUnitKeys)[number];

const units: Record<IntervalUnitKey, IntervalUnit> = {
  day: IntervalUnit.DAY,
  week: IntervalUnit.WEEK,
  month: IntervalUnit.MONTH,
  year: IntervalUnit.YEAR,
};

/** The interval unit of a key. */
export function intervalUnitEnum(k: IntervalUnitKey): IntervalUnit {
  return units[k];
}

/** The key of an interval unit; month when unset. */
export function intervalUnitKey(u: IntervalUnit | undefined): IntervalUnitKey {
  return intervalUnitKeys.find((k) => units[k] === u) ?? "month";
}

/** The key of a rate status. */
export function rateStatusKey(s: RateStatus): "pending" | "active" | "terminated" {
  return s === RateStatus.ACTIVE ? "active" : s === RateStatus.TERMINATED ? "terminated" : "pending";
}

/** Whether the rate card bills in advance. */
export function inAdvance(t: BillingTiming): boolean {
  return t === BillingTiming.ADVANCE;
}

/** The values of a product filter by key; a key alone holds ALL_VALUES. */
export function filterValuesOf(values: readonly ProductFilterValue[]): Record<string, string[]> {
  const out: Record<string, string[]> = {};
  for (const v of values) out[v.key] = [...(out[v.key] ?? []), v.value || ALL_VALUES];
  return out;
}

/** The product filter values of values by key, without empty keys. */
export function filterValuesList(values: Record<string, string[]>): { key: string; value?: string }[] {
  return Object.entries(values).flatMap(([key, vs]) =>
    vs.includes(ALL_VALUES) ? [{ key }] : vs.map((value) => ({ key, value })),
  );
}

/** Today in the browser's time zone, as YYYY-MM-DD. */
export function today(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** The YYYY-MM-DD day of an instant, in UTC. */
export function utcDay(d: Date | undefined): string {
  return d ? d.toISOString().slice(0, 10) : "";
}
