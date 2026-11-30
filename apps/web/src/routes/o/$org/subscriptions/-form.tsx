// The fields of the subscription forms: the plan, its dates, the plan
// overrides and the invoicing settings, and the API messages they make.
import { clone, type MessageInitShape } from "@bufbuild/protobuf";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import {
  type Charge,
  ChargeModel,
  type ChargeProperties,
  ChargePropertiesSchema,
} from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import {
  type FixedCharge,
  type FixedChargeProperties,
  FixedChargePropertiesSchema,
} from "@tanvo/proto/tanvo/catalog/v1/fixed_charge_pb";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { type Plan, PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import {
  BillingTime,
  type PlanOverridesSchema,
  TerminationCreditNote,
  TerminationInvoice,
} from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { Segmented } from "@tanvo/ui/tabs";
import { type ReactNode, useDeferredValue, useState } from "react";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { dateOf, enumKey } from "~/lib/proto.ts";
import { isDecimal } from "../invoices/-decimal.ts";
import { intervalKey } from "./-lib.tsx";

/** The edits of one charge's price. */
export type ChargeEdit = {
  name?: string;
  minAmount?: string;
  amount?: string;
  packageSize?: string;
  freeUnits?: string;
  rate?: string;
  fixedAmount?: string;
  /** Per range: the per-unit amount (or rate) and the flat amount. */
  ranges?: { perUnit: string; flat: string }[];
};

/** The edits of one fixed charge: its units, invoice name and price. */
export type FixedEdit = Pick<ChargeEdit, "name" | "amount" | "ranges"> & { units?: string };

/** The plan overrides of a form; empty strings keep the plan's values. */
export type Overrides = {
  amount: string;
  trialPeriodDays: string;
  invoiceDisplayName: string;
  description: string;
  commitment: string;
  charges: Record<string, ChargeEdit>;
  fixedCharges: Record<string, FixedEdit>;
};

export const noOverrides = (): Overrides => ({
  amount: "",
  trialPeriodDays: "",
  invoiceDisplayName: "",
  description: "",
  commitment: "",
  charges: {},
  fixedCharges: {},
});

/** The values of the subscription settings. */
export type Settings = {
  name: string;
  billingTime: "calendar" | "anniversary";
  subscriptionAt: string;
  endingAt: string;
  purchaseOrderNumber: string;
  progressiveBillingDisabled: boolean;
  consolidateInvoice: boolean;
  onTerminationCreditNote: TerminationCreditNote;
  onTerminationInvoice: TerminationInvoice;
  paymentMethodType: PaymentMethodType;
};

/** A timestamp as a YYYY-MM-DD day in UTC. */
export const dayString = (ts: Timestamp | undefined) => dateOf(ts)?.toISOString().slice(0, 10) ?? "";

/** The start of a YYYY-MM-DD day in UTC. */
export const startOfDay = (d: string) => (d ? timestampFromDate(new Date(`${d}T00:00:00Z`)) : undefined);

/** The end of a YYYY-MM-DD day in UTC. */
export const endOfDay = (d: string) => (d ? timestampFromDate(new Date(`${d}T23:59:59Z`)) : undefined);

/** The billing time as the API's enum. */
export const billingTimeOf = (v: Settings["billingTime"]) =>
  v === "anniversary" ? BillingTime.ANNIVERSARY : BillingTime.CALENDAR;

/** The charge models whose price the overrides edit. */
const editable = new Set([
  ChargeModel.STANDARD,
  ChargeModel.PACKAGE,
  ChargeModel.PERCENTAGE,
  ChargeModel.GRADUATED,
  ChargeModel.VOLUME,
  ChargeModel.GRADUATED_PERCENTAGE,
]);

/** The properties of a charge with its edits applied. */
export function editedProperties(c: Charge, e: ChargeEdit): ChargeProperties | undefined {
  if (!c.properties) return undefined;
  const p = clone(ChargePropertiesSchema, c.properties);
  const m = p.model;
  const has = (v: string | undefined): v is string => v !== undefined && v.trim() !== "";
  switch (m.case) {
    case "standard":
      if (has(e.amount)) m.value.amount = e.amount.trim();
      break;
    case "package":
      if (has(e.amount)) m.value.amount = e.amount.trim();
      if (has(e.packageSize)) m.value.packageSize = BigInt(e.packageSize.trim());
      if (has(e.freeUnits)) m.value.freeUnits = BigInt(e.freeUnits.trim());
      break;
    case "percentage":
      if (has(e.rate)) m.value.rate = e.rate.trim();
      if (has(e.fixedAmount)) m.value.fixedAmount = e.fixedAmount.trim();
      break;
    case "graduated":
    case "volume":
      m.value.ranges.forEach((r, i) => {
        const x = e.ranges?.[i];
        if (has(x?.perUnit)) r.perUnitAmount = x.perUnit.trim();
        if (has(x?.flat)) r.flatAmount = x.flat.trim();
      });
      break;
    case "graduatedPercentage":
      m.value.ranges.forEach((r, i) => {
        const x = e.ranges?.[i];
        if (has(x?.perUnit)) r.rate = x.perUnit.trim();
        if (has(x?.flat)) r.flatAmount = x.flat.trim();
      });
      break;
  }
  return p;
}

/** The properties of a fixed charge with its edits applied. */
export function editedFixedProperties(c: FixedCharge, e: FixedEdit): FixedChargeProperties | undefined {
  if (!c.properties) return undefined;
  const p = clone(FixedChargePropertiesSchema, c.properties);
  const m = p.model;
  const has = (v: string | undefined): v is string => v !== undefined && v.trim() !== "";
  switch (m.case) {
    case "standard":
      if (has(e.amount)) m.value.amount = e.amount.trim();
      break;
    case "graduated":
    case "volume":
      m.value.ranges.forEach((r, i) => {
        const x = e.ranges?.[i];
        if (has(x?.perUnit)) r.perUnitAmount = x.perUnit.trim();
        if (has(x?.flat)) r.flatAmount = x.flat.trim();
      });
      break;
  }
  return p;
}

/** True when a fixed charge's edits change anything. */
export const fixedChanged = (e: FixedEdit | undefined) =>
  !!e && (!!e.units?.trim() || !!e.name?.trim() || fixedPropertiesEdited(e));

/** True when a fixed charge's edits change its price. */
export const fixedPropertiesEdited = (e: FixedEdit) =>
  !!e.amount?.trim() || !!e.ranges?.some((r) => r.perUnit.trim() || r.flat.trim());

/** True when a charge's edits change anything. */
export const changed = (e: ChargeEdit | undefined) =>
  !!e &&
  Object.values(e).some((v) =>
    Array.isArray(v) ? v.some((r) => r.perUnit.trim() || r.flat.trim()) : typeof v === "string" && v.trim() !== "",
  );

/** True when a charge's edits change its price. */
export const propertiesEdited = (e: ChargeEdit) =>
  [e.amount, e.packageSize, e.freeUnits, e.rate, e.fixedAmount].some((v) => v?.trim()) ||
  !!e.ranges?.some((r) => r.perUnit.trim() || r.flat.trim());

/** The id an override of a plan's charge names: the parent plan's charge. */
const overrideId = (c: { id: string; parentId: string }) => c.parentId || c.id;

/** The plan overrides of the form, or undefined when nothing is overridden. */
export function overridesOf(
  plan: Plan | undefined,
  o: Overrides,
): MessageInitShape<typeof PlanOverridesSchema> | undefined {
  if (!plan) return undefined;
  const charges = plan.charges
    .filter((c) => changed(o.charges[c.id]))
    .map((c) => {
      const e = o.charges[c.id]!;
      return {
        id: overrideId(c),
        invoiceDisplayName: e.name?.trim() || undefined,
        minAmount: e.minAmount?.trim() || undefined,
        properties: propertiesEdited(e) ? editedProperties(c, e) : undefined,
      };
    });
  const fixedCharges = plan.fixedCharges
    .filter((c) => fixedChanged(o.fixedCharges[c.id]))
    .map((c) => {
      const e = o.fixedCharges[c.id]!;
      return {
        id: overrideId(c),
        units: e.units?.trim() || undefined,
        invoiceDisplayName: e.name?.trim() || undefined,
        properties: fixedPropertiesEdited(e) ? editedFixedProperties(c, e) : undefined,
      };
    });
  const out: MessageInitShape<typeof PlanOverridesSchema> = {
    amount: o.amount.trim() ? { currency: plan.amount?.currency ?? "", amount: o.amount.trim() } : undefined,
    trialPeriodDays: o.trialPeriodDays.trim() ? Number(o.trialPeriodDays) : undefined,
    invoiceDisplayName: o.invoiceDisplayName.trim() || undefined,
    description: o.description.trim() || undefined,
    minimumCommitment:
      o.commitment.trim() && plan.minimumCommitment
        ? { ...plan.minimumCommitment, amount: o.commitment.trim() }
        : undefined,
    charges,
    fixedCharges,
  };
  const any =
    out.amount ||
    out.trialPeriodDays !== undefined ||
    out.invoiceDisplayName ||
    out.description ||
    out.minimumCommitment ||
    charges.length ||
    fixedCharges.length;
  return any ? out : undefined;
}

/** The problems of the overrides: invalid decimals. */
export function overridesValid(o: Overrides): boolean {
  const ok = (v: string | undefined) => !v?.trim() || isDecimal(v);
  const int = (v: string | undefined) => !v?.trim() || /^\d+$/.test(v.trim());
  return (
    ok(o.amount) &&
    int(o.trialPeriodDays) &&
    ok(o.commitment) &&
    Object.values(o.charges).every(
      (e) =>
        ok(e.minAmount) &&
        ok(e.amount) &&
        ok(e.rate) &&
        ok(e.fixedAmount) &&
        int(e.packageSize) &&
        int(e.freeUnits) &&
        (e.ranges ?? []).every((r) => ok(r.perUnit) && ok(r.flat)),
    ) &&
    Object.values(o.fixedCharges).every(
      (e) => ok(e.units) && ok(e.amount) && (e.ranges ?? []).every((r) => ok(r.perUnit) && ok(r.flat)),
    )
  );
}

/** Chooses a plan, of one currency when given. */
export function PlanPicker({
  value,
  onChange,
  currency,
  exclude,
}: {
  value: Plan | undefined;
  onChange: (p: Plan | undefined) => void;
  currency?: string;
  exclude?: string;
}) {
  const t = useT();
  const f = useFormat();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(PlanService.method.listPlans, {
    search: search || undefined,
    filter: ['status = "active"', currency ? `amount.currency = "${currency}"` : ""].filter(Boolean).join(" AND "),
    pageSize: 30,
  });
  const plans = (q.data?.plans ?? []).filter((p) => p.id !== exclude);
  const items: ComboboxItem[] = plans.map((p) => ({
    value: p.id,
    label: p.name,
    hint: `${p.code} · ${t(intervalKey(p.interval))} · ${p.amount ? f.money(p.amount.amount, p.amount.currency) : ""}`,
  }));
  if (value && !items.some((i) => i.value === value.id)) items.unshift({ value: value.id, label: value.name });
  return (
    <Combobox
      aria-label={t("subscriptions.plan")}
      placeholder={t("subscriptions.searchPlan")}
      items={items}
      value={value ? { value: value.id, label: value.name } : null}
      onValueChange={(i) => onChange(i ? (plans.find((p) => p.id === i.value) ?? value) : undefined)}
      onInputValueChange={setText}
      loading={q.isFetching}
    />
  );
}

/** The full plan, with its charges, of a plan ID. */
export function usePlan(planId: string | undefined) {
  return useQuery(PlanService.method.getPlan, { planId: planId ?? "" }, { enabled: !!planId }).data?.plan;
}

function MetricName({ id }: { id: string }) {
  const m = useQuery(BillableMetricService.method.getBillableMetric, { billableMetricId: id }, { enabled: !!id }).data
    ?.billableMetric;
  return <>{m ? m.name : id.slice(0, 8)}</>;
}

const modelKey = (m: ChargeModel) => `subscriptions.model.${enumKey(ChargeModel, m)}` as MessageKey;

function Dec({
  label,
  value,
  placeholder,
  onChange,
  suffix,
}: {
  label: ReactNode;
  value: string | undefined;
  placeholder: string;
  onChange: (v: string) => void;
  suffix?: string;
}) {
  const bad = !!value?.trim() && !isDecimal(value);
  return (
    <Field label={label} optional>
      <Input
        size="sm"
        value={value ?? ""}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
        inputMode="decimal"
        suffix={suffix}
        aria-invalid={bad}
        mono
      />
    </Field>
  );
}

/** The models' prices a charge or fixed charge has. */
type PriceModel = ChargeProperties["model"] | FixedChargeProperties["model"];

/** The price fields of a charge or fixed charge: placeholders show the plan's prices. */
function PriceFields({
  m,
  currency,
  edit,
  set,
}: {
  m: PriceModel | undefined;
  currency: string;
  edit: ChargeEdit;
  set: (patch: Partial<ChargeEdit>) => void;
}) {
  const t = useT();
  const ranges = m?.case === "graduated" || m?.case === "volume" ? m.value.ranges : [];
  const pctRanges = m?.case === "graduatedPercentage" ? m.value.ranges : [];
  const setRange = (i: number, patch: Partial<{ perUnit: string; flat: string }>) => {
    const n = Math.max(ranges.length, pctRanges.length);
    const rs = Array.from({ length: n }, (_, j) => edit.ranges?.[j] ?? { perUnit: "", flat: "" });
    rs[i] = { ...rs[i]!, ...patch };
    set({ ranges: rs });
  };
  return (
    <>
      {(m?.case === "standard" || m?.case === "package" || m?.case === "percentage") && (
        <div className="grid gap-3 sm:grid-cols-3">
          {(m.case === "standard" || m.case === "package") && (
            <Dec
              label={m.case === "package" ? t("subscriptions.packagePrice") : t("subscriptions.unitPrice")}
              value={edit.amount}
              placeholder={m.value.amount}
              onChange={(v) => set({ amount: v })}
              suffix={currency}
            />
          )}
          {m.case === "package" && (
            <>
              <Field label={t("subscriptions.packageSize")} optional>
                <Input
                  size="sm"
                  value={edit.packageSize ?? ""}
                  placeholder={String(m.value.packageSize)}
                  onChange={(e) => set({ packageSize: e.target.value })}
                  inputMode="numeric"
                  mono
                />
              </Field>
              <Field label={t("subscriptions.freeUnits")} optional>
                <Input
                  size="sm"
                  value={edit.freeUnits ?? ""}
                  placeholder={String(m.value.freeUnits)}
                  onChange={(e) => set({ freeUnits: e.target.value })}
                  inputMode="numeric"
                  mono
                />
              </Field>
            </>
          )}
          {m.case === "percentage" && (
            <>
              <Dec
                label={t("subscriptions.rate")}
                value={edit.rate}
                placeholder={m.value.rate}
                onChange={(v) => set({ rate: v })}
                suffix="%"
              />
              <Dec
                label={t("subscriptions.fixedFee")}
                value={edit.fixedAmount}
                placeholder={m.value.fixedAmount || "0"}
                onChange={(v) => set({ fixedAmount: v })}
                suffix={currency}
              />
            </>
          )}
        </div>
      )}
      {(ranges.length > 0 || pctRanges.length > 0) && (
        <table className="w-full text-callout">
          <thead>
            <tr className="text-left text-caption text-fg-subtle">
              <th className="py-1 pr-3 font-medium">{t("subscriptions.range")}</th>
              <th className="py-1 pr-3 font-medium">
                {pctRanges.length ? t("subscriptions.rate") : t("subscriptions.unitPrice")}
              </th>
              <th className="py-1 font-medium">{t("subscriptions.flatFee")}</th>
            </tr>
          </thead>
          <tbody>
            {(ranges.length ? ranges : pctRanges).map((r, i) => (
              <tr key={`${r.fromValue}-${r.toValue}`}>
                <td className="py-1 pr-3 font-mono text-fg-muted">
                  {r.fromValue} – {r.toValue || "∞"}
                </td>
                <td className="py-1 pr-3">
                  <Input
                    size="sm"
                    aria-label={t("subscriptions.unitPrice")}
                    value={edit.ranges?.[i]?.perUnit ?? ""}
                    placeholder={"perUnitAmount" in r ? r.perUnitAmount : r.rate}
                    onChange={(e) => setRange(i, { perUnit: e.target.value })}
                    inputMode="decimal"
                    mono
                  />
                </td>
                <td className="py-1">
                  <Input
                    size="sm"
                    aria-label={t("subscriptions.flatFee")}
                    value={edit.ranges?.[i]?.flat ?? ""}
                    placeholder={r.flatAmount || "0"}
                    onChange={(e) => setRange(i, { flat: e.target.value })}
                    inputMode="decimal"
                    mono
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}

/** The edits of one charge: its invoice name, minimum and price. */
export function ChargeOverride({
  c,
  currency,
  edit,
  onChange,
}: {
  c: Charge;
  currency: string;
  edit: ChargeEdit;
  onChange: (e: ChargeEdit) => void;
}) {
  const t = useT();
  const set = (patch: Partial<ChargeEdit>) => onChange({ ...edit, ...patch });
  return (
    <Card>
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium text-fg">{c.invoiceDisplayName || <MetricName id={c.billableMetricId} />}</span>
          <Badge>{t(modelKey(c.chargeModel))}</Badge>
          {changed(edit) && <Badge tone="accent">{t("subscriptions.overridden")}</Badge>}
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label={t("subscriptions.lineName")} optional>
            <Input
              size="sm"
              value={edit.name ?? ""}
              placeholder={c.invoiceDisplayName}
              onChange={(e) => set({ name: e.target.value })}
              maxLength={255}
            />
          </Field>
          {!c.payInAdvance && (
            <Dec
              label={t("subscriptions.minAmount")}
              value={edit.minAmount}
              placeholder={c.minAmount || "0"}
              onChange={(v) => set({ minAmount: v })}
              suffix={currency}
            />
          )}
        </div>
        <PriceFields
          m={editable.has(c.chargeModel) ? c.properties?.model : undefined}
          currency={currency}
          edit={edit}
          set={set}
        />
      </div>
    </Card>
  );
}

/** The edits of one fixed charge: its invoice name, units and price. */
export function FixedChargeOverride({
  c,
  currency,
  edit,
  onChange,
}: {
  c: FixedCharge;
  currency: string;
  edit: FixedEdit;
  onChange: (e: FixedEdit) => void;
}) {
  const t = useT();
  const set = (patch: Partial<FixedEdit>) => onChange({ ...edit, ...patch });
  return (
    <Card>
      <div className="flex flex-col gap-3">
        <div className="grid gap-3 sm:grid-cols-[2fr_1fr]">
          <Field label={t("subscriptions.lineName")} optional>
            <Input
              size="sm"
              value={edit.name ?? ""}
              placeholder={c.invoiceDisplayName || c.code}
              onChange={(e) => set({ name: e.target.value })}
              maxLength={255}
            />
          </Field>
          <Dec
            label={t("subscriptions.units")}
            value={edit.units}
            placeholder={c.units}
            onChange={(v) => set({ units: v })}
          />
        </div>
        <PriceFields m={c.properties?.model} currency={currency} edit={edit} set={set} />
      </div>
    </Card>
  );
}

/** The plan overrides: its price, trial, names and the prices of its charges. */
export function OverridesFields({
  plan,
  value,
  onChange,
}: {
  plan: Plan;
  value: Overrides;
  onChange: (o: Overrides) => void;
}) {
  const t = useT();
  const currency = plan.amount?.currency ?? "";
  const set = (patch: Partial<Overrides>) => onChange({ ...value, ...patch });
  return (
    <>
      <FormSection title={t("subscriptions.overrides")} description={t("subscriptions.overridesHint")}>
        <FieldRow>
          <Dec
            label={t("subscriptions.planAmount")}
            value={value.amount}
            placeholder={plan.amount?.amount ?? "0"}
            onChange={(v) => set({ amount: v })}
            suffix={currency}
          />
          <Field label={t("subscriptions.trialDays")} optional>
            <Input
              value={value.trialPeriodDays}
              placeholder={String(plan.trialPeriodDays)}
              onChange={(e) => set({ trialPeriodDays: e.target.value })}
              inputMode="numeric"
              mono
            />
          </Field>
        </FieldRow>
        <FieldRow>
          <Field label={t("subscriptions.planLineName")} optional>
            <Input
              value={value.invoiceDisplayName}
              placeholder={plan.invoiceDisplayName || plan.name}
              onChange={(e) => set({ invoiceDisplayName: e.target.value })}
              maxLength={255}
            />
          </Field>
          {plan.minimumCommitment && (
            <Dec
              label={t("subscriptions.minimumCommitment")}
              value={value.commitment}
              placeholder={plan.minimumCommitment.amount}
              onChange={(v) => set({ commitment: v })}
              suffix={currency}
            />
          )}
        </FieldRow>
      </FormSection>
      {plan.charges.length > 0 && (
        <FormSection title={t("subscriptions.charges")} description={t("subscriptions.chargesHint")}>
          {plan.charges.map((c) => (
            <ChargeOverride
              key={c.id}
              c={c}
              currency={currency}
              edit={value.charges[c.id] ?? {}}
              onChange={(e) => set({ charges: { ...value.charges, [c.id]: e } })}
            />
          ))}
        </FormSection>
      )}
      {plan.fixedCharges.length > 0 && (
        <FormSection title={t("subscriptions.fixedCharges")}>
          {plan.fixedCharges.map((c) => (
            <FixedChargeOverride
              key={c.id}
              c={c}
              currency={currency}
              edit={value.fixedCharges[c.id] ?? {}}
              onChange={(e) => set({ fixedCharges: { ...value.fixedCharges, [c.id]: e } })}
            />
          ))}
        </FormSection>
      )}
    </>
  );
}

/** The dates and billing time of a subscription. */
export function DatesFields({
  value,
  onChange,
  creating,
  startLocked,
}: {
  value: Settings;
  onChange: (patch: Partial<Settings>) => void;
  creating: boolean;
  startLocked: boolean;
}) {
  const t = useT();
  return (
    <FormSection title={t("subscriptions.dates")} description={t("subscriptions.datesHint")}>
      {creating && (
        <Field label={t("subscriptions.billingTime")}>
          <Segmented
            aria-label={t("subscriptions.billingTime")}
            value={value.billingTime}
            onValueChange={(v) => onChange({ billingTime: v })}
            options={[
              { value: "calendar", label: t("subscriptions.billingTime.calendar") },
              { value: "anniversary", label: t("subscriptions.billingTime.anniversary") },
            ]}
          />
        </Field>
      )}
      <FieldRow>
        <Field label={t("subscriptions.startDate")} description={t("subscriptions.startDateHint")}>
          <Input
            type="date"
            value={value.subscriptionAt}
            disabled={startLocked}
            onChange={(e) => onChange({ subscriptionAt: e.target.value })}
          />
        </Field>
        <Field label={t("subscriptions.endDate")} optional description={t("subscriptions.endDateHint")}>
          <Input
            type="date"
            value={value.endingAt}
            min={value.subscriptionAt || undefined}
            onChange={(e) => onChange({ endingAt: e.target.value })}
          />
        </Field>
      </FieldRow>
    </FormSection>
  );
}

const creditNoteOptions = [
  TerminationCreditNote.CREDIT,
  TerminationCreditNote.REFUND,
  TerminationCreditNote.OFFSET,
  TerminationCreditNote.SKIP,
];

/** The labels of the termination credit note choices. */
export const creditNoteKey = (v: TerminationCreditNote) =>
  `subscriptions.onTermination.${enumKey(TerminationCreditNote, v)}` as MessageKey;

/** The choice of what a termination does with the unused part of a paid-in-advance fee. */
export function TerminationCreditNoteSelect({
  value,
  onChange,
}: {
  value: TerminationCreditNote;
  onChange: (v: TerminationCreditNote) => void;
}) {
  const t = useT();
  return (
    <Select
      aria-label={t("subscriptions.onTerminationCreditNote")}
      options={[
        { value: "unspecified", label: t("common.default") },
        ...creditNoteOptions.map((v) => ({ value: enumKey(TerminationCreditNote, v), label: t(creditNoteKey(v)) })),
      ]}
      value={enumKey(TerminationCreditNote, value)}
      onValueChange={(v) =>
        onChange(
          creditNoteOptions.find((x) => enumKey(TerminationCreditNote, x) === v) ?? TerminationCreditNote.UNSPECIFIED,
        )
      }
    />
  );
}

/** The invoicing settings of a subscription. */
export function InvoicingFields({
  value,
  onChange,
}: {
  value: Settings;
  onChange: (patch: Partial<Settings>) => void;
}) {
  const t = useT();
  return (
    <FormSection title={t("subscriptions.invoicing")}>
      <Field label={t("subscriptions.purchaseOrder")} optional>
        <Input
          value={value.purchaseOrderNumber}
          onChange={(e) => onChange({ purchaseOrderNumber: e.target.value })}
          maxLength={255}
        />
      </Field>
      <FieldRow>
        <Field label={t("subscriptions.paymentMethod")}>
          <Select
            options={[
              { value: "unspecified", label: t("subscriptions.paymentMethod.inherit") },
              { value: "provider", label: t("subscriptions.paymentMethod.provider") },
              { value: "manual", label: t("subscriptions.paymentMethod.manual") },
            ]}
            value={enumKey(PaymentMethodType, value.paymentMethodType)}
            onValueChange={(v) =>
              onChange({
                paymentMethodType:
                  v === "provider"
                    ? PaymentMethodType.PROVIDER
                    : v === "manual"
                      ? PaymentMethodType.MANUAL
                      : PaymentMethodType.UNSPECIFIED,
              })
            }
          />
        </Field>
        <Field
          label={t("subscriptions.onTerminationCreditNote")}
          description={t("subscriptions.onTerminationCreditNoteHint")}
        >
          <TerminationCreditNoteSelect
            value={value.onTerminationCreditNote}
            onChange={(v) => onChange({ onTerminationCreditNote: v })}
          />
        </Field>
      </FieldRow>
      <Switch
        label={t("subscriptions.terminationInvoice")}
        description={t("subscriptions.terminationInvoiceHint")}
        checked={value.onTerminationInvoice !== TerminationInvoice.SKIP}
        onCheckedChange={(c) =>
          onChange({ onTerminationInvoice: c ? TerminationInvoice.GENERATE : TerminationInvoice.SKIP })
        }
      />
      <Switch
        label={t("subscriptions.consolidateInvoice")}
        description={t("subscriptions.consolidateInvoiceHint")}
        checked={value.consolidateInvoice}
        onCheckedChange={(c) => onChange({ consolidateInvoice: c })}
      />
      <Switch
        label={t("subscriptions.progressiveBilling")}
        description={t("subscriptions.progressiveBillingHint")}
        checked={!value.progressiveBillingDisabled}
        onCheckedChange={(c) => onChange({ progressiveBillingDisabled: !c })}
      />
    </FormSection>
  );
}

/** A random external ID for a new subscription. */
export const newExternalId = () => `sub_${crypto.randomUUID().replace(/-/g, "").slice(0, 16)}`;
