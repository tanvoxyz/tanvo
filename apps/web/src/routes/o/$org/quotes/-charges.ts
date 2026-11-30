// The charge overrides of a quoted plan: the plan's charge settings as the
// quote's JSON (camelCase keys, as Lago's quote editor writes them), and the
// form's edits of a charge read back from it.
import { isFieldSet, type JsonObject, type JsonValue } from "@bufbuild/protobuf";
import {
  type Charge,
  ChargeModel,
  type ChargeProperties,
  PercentagePropertiesSchema,
} from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import {
  type FixedCharge,
  FixedChargeModel,
  type FixedChargeProperties,
} from "@tanvo/proto/tanvo/catalog/v1/fixed_charge_pb";
import type { Plan } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import type { ChargeEdit, FixedEdit } from "../subscriptions/-form.tsx";
import { fromCents, type PlanItem } from "./-items.ts";

/** A negotiated charge of a quoted plan, named by its billable metric. */
export type ChargeOverrideJson = {
  billableMetricCode: string;
  chargeModel?: string;
  properties?: JsonObject;
  minAmountCents?: number;
  invoiceDisplayName?: string;
};

/** A negotiated fixed charge of a quoted plan, named by its add-on. */
export type FixedChargeOverrideJson = {
  addOnCode: string;
  units?: string;
  properties?: JsonObject;
  invoiceDisplayName?: string;
};

/** The charge of a plan when the quote was written, matched at execution. */
export type ChargeSnapshot = { id: string; billableMetric: { code: string }; chargeModel: string };

/** The fixed charge of a plan when the quote was written, matched at execution. */
export type FixedChargeSnapshot = { id: string; addOn: { code: string }; chargeModel: string };

/** A charge model as the API's snake_case name, such as graduated_percentage. */
export const chargeModelName = (m: ChargeModel) => (ChargeModel[m] ?? "unspecified").toLowerCase();

/** A fixed charge model as the API's snake_case name, such as volume. */
export const fixedChargeModelName = (m: FixedChargeModel) => (FixedChargeModel[m] ?? "unspecified").toLowerCase();

/** A range bound as a JSON number; the open end is null. */
const bound = (s: string): JsonValue => (s === "" ? null : Number(s));

/** A range bound of the JSON as text; null is the open end. */
const boundText = (v: unknown) => (v === null || v === undefined ? "" : String(v));

/** Charge properties as the quote's JSON, the shape the API's charge properties take in camelCase. */
export function propertiesJson(p: Pick<ChargeProperties, "grouping"> & { model: PriceModel }): JsonObject {
  const out: JsonObject = {};
  const put = (key: string, v: string) => {
    if (v !== "") out[key] = v;
  };
  const m = p.model;
  switch (m.case) {
    case "standard":
      put("amount", m.value.amount);
      break;
    case "package":
      put("amount", m.value.amount);
      out.packageSize = Number(m.value.packageSize);
      out.freeUnits = Number(m.value.freeUnits);
      break;
    case "percentage":
      put("rate", m.value.rate);
      put("fixedAmount", m.value.fixedAmount);
      if (isFieldSet(m.value, PercentagePropertiesSchema.field.freeUnitsPerEvents)) {
        out.freeUnitsPerEvents = Number(m.value.freeUnitsPerEvents);
      }
      put("freeUnitsPerTotalAggregation", m.value.freeUnitsPerTotalAggregation);
      put("perTransactionMinAmount", m.value.perTransactionMinAmount);
      put("perTransactionMaxAmount", m.value.perTransactionMaxAmount);
      break;
    case "graduated":
    case "volume":
      out[m.case === "graduated" ? "graduatedRanges" : "volumeRanges"] = m.value.ranges.map((r) => ({
        fromValue: bound(r.fromValue),
        toValue: bound(r.toValue),
        perUnitAmount: r.perUnitAmount,
        flatAmount: r.flatAmount,
      }));
      break;
    case "graduatedPercentage":
      out.graduatedPercentageRanges = m.value.ranges.map((r) => ({
        fromValue: bound(r.fromValue),
        toValue: bound(r.toValue),
        rate: r.rate,
        flatAmount: r.flatAmount,
      }));
      break;
  }
  const g = p.grouping;
  if (g?.pricingGroupKeys.length) out.pricingGroupKeys = [...g.pricingGroupKeys];
  if (g?.presentationGroupKeys.length) {
    out.presentationGroupKeys = g.presentationGroupKeys.map((k) => ({
      value: k.value,
      options: { displayInInvoice: k.displayInInvoice },
    }));
  }
  return out;
}

/** A JSON value as text, empty when absent. */
const text = (v: unknown) => (v === null || v === undefined ? "" : String(v));

/** The value when it differs from the plan's, else undefined (the form keeps the plan's). */
const differs = (v: unknown, plan: string) => {
  const s = text(v);
  return s !== "" && s !== plan ? s : undefined;
};

/** The prices of a charge's or fixed charge's model. */
type PriceModel = ChargeProperties["model"] | FixedChargeProperties["model"];

/**
 * The price edits read back from overridden properties: the values that
 * differ from the plan's. Ranges are read only when the override has as
 * many, with the same bounds, as the plan.
 */
function priceEditOf(m: PriceModel | undefined, props: JsonObject | undefined): ChargeEdit {
  const e: ChargeEdit = {};
  const p = (props ?? {}) as Record<string, unknown>;
  switch (m?.case) {
    case "standard":
      e.amount = differs(p.amount, m.value.amount);
      break;
    case "package":
      e.amount = differs(p.amount, m.value.amount);
      e.packageSize = differs(p.packageSize, String(m.value.packageSize));
      e.freeUnits = differs(p.freeUnits, String(m.value.freeUnits));
      break;
    case "percentage":
      e.rate = differs(p.rate, m.value.rate);
      e.fixedAmount = differs(p.fixedAmount, m.value.fixedAmount);
      break;
    case "graduated":
    case "volume":
    case "graduatedPercentage": {
      const key =
        m.case === "graduated" ? "graduatedRanges" : m.case === "volume" ? "volumeRanges" : "graduatedPercentageRanges";
      const rs = Array.isArray(p[key]) ? (p[key] as Record<string, unknown>[]) : [];
      const plan = m.value.ranges;
      if (rs.length === plan.length) {
        const edited = plan.map((r, i) => {
          const x = rs[i]!;
          const perUnit = "perUnitAmount" in r ? r.perUnitAmount : r.rate;
          return {
            perUnit: differs("perUnitAmount" in r ? x.perUnitAmount : x.rate, perUnit) ?? "",
            flat: differs(x.flatAmount, r.flatAmount) ?? "",
            same: boundText(x.fromValue) === r.fromValue && boundText(x.toValue) === r.toValue,
          };
        });
        if (edited.every((r) => r.same) && edited.some((r) => r.perUnit || r.flat)) {
          e.ranges = edited.map(({ perUnit, flat }) => ({ perUnit, flat }));
        }
      }
      break;
    }
  }
  return e;
}

/** e without its undefined fields. */
function compact<T extends object>(e: T): T {
  for (const k of Object.keys(e) as (keyof T)[]) if (e[k] === undefined) delete e[k];
  return e;
}

/**
 * The form's edits of a charge read back from its override: the values that
 * differ from the plan's charge.
 */
export function chargeEditOf(c: Charge, o: ChargeOverrideJson, currency: string): ChargeEdit {
  const e: ChargeEdit = priceEditOf(c.properties?.model, o.properties);
  if (o.invoiceDisplayName && o.invoiceDisplayName !== c.invoiceDisplayName) e.name = o.invoiceDisplayName;
  if (o.minAmountCents !== undefined) e.minAmount = fromCents(o.minAmountCents, currency);
  return compact(e);
}

/**
 * The form's edits of a fixed charge read back from its override: the
 * values that differ from the plan's fixed charge.
 */
export function fixedEditOf(c: FixedCharge, o: FixedChargeOverrideJson): FixedEdit {
  const { amount, ranges } = priceEditOf(c.properties?.model, o.properties);
  const e: FixedEdit = { amount, ranges };
  if (o.units !== undefined && o.units !== c.units) e.units = o.units;
  if (o.invoiceDisplayName && o.invoiceDisplayName !== c.invoiceDisplayName) e.name = o.invoiceDisplayName;
  return compact(e);
}

/**
 * The form's edits of a quoted plan's charges, by charge ID, read back from
 * the item: each override names its charge by code, and the item's snapshot
 * gives the charge of the code. Overrides of charges no longer in the plan
 * are left out.
 */
export function editsOf(
  plan: Plan,
  item: PlanItem,
  currency: string,
): { charges: Record<string, ChargeEdit>; fixedCharges: Record<string, FixedEdit> } {
  const charges: Record<string, ChargeEdit> = {};
  for (const o of item.overrides?.charges ?? []) {
    const id = item.payload.charges?.find((s) => s.billableMetric.code === o.billableMetricCode)?.id;
    const c = plan.charges.find((x) => x.id === id);
    if (c) charges[c.id] = chargeEditOf(c, o, currency);
  }
  const fixedCharges: Record<string, FixedEdit> = {};
  for (const o of item.overrides?.fixedCharges ?? []) {
    const id = item.payload.fixedCharges?.find((s) => s.addOn.code === o.addOnCode)?.id;
    const c = plan.fixedCharges.find((x) => x.id === id);
    if (c) fixedCharges[c.id] = fixedEditOf(c, o);
  }
  return { charges, fixedCharges };
}
