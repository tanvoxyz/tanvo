// Helpers of the billable metric pages.
import { AggregationType, type BillableMetric, RoundingFunction } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { enumKey } from "~/lib/proto.ts";

/** The aggregation types, by their string key. */
export const aggregationKeys = ["count", "uniqueCount", "sum", "max", "latest", "weightedSum"] as const;
/** An aggregation type's key. */
export type AggregationKey = (typeof aggregationKeys)[number];

/** The rounding functions, by their string key. */
export const roundingKeys = ["round", "floor", "ceil"] as const;
/** A rounding function's key. */
export type RoundingKey = (typeof roundingKeys)[number];

/** A metric's aggregation key. */
export function aggregationKey(m: Pick<BillableMetric, "aggregationType">): AggregationKey {
  return enumKey(AggregationType, m.aggregationType) as AggregationKey;
}

/** A metric's rounding key, undefined without rounding. */
export function roundingKey(m: Pick<BillableMetric, "roundingFunction">): RoundingKey | undefined {
  return m.roundingFunction ? (enumKey(RoundingFunction, m.roundingFunction) as RoundingKey) : undefined;
}
