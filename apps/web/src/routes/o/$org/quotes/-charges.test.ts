import { create } from "@bufbuild/protobuf";
import {
  ChargeModel,
  ChargePropertiesSchema,
  ChargeSchema,
  GroupingSchema,
  PercentagePropertiesSchema,
} from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import { FixedChargeModel, FixedChargeSchema } from "@tanvo/proto/tanvo/catalog/v1/fixed_charge_pb";
import { PlanSchema } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { describe, expect, it } from "vitest";
import {
  chargeEditOf,
  chargeModelName,
  editsOf,
  fixedChargeModelName,
  fixedEditOf,
  propertiesJson,
} from "./-charges.ts";
import type { PlanItem } from "./-items.ts";

const props = (model: Parameters<typeof create<typeof ChargePropertiesSchema>>[1]) =>
  create(ChargePropertiesSchema, model);

const graduated = props({
  model: {
    case: "graduated",
    value: {
      ranges: [
        { fromValue: "0", toValue: "100", perUnitAmount: "1", flatAmount: "0" },
        { fromValue: "101", toValue: "", perUnitAmount: "0.5", flatAmount: "10" },
      ],
    },
  },
});

describe("chargeModelName", () => {
  it.each([
    [ChargeModel.STANDARD, "standard"],
    [ChargeModel.GRADUATED_PERCENTAGE, "graduated_percentage"],
    [ChargeModel.DYNAMIC, "dynamic"],
  ])("names %s", (m, want) => {
    expect(chargeModelName(m)).toBe(want);
  });
  it("names fixed charge models", () => {
    expect(fixedChargeModelName(FixedChargeModel.VOLUME)).toBe("volume");
  });
});

describe("propertiesJson", () => {
  // lago front core/serializers/serializeQuotePlanBillingItems.ts: the
  // properties of the API's charges, in camelCase.
  it.each([
    ["standard", props({ model: { case: "standard", value: { amount: "0.25" } } }), { amount: "0.25" }],
    [
      "package",
      props({ model: { case: "package", value: { amount: "5", packageSize: 100n, freeUnits: 10n } } }),
      { amount: "5", packageSize: 100, freeUnits: 10 },
    ],
    [
      "percentage without free events",
      props({ model: { case: "percentage", value: { rate: "1.5", fixedAmount: "0.3" } } }),
      { rate: "1.5", fixedAmount: "0.3" },
    ],
    [
      "graduated",
      graduated,
      {
        graduatedRanges: [
          { fromValue: 0, toValue: 100, perUnitAmount: "1", flatAmount: "0" },
          { fromValue: 101, toValue: null, perUnitAmount: "0.5", flatAmount: "10" },
        ],
      },
    ],
    [
      "graduated percentage",
      props({
        model: {
          case: "graduatedPercentage",
          value: { ranges: [{ fromValue: "0", toValue: "", rate: "2", flatAmount: "1" }] },
        },
      }),
      { graduatedPercentageRanges: [{ fromValue: 0, toValue: null, rate: "2", flatAmount: "1" }] },
    ],
    [
      "grouping",
      props({
        model: { case: "standard", value: { amount: "1" } },
        grouping: create(GroupingSchema, {
          pricingGroupKeys: ["region"],
          presentationGroupKeys: [{ value: "team", displayInInvoice: true }],
        }),
      }),
      {
        amount: "1",
        pricingGroupKeys: ["region"],
        presentationGroupKeys: [{ value: "team", options: { displayInInvoice: true } }],
      },
    ],
  ])("writes %s", (_, p, want) => {
    expect(propertiesJson(p)).toEqual(want);
  });

  it("writes free events when set", () => {
    const value = create(PercentagePropertiesSchema, { rate: "1", freeUnitsPerEvents: 0n });
    expect(propertiesJson(props({ model: { case: "percentage", value } }))).toEqual({
      rate: "1",
      freeUnitsPerEvents: 0,
    });
  });
});

describe("chargeEditOf", () => {
  const charge = create(ChargeSchema, {
    id: "c1",
    chargeModel: ChargeModel.GRADUATED,
    properties: graduated,
    invoiceDisplayName: "Calls",
  });
  it.each([
    ["nothing when unchanged", { properties: propertiesJson(graduated) }, {}],
    [
      "the changed ranges",
      {
        properties: {
          graduatedRanges: [
            { fromValue: 0, toValue: 100, perUnitAmount: "0.8", flatAmount: "0" },
            { fromValue: 101, toValue: null, perUnitAmount: "0.5", flatAmount: "12" },
          ],
        },
      },
      {
        ranges: [
          { perUnit: "0.8", flat: "" },
          { perUnit: "", flat: "12" },
        ],
      },
    ],
    [
      "no ranges when their bounds changed",
      { properties: { graduatedRanges: [{ fromValue: 0, toValue: null, perUnitAmount: "2", flatAmount: "0" }] } },
      {},
    ],
    [
      "the minimum and the name",
      { minAmountCents: 5000, invoiceDisplayName: "API calls" },
      { minAmount: "50.00", name: "API calls" },
    ],
  ])("reads %s", (_, o, want) => {
    expect(chargeEditOf(charge, { billableMetricCode: "calls", ...o }, "USD")).toEqual(want);
  });

  it("reads a standard price", () => {
    const c = create(ChargeSchema, {
      chargeModel: ChargeModel.STANDARD,
      properties: props({ model: { case: "standard", value: { amount: "1" } } }),
    });
    expect(chargeEditOf(c, { billableMetricCode: "calls", properties: { amount: "0.9" } }, "USD")).toEqual({
      amount: "0.9",
    });
  });
});

describe("editsOf", () => {
  const plan = create(PlanSchema, {
    charges: [{ id: "c1", chargeModel: ChargeModel.GRADUATED, properties: graduated }],
    fixedCharges: [create(FixedChargeSchema, { id: "f1", units: "1" })],
  });
  const item: PlanItem = {
    id: "p1",
    type: "plan",
    payload: {
      code: "pro",
      charges: [
        { id: "c1", billableMetric: { code: "calls" }, chargeModel: "graduated" },
        { id: "gone", billableMetric: { code: "old" }, chargeModel: "standard" },
      ],
      fixedCharges: [{ id: "f1", addOn: { code: "seats" }, chargeModel: "standard" }],
    },
    overrides: {
      charges: [
        { billableMetricCode: "calls", minAmountCents: 100 },
        { billableMetricCode: "old", invoiceDisplayName: "Old" },
      ],
      fixedCharges: [{ addOnCode: "seats", units: "3", invoiceDisplayName: "Seats" }],
    },
  };
  it("reads the overrides of the plan's charges through the snapshots", () => {
    expect(editsOf(plan, item, "USD")).toEqual({
      charges: { c1: { minAmount: "1.00" } },
      fixedCharges: { f1: { units: "3", name: "Seats" } },
    });
  });
});

describe("fixedEditOf", () => {
  const volume = create(FixedChargeSchema, {
    id: "f1",
    units: "1",
    invoiceDisplayName: "Seats",
    properties: {
      model: {
        case: "volume",
        value: { ranges: [{ fromValue: "0", toValue: "", perUnitAmount: "10", flatAmount: "0" }] },
      },
    },
  });
  it.each([
    ["nothing when unchanged", { units: "1", invoiceDisplayName: "Seats" }, {}],
    [
      "the units, name and price",
      {
        units: "4",
        invoiceDisplayName: "Licences",
        properties: { volumeRanges: [{ fromValue: 0, toValue: null, perUnitAmount: "8", flatAmount: "0" }] },
      },
      { units: "4", name: "Licences", ranges: [{ perUnit: "8", flat: "" }] },
    ],
  ])("reads %s", (_, o, want) => {
    expect(fixedEditOf(volume, { addOnCode: "seats", ...o })).toEqual(want);
  });
  it("writes the fixed charge's properties", () => {
    expect(propertiesJson(volume.properties!)).toEqual({
      volumeRanges: [{ fromValue: 0, toValue: null, perUnitAmount: "10", flatAmount: "0" }],
    });
  });
});
