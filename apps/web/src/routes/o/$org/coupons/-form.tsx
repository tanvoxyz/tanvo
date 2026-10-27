// The coupon form, shared by the creation and edit pages.
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import {
  type Coupon,
  CouponExpiration,
  CouponFrequency,
  CouponSchema,
  CouponType,
} from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { useState } from "react";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { currencyItems } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { changedPaths, codeOf, DECIMAL, INTEGER, MultiPicker, str } from "../plans/-kit.tsx";

/** The values of the coupon form. */
export type CouponValues = {
  name: string;
  code: string;
  description: string;
  type: "fixedAmount" | "percentage";
  amount: string;
  currency: string;
  rate: string;
  frequency: "once" | "recurring" | "forever";
  duration: string;
  reusable: boolean;
  expires: boolean;
  expirationDate: string;
  limit: "none" | "plans" | "metrics";
  planIds: string[];
  metricIds: string[];
};

/** The frequency key of a coupon frequency. */
export function frequencyKey(f: CouponFrequency): CouponValues["frequency"] {
  return f === CouponFrequency.RECURRING ? "recurring" : f === CouponFrequency.FOREVER ? "forever" : "once";
}

const frequencies: Record<CouponValues["frequency"], CouponFrequency> = {
  once: CouponFrequency.ONCE,
  recurring: CouponFrequency.RECURRING,
  forever: CouponFrequency.FOREVER,
};

/** The values of a coupon; a new one when c is unset. */
export function couponValues(c?: Coupon): CouponValues {
  const at = dateOf(c?.expirationAt);
  return {
    name: c?.name ?? "",
    code: c?.code ?? "",
    description: c?.description ?? "",
    type: c?.couponType === CouponType.PERCENTAGE ? "percentage" : "fixedAmount",
    amount: c?.amount?.amount ?? "",
    currency: c?.amount?.currency ?? "",
    rate: c?.percentageRate ?? "",
    frequency: c ? frequencyKey(c.frequency) : "once",
    duration: c?.frequencyDuration ? String(c.frequencyDuration) : "",
    reusable: c?.reusable ?? true,
    expires: c?.expiration === CouponExpiration.TIME_LIMIT,
    expirationDate: at ? at.toISOString().slice(0, 10) : "",
    limit: c?.limitedPlans ? "plans" : c?.limitedBillableMetrics ? "metrics" : "none",
    planIds: [...(c?.limitedPlanIds ?? [])],
    metricIds: [...(c?.limitedBillableMetricIds ?? [])],
  };
}

/** The coupon the values describe. */
export function couponOf(v: CouponValues, id?: string): Coupon {
  const fixed = v.type === "fixedAmount";
  return create(CouponSchema, {
    id,
    name: v.name.trim(),
    code: v.code.trim(),
    description: str(v.description),
    couponType: fixed ? CouponType.FIXED_AMOUNT : CouponType.PERCENTAGE,
    amount: fixed ? { amount: v.amount.trim(), currency: v.currency } : undefined,
    percentageRate: fixed ? undefined : v.rate.trim(),
    frequency: frequencies[v.frequency],
    frequencyDuration: v.frequency === "recurring" ? Number(v.duration) : undefined,
    reusable: v.reusable,
    expiration: v.expires ? CouponExpiration.TIME_LIMIT : CouponExpiration.NO_EXPIRATION,
    // The coupon is valid through the picked day.
    expirationAt:
      v.expires && v.expirationDate ? timestampFromDate(new Date(`${v.expirationDate}T23:59:59Z`)) : undefined,
    limitedPlanIds: v.limit === "plans" ? v.planIds : [],
    limitedBillableMetricIds: v.limit === "metrics" ? v.metricIds : [],
  });
}

const fieldsOf: Partial<Record<keyof CouponValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  type: ["coupon_type", "amount", "percentage_rate"],
  amount: ["amount"],
  currency: ["amount"],
  rate: ["percentage_rate"],
  frequency: ["frequency", "frequency_duration"],
  duration: ["frequency_duration"],
  reusable: ["reusable"],
  expires: ["expiration", "expiration_at"],
  expirationDate: ["expiration_at"],
  limit: ["limited_plan_ids", "limited_billable_metric_ids"],
  planIds: ["limited_plan_ids"],
  metricIds: ["limited_billable_metric_ids"],
};

/** The fields an applied coupon still lets change. */
const appliedFields = new Set(["name", "description", "expiration", "expiration_at"]);

/** The update mask of the values that changed; applied keeps what an applied coupon may not change. */
export function couponChanges(initial: CouponValues, v: CouponValues, applied: boolean): string[] {
  const paths = changedPaths(fieldsOf, initial, v);
  return applied ? paths.filter((p) => appliedFields.has(p)) : paths;
}

/** Maps the API's field paths to the form's. */
export function couponFieldName(path: string): string | undefined {
  const p = path.replace(/^coupon\./, "");
  const names: Record<string, string> = {
    "amount.amount": "amount",
    "amount.currency": "currency",
    amount: "amount",
    percentageRate: "rate",
    frequencyDuration: "duration",
    expirationAt: "expirationDate",
    couponType: "type",
    limitedPlanIds: "planIds",
    limitedBillableMetricIds: "metricIds",
  };
  return names[p] ?? p;
}

/** A new form over the coupon values. */
export function useCouponForm(defaultValues: CouponValues, onSubmit: (v: CouponValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

/**
 * The sections of the coupon form. editing keeps the code as it is;
 * applied (the coupon was applied to customers) keeps everything but the
 * name, description and expiration.
 */
export const CouponFields = withForm({
  defaultValues: couponValues(),
  props: { editing: false, applied: false },
  render: function Render({ form, editing, applied }) {
    const t = useT();
    const org = useOrg();
    const { locale } = useI18n();
    const [codeTouched, setCodeTouched] = useState(editing);
    const v = useStore(form.store, (s) => s.values);
    const plans = useQuery(
      PlanService.method.listPlans,
      { pageSize: 1000 },
      { enabled: v.limit === "plans" && org.can("plans:read") },
    );
    const metrics = useQuery(
      BillableMetricService.method.listBillableMetrics,
      { pageSize: 1000 },
      { enabled: v.limit === "metrics" && org.can("billable_metrics:read") },
    );
    const required = z.string().trim().min(1, t("common.required"));
    const decimal =
      (guard: (v: CouponValues) => boolean) =>
      ({ value, fieldApi }: { value: string; fieldApi: { form: { state: { values: CouponValues } } } }) => {
        if (!guard(fieldApi.form.state.values)) return undefined;
        if (!value.trim()) return t("common.required");
        return DECIMAL.test(value.trim()) ? undefined : t("plans.props.invalidNumber");
      };
    return (
      <>
        {applied && <Callout tone="info">{t("coupons.appliedHint")}</Callout>}
        <FormSection title={t("coupons.sectionSettings")} description={t("coupons.sectionSettingsHint")}>
          <FieldRow>
            <form.AppField
              name="name"
              validators={{ onBlur: required, onSubmit: required }}
              listeners={{
                onChange: ({ value }) => {
                  if (!codeTouched) form.setFieldValue("code", codeOf(value));
                },
              }}
            >
              {(f) => <f.TextField label={t("common.name")} placeholder={t("coupons.namePlaceholder")} />}
            </form.AppField>
            <form.AppField
              name="code"
              validators={{ onBlur: required, onSubmit: required }}
              listeners={{ onChange: () => setCodeTouched(true) }}
            >
              {(f) => (
                <f.TextField label={t("common.code")} description={t("coupons.codeHint")} mono disabled={applied} />
              )}
            </form.AppField>
          </FieldRow>
          <form.AppField name="description">
            {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
          </form.AppField>
        </FormSection>

        <FormSection title={t("coupons.sectionDiscount")} description={t("coupons.sectionDiscountHint")}>
          <form.AppField name="type">
            {(f) => (
              <f.SelectField
                label={t("coupons.type")}
                options={[
                  { value: "fixedAmount", label: t("coupons.types.fixedAmount") },
                  { value: "percentage", label: t("coupons.types.percentage") },
                ]}
                disabled={applied}
              />
            )}
          </form.AppField>
          {v.type === "fixedAmount" ? (
            <FieldRow>
              <form.AppField name="amount" validators={{ onSubmit: decimal((x) => x.type === "fixedAmount") }}>
                {(f) => (
                  <f.TextField
                    label={t("coupons.amount")}
                    mono
                    inputMode="decimal"
                    prefix={v.currency}
                    placeholder="0"
                    disabled={applied}
                  />
                )}
              </form.AppField>
              <form.AppField
                name="currency"
                validators={{
                  onSubmit: ({ value, fieldApi }) =>
                    fieldApi.form.getFieldValue("type") === "fixedAmount" && !value ? t("common.required") : undefined,
                }}
              >
                {(f) => (
                  <f.ComboboxField
                    label={t("common.currency")}
                    items={currencyItems(locale)}
                    placeholder={t("common.select")}
                    disabled={applied}
                  />
                )}
              </form.AppField>
            </FieldRow>
          ) : (
            <form.AppField
              name="rate"
              validators={{
                onSubmit: ({ value, fieldApi }) => {
                  const e = decimal((x) => x.type === "percentage")({ value, fieldApi });
                  if (e) return e;
                  return fieldApi.form.state.values.type === "percentage" && Number(value) > 100
                    ? t("plans.props.percentageMax")
                    : undefined;
                },
              }}
            >
              {(f) => (
                <f.TextField
                  label={t("coupons.rate")}
                  mono
                  inputMode="decimal"
                  suffix="%"
                  placeholder="0"
                  disabled={applied}
                  className="sm:max-w-xs"
                />
              )}
            </form.AppField>
          )}
          <FieldRow>
            <form.AppField name="frequency">
              {(f) => (
                <f.SelectField
                  label={t("coupons.frequency")}
                  options={(["once", "recurring", "forever"] as const).map((k) => ({
                    value: k,
                    label: t(`coupons.frequencies.${k}`),
                    hint: t(`coupons.frequencies.${k}Hint`),
                  }))}
                  disabled={applied}
                />
              )}
            </form.AppField>
            {v.frequency === "recurring" && (
              <form.AppField
                name="duration"
                validators={{
                  onSubmit: ({ value, fieldApi }) => {
                    if (fieldApi.form.getFieldValue("frequency") !== "recurring") return undefined;
                    if (!value.trim()) return t("common.required");
                    return INTEGER.test(value.trim()) && Number(value) >= 1
                      ? undefined
                      : t("plans.props.invalidNumber");
                  },
                }}
              >
                {(f) => (
                  <f.TextField
                    label={t("coupons.duration")}
                    description={t("coupons.durationHint")}
                    mono
                    inputMode="numeric"
                    disabled={applied}
                  />
                )}
              </form.AppField>
            )}
          </FieldRow>
          <form.AppField name="reusable">
            {(f) => (
              <f.SwitchField label={t("coupons.reusable")} description={t("coupons.reusableHint")} disabled={applied} />
            )}
          </form.AppField>
        </FormSection>

        <FormSection title={t("coupons.sectionExpiration")} description={t("coupons.sectionExpirationHint")}>
          <form.AppField name="expires">
            {(f) => <f.SwitchField label={t("coupons.expires")} description={t("coupons.expiresHint")} />}
          </form.AppField>
          {v.expires && (
            <form.Field
              name="expirationDate"
              validators={{
                onSubmit: ({ value, fieldApi }) =>
                  fieldApi.form.getFieldValue("expires") && !value ? t("common.required") : undefined,
              }}
            >
              {(f) => (
                <Field
                  label={t("coupons.expirationDate")}
                  description={t("coupons.expirationDateHint")}
                  error={f.state.meta.errors[0] as string | undefined}
                  className="sm:max-w-xs"
                >
                  <Input type="date" value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} />
                </Field>
              )}
            </form.Field>
          )}
        </FormSection>

        <FormSection title={t("coupons.sectionLimits")} description={t("coupons.sectionLimitsHint")}>
          <form.AppField name="limit">
            {(f) => (
              <f.SelectField
                label={t("coupons.appliesTo")}
                options={[
                  { value: "none", label: t("coupons.limits.none") },
                  { value: "plans", label: t("coupons.limits.plans") },
                  { value: "metrics", label: t("coupons.limits.metrics") },
                ]}
                disabled={applied}
              />
            )}
          </form.AppField>
          {v.limit === "plans" && (
            <form.Field
              name="planIds"
              validators={{
                onSubmit: ({ value, fieldApi }) =>
                  fieldApi.form.getFieldValue("limit") === "plans" && value.length === 0
                    ? t("coupons.pickOne")
                    : undefined,
              }}
            >
              {(f) => (
                <Field label={t("coupons.limits.plans")} error={f.state.meta.errors[0] as string | undefined}>
                  <MultiPicker
                    aria-label={t("coupons.limits.plans")}
                    items={(plans.data?.plans ?? [])
                      .filter((p) => !p.parentId)
                      .map((p) => ({ value: p.id, label: p.name, hint: p.code }))}
                    loading={plans.isPending}
                    value={f.state.value}
                    onChange={(x) => f.handleChange(x)}
                    disabled={applied}
                  />
                </Field>
              )}
            </form.Field>
          )}
          {v.limit === "metrics" && (
            <form.Field
              name="metricIds"
              validators={{
                onSubmit: ({ value, fieldApi }) =>
                  fieldApi.form.getFieldValue("limit") === "metrics" && value.length === 0
                    ? t("coupons.pickOne")
                    : undefined,
              }}
            >
              {(f) => (
                <Field label={t("coupons.limits.metrics")} error={f.state.meta.errors[0] as string | undefined}>
                  <MultiPicker
                    aria-label={t("coupons.limits.metrics")}
                    items={(metrics.data?.billableMetrics ?? []).map((m) => ({
                      value: m.id,
                      label: m.name,
                      hint: m.code,
                    }))}
                    loading={metrics.isPending}
                    value={f.state.value}
                    onChange={(x) => f.handleChange(x)}
                    disabled={applied}
                  />
                </Field>
              )}
            </form.Field>
          )}
        </FormSection>
      </>
    );
  },
});
