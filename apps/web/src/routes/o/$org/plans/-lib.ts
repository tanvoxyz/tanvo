// The plan form's values, their conversion from and to the API's messages,
// and the rules that say which charge options go together.
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import {
  type Charge,
  type ChargeFilter,
  ChargeModel,
  type ChargeProperties,
  type ChargePropertiesSchema,
  RegroupPaidFees,
} from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import type { Entitlement } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import {
  type FixedCharge,
  FixedChargeModel,
  type FixedChargeProperties,
} from "@tanvo/proto/tanvo/catalog/v1/fixed_charge_pb";
import { CommitmentType, type Plan, PlanSchema } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Interval } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { enumKey } from "~/lib/proto.ts";
import type { AggregationKey } from "../billable-metrics/-lib.ts";
import { changedPaths, DECIMAL, INTEGER, str } from "./-kit.tsx";

/** The billing intervals, by their string key. */
export const intervalKeys = ["weekly", "monthly", "quarterly", "semiannual", "yearly"] as const;
/** A billing interval's key. */
export type IntervalKey = (typeof intervalKeys)[number];

const intervalOf: Record<IntervalKey, Interval> = {
  weekly: Interval.WEEKLY,
  monthly: Interval.MONTHLY,
  quarterly: Interval.QUARTERLY,
  semiannual: Interval.SEMIANNUAL,
  yearly: Interval.YEARLY,
};

/** A plan's interval key. */
export function intervalKey(i: Interval): IntervalKey {
  return enumKey(Interval, i) as IntervalKey;
}

/** The intervals on which usage and fixed charges may be billed monthly. */
export const longIntervals: readonly IntervalKey[] = ["semiannual", "yearly"];

/** The charge models, by their string key (the properties' oneof case). */
export const chargeModelKeys = [
  "standard",
  "graduated",
  "package",
  "volume",
  "percentage",
  "graduatedPercentage",
  "dynamic",
] as const;
/** A charge model's key. */
export type ChargeModelKey = (typeof chargeModelKeys)[number];
/** The models of a fixed charge. */
export const fixedModelKeys = ["standard", "graduated", "volume"] as const;
/** A fixed charge model's key. */
export type FixedModelKey = (typeof fixedModelKeys)[number];

const chargeModelOf: Record<ChargeModelKey, ChargeModel> = {
  standard: ChargeModel.STANDARD,
  graduated: ChargeModel.GRADUATED,
  package: ChargeModel.PACKAGE,
  volume: ChargeModel.VOLUME,
  percentage: ChargeModel.PERCENTAGE,
  graduatedPercentage: ChargeModel.GRADUATED_PERCENTAGE,
  dynamic: ChargeModel.DYNAMIC,
};

const fixedModelOf: Record<FixedModelKey, FixedChargeModel> = {
  standard: FixedChargeModel.STANDARD,
  graduated: FixedChargeModel.GRADUATED,
  volume: FixedChargeModel.VOLUME,
};

/** The enum value of a charge model key. */
export function chargeModelEnum(k: ChargeModelKey): ChargeModel {
  return chargeModelOf[k];
}

/** A charge model's key. */
export function chargeModelKey(m: ChargeModel): ChargeModelKey {
  return enumKey(ChargeModel, m) as ChargeModelKey;
}

/** A fixed charge model's key. */
export function fixedModelKey(m: FixedChargeModel): FixedModelKey {
  return enumKey(FixedChargeModel, m) as FixedModelKey;
}

/** The value of a filter key matching every value. */
export const ALL_VALUES = "__ALL_FILTER_VALUES__";

// ---- Properties -------------------------------------------------------

/** One tier of a graduated or volume model; it starts where the previous ends. */
export type RangeValues = { to: string; perUnit: string; flat: string };
/** One tier of a graduated percentage model. */
export type PercentageRangeValues = { to: string; rate: string; flat: string };

/** The prices of every model, of which the charge's model uses some. */
export type PropertiesValues = {
  amount: string;
  packageSize: string;
  freeUnits: string;
  rate: string;
  fixedAmount: string;
  freeUnitsPerEvents: string;
  freeUnitsPerTotalAggregation: string;
  perTransactionMin: string;
  perTransactionMax: string;
  ranges: RangeValues[];
  percentageRanges: PercentageRangeValues[];
  pricingGroupKeys: string[];
  presentationGroupKeys: { value: string; displayInInvoice: boolean }[];
};

/** The default tiers of a new graduated or volume model. */
export function defaultRanges(): RangeValues[] {
  return [
    { to: "100", perUnit: "", flat: "0" },
    { to: "", perUnit: "", flat: "0" },
  ];
}

/** The default tiers of a new graduated percentage model. */
export function defaultPercentageRanges(): PercentageRangeValues[] {
  return [
    { to: "1000", rate: "", flat: "0" },
    { to: "", rate: "", flat: "0" },
  ];
}

/** The form values of a charge's properties. */
export function propertiesValues(p?: ChargeProperties | FixedChargeProperties): PropertiesValues {
  const v: PropertiesValues = {
    amount: "",
    packageSize: "",
    freeUnits: "",
    rate: "",
    fixedAmount: "",
    freeUnitsPerEvents: "",
    freeUnitsPerTotalAggregation: "",
    perTransactionMin: "",
    perTransactionMax: "",
    ranges: defaultRanges(),
    percentageRanges: defaultPercentageRanges(),
    pricingGroupKeys: [],
    presentationGroupKeys: [],
  };
  const m = p?.model;
  switch (m?.case) {
    case "standard":
      v.amount = m.value.amount;
      break;
    case "package":
      v.amount = m.value.amount;
      v.packageSize = String(m.value.packageSize);
      v.freeUnits = m.value.freeUnits ? String(m.value.freeUnits) : "";
      break;
    case "percentage":
      v.rate = m.value.rate;
      v.fixedAmount = m.value.fixedAmount;
      v.freeUnitsPerEvents = m.value.freeUnitsPerEvents ? String(m.value.freeUnitsPerEvents) : "";
      v.freeUnitsPerTotalAggregation = m.value.freeUnitsPerTotalAggregation;
      v.perTransactionMin = m.value.perTransactionMinAmount;
      v.perTransactionMax = m.value.perTransactionMaxAmount;
      break;
    case "graduated":
    case "volume":
      if (m.value.ranges.length)
        v.ranges = m.value.ranges.map((r) => ({ to: r.toValue, perUnit: r.perUnitAmount, flat: r.flatAmount }));
      break;
    case "graduatedPercentage":
      if (m.value.ranges.length)
        v.percentageRanges = m.value.ranges.map((r) => ({ to: r.toValue, rate: r.rate, flat: r.flatAmount }));
      break;
  }
  if (p && "grouping" in p && p.grouping) {
    v.pricingGroupKeys = [...p.grouping.pricingGroupKeys];
    v.presentationGroupKeys = p.grouping.presentationGroupKeys.map((k) => ({
      value: k.value,
      displayInInvoice: k.displayInInvoice,
    }));
  }
  return v;
}

/** Where each tier starts: 0, then where the previous one ends. */
export function rangeStarts(ranges: { to: string }[]): string[] {
  return ranges.map((_, i) => (i === 0 ? "0" : ranges[i - 1]!.to || "?"));
}

const bigint = (s: string) => (s.trim() ? BigInt(s.trim()) : undefined);

/** The API's properties of a model and its values. */
export function propertiesOf(
  model: ChargeModelKey,
  v: PropertiesValues,
): MessageInitShape<typeof ChargePropertiesSchema> {
  const starts = rangeStarts(v.ranges);
  const pctStarts = rangeStarts(v.percentageRanges);
  const ranges = v.ranges.map((r, i) => ({
    fromValue: starts[i],
    toValue: i === v.ranges.length - 1 ? undefined : str(r.to),
    perUnitAmount: r.perUnit.trim() || "0",
    flatAmount: r.flat.trim() || "0",
  }));
  const grouping =
    model === "dynamic" || (v.pricingGroupKeys.length === 0 && v.presentationGroupKeys.length === 0)
      ? undefined
      : {
          pricingGroupKeys: v.pricingGroupKeys,
          presentationGroupKeys: v.presentationGroupKeys.filter((k) => k.value.trim()),
        };
  const out = (m: MessageInitShape<typeof ChargePropertiesSchema>["model"]) => ({ model: m, grouping });
  switch (model) {
    case "standard":
      return out({ case: "standard", value: { amount: v.amount.trim() } });
    case "package":
      return out({
        case: "package",
        value: { amount: v.amount.trim(), packageSize: bigint(v.packageSize), freeUnits: bigint(v.freeUnits) },
      });
    case "percentage":
      return out({
        case: "percentage",
        value: {
          rate: v.rate.trim(),
          fixedAmount: str(v.fixedAmount),
          freeUnitsPerEvents: bigint(v.freeUnitsPerEvents),
          freeUnitsPerTotalAggregation: str(v.freeUnitsPerTotalAggregation),
          perTransactionMinAmount: str(v.perTransactionMin),
          perTransactionMaxAmount: str(v.perTransactionMax),
        },
      });
    case "graduated":
      return out({ case: "graduated", value: { ranges } });
    case "volume":
      return out({ case: "volume", value: { ranges } });
    case "graduatedPercentage":
      return out({
        case: "graduatedPercentage",
        value: {
          ranges: v.percentageRanges.map((r, i) => ({
            fromValue: pctStarts[i],
            toValue: i === v.percentageRanges.length - 1 ? undefined : str(r.to),
            rate: r.rate.trim() || "0",
            flatAmount: r.flat.trim() || "0",
          })),
        },
      });
    case "dynamic":
      return out({ case: "dynamic", value: {} });
  }
}

/** The messages a properties check reports, by the field's path in PropertiesValues. */
export type PropertiesMessages = { required: string; invalid: string; tierOrder: string; percentage: string };

/** The errors of a model's prices, by the field's path in PropertiesValues. */
export function propertiesErrors(model: ChargeModelKey, v: PropertiesValues, m: PropertiesMessages) {
  const e: Record<string, string> = {};
  const decimal = (path: string, value: string, required: boolean) => {
    const s = value.trim();
    if (!s) {
      if (required) e[path] = m.required;
    } else if (!DECIMAL.test(s)) e[path] = m.invalid;
  };
  const integer = (path: string, value: string, required: boolean) => {
    const s = value.trim();
    if (!s) {
      if (required) e[path] = m.required;
    } else if (!INTEGER.test(s)) e[path] = m.invalid;
  };
  const tiers = (
    prefix: string,
    ranges: { to: string; flat: string }[],
    price: (r: never) => string,
    priceKey: string,
  ) => {
    let from = 0;
    ranges.forEach((r, i) => {
      decimal(`${prefix}.${i}.${priceKey}`, price(r as never), true);
      decimal(`${prefix}.${i}.flat`, r.flat, false);
      if (i < ranges.length - 1) {
        const to = r.to.trim();
        if (!to) e[`${prefix}.${i}.to`] = m.required;
        else if (!DECIMAL.test(to)) e[`${prefix}.${i}.to`] = m.invalid;
        else if (Number(to) <= from) e[`${prefix}.${i}.to`] = m.tierOrder;
        else from = Number(to);
      }
    });
  };
  switch (model) {
    case "standard":
      decimal("amount", v.amount, true);
      break;
    case "package":
      decimal("amount", v.amount, true);
      integer("packageSize", v.packageSize, true);
      if (!e.packageSize && Number(v.packageSize) < 1) e.packageSize = m.invalid;
      integer("freeUnits", v.freeUnits, false);
      break;
    case "percentage":
      decimal("rate", v.rate, true);
      if (!e.rate && Number(v.rate) > 100) e.rate = m.percentage;
      decimal("fixedAmount", v.fixedAmount, false);
      integer("freeUnitsPerEvents", v.freeUnitsPerEvents, false);
      decimal("freeUnitsPerTotalAggregation", v.freeUnitsPerTotalAggregation, false);
      decimal("perTransactionMin", v.perTransactionMin, false);
      decimal("perTransactionMax", v.perTransactionMax, false);
      break;
    case "graduated":
    case "volume":
      tiers("ranges", v.ranges, (r: RangeValues) => r.perUnit, "perUnit");
      break;
    case "graduatedPercentage":
      tiers("percentageRanges", v.percentageRanges, (r: PercentageRangeValues) => r.rate, "rate");
      v.percentageRanges.forEach((r, i) => {
        if (!e[`percentageRanges.${i}.rate`] && Number(r.rate) > 100) e[`percentageRanges.${i}.rate`] = m.percentage;
      });
      break;
  }
  return e;
}

// ---- Charge rules -----------------------------------------------------

/** The models a usage charge of a metric with this aggregation may use. */
export function modelsFor(agg: AggregationKey | undefined): ChargeModelKey[] {
  return chargeModelKeys.filter((k) => {
    if (k === "dynamic") return agg === "sum";
    if (k === "percentage" || k === "graduatedPercentage") return agg !== "latest";
    return true;
  });
}

/** Whether a usage charge with these settings cannot be paid in advance. */
export function payInAdvanceLocked(
  agg: AggregationKey | undefined,
  model: ChargeModelKey,
  prorated: boolean,
  recurring: boolean,
): boolean {
  switch (agg) {
    case "count":
      return model === "volume";
    case "uniqueCount":
      return model === "volume" || (model === "graduated" && prorated);
    case "sum":
      return model === "volume" || (model === "graduated" && recurring && prorated);
    case "latest":
    case "max":
    case "weightedSum":
      return true;
    default:
      return false;
  }
}

/** Whether a usage charge with these settings cannot be prorated (recurring metrics only). */
export function proratedLocked(agg: AggregationKey | undefined, model: ChargeModelKey, payInAdvance: boolean): boolean {
  if (agg === "weightedSum") return true;
  if (model === "graduated") return payInAdvance;
  if (agg === "uniqueCount" || agg === "sum") {
    const locked: ChargeModelKey[] = ["graduatedPercentage", "package", "percentage"];
    if (agg === "sum") locked.push("dynamic");
    return locked.includes(model);
  }
  return false;
}

/** Whether a fixed charge with these settings cannot be paid in advance. */
export function fixedPayInAdvanceLocked(model: FixedModelKey, prorated: boolean): boolean {
  return model === "volume" || (model === "graduated" && prorated);
}

// ---- Charges ----------------------------------------------------------

/** How the in-advance fees of a charge are invoiced. */
export type Invoicing = "each" | "regroup" | "none";

/** A charge filter in the form: the selected values per metric filter key. */
export type ChargeFilterValues = {
  id?: string;
  invoiceDisplayName: string;
  values: Record<string, string[]>;
  properties: PropertiesValues;
};

/** A usage charge in the form. */
export type ChargeValues = {
  /** A key that stays the same while the charge is in the form. */
  uid: string;
  id?: string;
  code: string;
  billableMetricId: string;
  model: ChargeModelKey;
  properties: PropertiesValues;
  filters: ChargeFilterValues[];
  payInAdvance: boolean;
  invoicing: Invoicing;
  prorated: boolean;
  minAmount: string;
  acceptsTargetWallet: boolean;
  invoiceDisplayName: string;
  pricingUnitId: string;
  conversionRate: string;
  taxIds: string[];
};

/** A fixed charge in the form. */
export type FixedChargeValues = {
  uid: string;
  id?: string;
  code: string;
  addOnId: string;
  model: FixedModelKey;
  properties: PropertiesValues;
  units: string;
  payInAdvance: boolean;
  prorated: boolean;
  applyUnitsImmediately: boolean;
  invoiceDisplayName: string;
  taxIds: string[];
};

/** A feature granted in the form, with privilege values by code. */
export type EntitlementValues = { featureId: string; privileges: Record<string, string> };

/** A progressive billing threshold in the form. */
export type ThresholdValues = { amount: string; name: string };

/** The values of the plan form. */
export type PlanValues = {
  name: string;
  code: string;
  description: string;
  invoiceDisplayName: string;
  interval: IntervalKey;
  currency: string;
  amount: string;
  payInAdvance: boolean;
  trialPeriodDays: string;
  billChargesMonthly: boolean;
  billFixedChargesMonthly: boolean;
  taxIds: string[];
  metadata: { key: string; value: string; displayInInvoice: boolean }[];
  charges: ChargeValues[];
  fixedCharges: FixedChargeValues[];
  commitment: { enabled: boolean; amount: string; invoiceDisplayName: string; taxIds: string[] };
  progressiveBilling: boolean;
  thresholds: ThresholdValues[];
  recurringThreshold: { enabled: boolean; amount: string; name: string };
  entitlements: EntitlementValues[];
};

let uidSeq = 0;
/** A new key of a charge in the form. */
export function newUid(): string {
  uidSeq += 1;
  return `c${uidSeq}`;
}

function invoicingOf(c: Charge): Invoicing {
  if (c.invoiceable) return "each";
  return c.regroupPaidFees === RegroupPaidFees.INVOICE ? "regroup" : "none";
}

/** The form values of a charge; copy drops its IDs. */
export function chargeValues(c: Charge, copy = false): ChargeValues {
  return {
    uid: newUid(),
    id: copy ? undefined : c.id,
    code: c.code,
    billableMetricId: c.billableMetricId,
    model: chargeModelKey(c.chargeModel),
    properties: propertiesValues(c.properties),
    filters: c.filters.map((f) => filterValues(f, copy)),
    payInAdvance: c.payInAdvance,
    invoicing: invoicingOf(c),
    prorated: c.prorated,
    minAmount: c.minAmount,
    acceptsTargetWallet: c.acceptsTargetWallet,
    invoiceDisplayName: c.invoiceDisplayName,
    pricingUnitId: c.appliedPricingUnit?.pricingUnitId ?? "",
    conversionRate: c.appliedPricingUnit?.conversionRate ?? "",
    taxIds: [...c.taxIds],
  };
}

function filterValues(f: ChargeFilter, copy: boolean): ChargeFilterValues {
  return {
    id: copy ? undefined : f.id,
    invoiceDisplayName: f.invoiceDisplayName,
    values: Object.fromEntries(Object.entries(f.values).map(([k, v]) => [k, [...v.values]])),
    properties: propertiesValues(f.properties),
  };
}

/** A new usage charge of a metric. */
export function newCharge(metricId: string): ChargeValues {
  return {
    uid: newUid(),
    code: "",
    billableMetricId: metricId,
    model: "standard",
    properties: propertiesValues(),
    filters: [],
    payInAdvance: false,
    invoicing: "each",
    prorated: false,
    minAmount: "",
    acceptsTargetWallet: false,
    invoiceDisplayName: "",
    pricingUnitId: "",
    conversionRate: "",
    taxIds: [],
  };
}

/** A new filter of a charge. */
export function newFilter(): ChargeFilterValues {
  return { invoiceDisplayName: "", values: {}, properties: propertiesValues() };
}

/** The form values of a fixed charge; copy drops its IDs. */
export function fixedChargeValues(f: FixedCharge, copy = false): FixedChargeValues {
  return {
    uid: newUid(),
    id: copy ? undefined : f.id,
    code: f.code,
    addOnId: f.addOnId,
    model: fixedModelKey(f.chargeModel),
    properties: propertiesValues(f.properties),
    units: f.units,
    payInAdvance: f.payInAdvance,
    prorated: f.prorated,
    applyUnitsImmediately: false,
    invoiceDisplayName: f.invoiceDisplayName,
    taxIds: [...f.taxIds],
  };
}

/** A new fixed charge of an add-on, priced at the add-on's amount. */
export function newFixedCharge(addOnId: string, amount: string): FixedChargeValues {
  const properties = propertiesValues();
  properties.amount = amount;
  return {
    uid: newUid(),
    code: "",
    addOnId,
    model: "standard",
    properties,
    units: "1",
    payInAdvance: false,
    prorated: false,
    applyUnitsImmediately: false,
    invoiceDisplayName: "",
    taxIds: [],
  };
}

/** Whether a usage charge's prices or filters have errors. */
export function chargeInvalid(c: ChargeValues | undefined, m: PropertiesMessages): boolean {
  if (!c) return false;
  return (
    Object.keys(propertiesErrors(c.model, c.properties, m)).length > 0 ||
    c.filters.some(
      (f) =>
        Object.values(f.values).every((v) => v.length === 0) ||
        Object.keys(propertiesErrors(c.model, f.properties, m)).length > 0,
    )
  );
}

/** Whether a fixed charge's prices have errors. */
export function fixedInvalid(c: FixedChargeValues | undefined, m: PropertiesMessages): boolean {
  return !!c && Object.keys(propertiesErrors(c.model, c.properties, m)).length > 0;
}

// ---- Plan -------------------------------------------------------------

/** The form values of a plan, or of a new one; copy makes a duplicate's. */
export function planValues(p?: Plan, entitlements: Entitlement[] = [], copy = false): PlanValues {
  const fixedThresholds = (p?.usageThresholds ?? []).filter((u) => !u.recurring);
  const recurring = p?.usageThresholds.find((u) => u.recurring);
  return {
    name: p?.name ?? "",
    code: p ? (copy ? `${p.code}_copy` : p.code) : "",
    description: p?.description ?? "",
    invoiceDisplayName: p?.invoiceDisplayName ?? "",
    interval: p ? intervalKey(p.interval) : "monthly",
    currency: p?.amount?.currency ?? "",
    amount: p?.amount?.amount ?? "",
    payInAdvance: p?.payInAdvance ?? false,
    trialPeriodDays: p?.trialPeriodDays ? String(p.trialPeriodDays) : "",
    billChargesMonthly: p?.billChargesMonthly ?? false,
    billFixedChargesMonthly: p?.billFixedChargesMonthly ?? false,
    taxIds: [...(p?.taxIds ?? [])],
    metadata: (p?.metadata ?? []).map((m) => ({ key: m.key, value: m.value, displayInInvoice: m.displayInInvoice })),
    charges: (p?.charges ?? []).map((c) => chargeValues(c, copy)),
    fixedCharges: (p?.fixedCharges ?? []).map((f) => fixedChargeValues(f, copy)),
    commitment: {
      enabled: !!p?.minimumCommitment,
      amount: p?.minimumCommitment?.amount ?? "",
      invoiceDisplayName: p?.minimumCommitment?.invoiceDisplayName ?? "",
      taxIds: [...(p?.minimumCommitment?.taxIds ?? [])],
    },
    progressiveBilling: (p?.usageThresholds.length ?? 0) > 0,
    thresholds: fixedThresholds.length
      ? fixedThresholds.map((u) => ({ amount: u.amount, name: u.thresholdDisplayName }))
      : [{ amount: "", name: "" }],
    recurringThreshold: {
      enabled: !!recurring,
      amount: recurring?.amount ?? "",
      name: recurring?.thresholdDisplayName ?? "",
    },
    entitlements: entitlements.map((e) => ({
      featureId: e.featureId,
      privileges: Object.fromEntries(e.privileges.map((p) => [p.privilegeCode, p.value])),
    })),
  };
}

function chargeOf(c: ChargeValues) {
  return {
    id: c.id,
    code: str(c.code),
    billableMetricId: c.billableMetricId,
    chargeModel: chargeModelOf[c.model],
    properties: propertiesOf(c.model, c.properties),
    filters: c.filters
      .map((f) => ({
        id: f.id,
        invoiceDisplayName: str(f.invoiceDisplayName),
        values: Object.fromEntries(
          Object.entries(f.values)
            .filter(([, v]) => v.length)
            .map(([k, v]) => [k, { values: v }]),
        ),
        properties: propertiesOf(c.model, f.properties),
      }))
      .filter((f) => Object.keys(f.values).length),
    payInAdvance: c.payInAdvance,
    invoiceable: !c.payInAdvance || c.invoicing === "each",
    regroupPaidFees: c.payInAdvance && c.invoicing === "regroup" ? RegroupPaidFees.INVOICE : undefined,
    prorated: c.prorated,
    minAmount: c.payInAdvance ? undefined : str(c.minAmount),
    acceptsTargetWallet: c.acceptsTargetWallet,
    invoiceDisplayName: str(c.invoiceDisplayName),
    appliedPricingUnit: c.pricingUnitId
      ? { pricingUnitId: c.pricingUnitId, conversionRate: c.conversionRate.trim() }
      : undefined,
    taxIds: c.taxIds,
  };
}

function fixedChargeOf(f: FixedChargeValues) {
  const props = propertiesOf(f.model, f.properties);
  return {
    id: f.id,
    code: str(f.code),
    addOnId: f.addOnId,
    chargeModel: fixedModelOf[f.model],
    properties: { model: props.model as never },
    units: f.units.trim() || "0",
    payInAdvance: f.payInAdvance,
    prorated: f.prorated,
    applyUnitsImmediately: f.id ? f.applyUnitsImmediately : undefined,
    invoiceDisplayName: str(f.invoiceDisplayName),
    taxIds: f.taxIds,
  };
}

/** The plan the values describe. */
export function planOf(v: PlanValues, id?: string): Plan {
  const thresholds = v.progressiveBilling
    ? [
        ...v.thresholds
          .filter((u) => u.amount.trim())
          .map((u) => ({ amount: u.amount.trim(), thresholdDisplayName: str(u.name) })),
        ...(v.recurringThreshold.enabled && v.recurringThreshold.amount.trim()
          ? [
              {
                amount: v.recurringThreshold.amount.trim(),
                recurring: true,
                thresholdDisplayName: str(v.recurringThreshold.name),
              },
            ]
          : []),
      ]
    : [];
  return create(PlanSchema, {
    id,
    name: str(v.name),
    code: str(v.code),
    description: str(v.description),
    invoiceDisplayName: str(v.invoiceDisplayName),
    interval: intervalOf[v.interval],
    amount: { currency: v.currency, amount: v.amount.trim() || "0" },
    payInAdvance: v.payInAdvance,
    trialPeriodDays: v.trialPeriodDays.trim() ? Number(v.trialPeriodDays) : undefined,
    billChargesMonthly: longIntervals.includes(v.interval) && v.billChargesMonthly,
    billFixedChargesMonthly: longIntervals.includes(v.interval) && v.billFixedChargesMonthly,
    taxIds: v.taxIds,
    metadata: v.metadata.filter((m) => m.key.trim()).map((m) => ({ ...m, key: m.key.trim() })),
    charges: v.charges.map(chargeOf),
    fixedCharges: v.fixedCharges.map(fixedChargeOf),
    minimumCommitment: v.commitment.enabled
      ? {
          commitmentType: CommitmentType.MINIMUM_COMMITMENT,
          amount: v.commitment.amount.trim(),
          invoiceDisplayName: str(v.commitment.invoiceDisplayName),
          taxIds: v.commitment.taxIds,
        }
      : undefined,
    usageThresholds: thresholds,
  });
}

/** The entitlements the values grant. */
export function entitlementsOf(v: PlanValues) {
  return v.entitlements.map((e) => ({
    featureId: e.featureId,
    privileges: Object.entries(e.privileges)
      .filter(([, value]) => value.trim() !== "")
      .map(([privilegeCode, value]) => ({ privilegeCode, value: value.trim() })),
  }));
}

// The charges' uid is a form key only: it must not count as a change.
const withoutUid = (cs: { uid: string }[]) => cs.map(({ uid: _, ...c }) => c);

const fieldsOf: Partial<Record<keyof PlanValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  invoiceDisplayName: ["invoice_display_name"],
  interval: ["interval", "bill_charges_monthly", "bill_fixed_charges_monthly"],
  currency: ["amount"],
  amount: ["amount"],
  payInAdvance: ["pay_in_advance"],
  trialPeriodDays: ["trial_period_days"],
  billChargesMonthly: ["bill_charges_monthly"],
  billFixedChargesMonthly: ["bill_fixed_charges_monthly"],
  taxIds: ["tax_ids"],
  metadata: ["metadata"],
  charges: ["charges"],
  fixedCharges: ["fixed_charges"],
  commitment: ["minimum_commitment"],
  progressiveBilling: ["usage_thresholds"],
  thresholds: ["usage_thresholds"],
  recurringThreshold: ["usage_thresholds"],
};

/** The update mask of the plan values that changed. */
export function planChanges(initial: PlanValues, v: PlanValues): string[] {
  const strip = (p: PlanValues) => ({
    ...p,
    charges: withoutUid(p.charges),
    fixedCharges: withoutUid(p.fixedCharges),
  });
  return changedPaths(fieldsOf, strip(initial) as never, strip(v) as never);
}

/** Whether the granted features changed. */
export function entitlementsChanged(initial: PlanValues, v: PlanValues): boolean {
  return JSON.stringify(entitlementsOf(initial)) !== JSON.stringify(entitlementsOf(v));
}

/** Maps the API's field paths to the form's. */
export function planFieldName(path: string): string | undefined {
  return path
    .replace(/^plan\./, "")
    .replace(/^amount\.amount$/, "amount")
    .replace(/^amount\.currency$/, "currency");
}
