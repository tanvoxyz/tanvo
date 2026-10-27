// One-line summaries of prices, for the plan overview and rate cards.
import type { ChargeProperties } from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import type { FixedChargeProperties } from "@tanvo/proto/tanvo/catalog/v1/fixed_charge_pb";
import { useFormat, useT } from "@tanvo/ui/i18n";

/** A function summarizing prices: "€0.10 per unit", "3 tiers", "2.5 %". */
export function usePriceSummary() {
  const t = useT();
  const f = useFormat();
  return (p: ChargeProperties | FixedChargeProperties | undefined, currency: string): string => {
    const m = p?.model;
    const money = (a: string) => (a ? f.money(a, currency) : "—");
    switch (m?.case) {
      case "standard":
        return t("plans.summary.perUnit", { price: money(m.value.amount) });
      case "package":
        return t("plans.summary.package", { price: money(m.value.amount), size: String(m.value.packageSize) });
      case "percentage":
        return t("plans.summary.percentage", { rate: f.number(m.value.rate || "0") });
      case "graduated":
      case "volume":
      case "graduatedPercentage":
        return t("plans.summary.tiers", { count: m.value.ranges.length });
      case "dynamic":
        return t("plans.summary.dynamic");
      default:
        return "—";
    }
  };
}
