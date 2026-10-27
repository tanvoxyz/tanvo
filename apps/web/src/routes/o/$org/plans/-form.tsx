// The plan form, shared by the creation, duplication and edit pages: the
// settings and subscription fee here, the charges and advanced sections in
// their own modules.
import { useStore } from "@tanstack/react-form";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { useState } from "react";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { currencyItems } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { Commitment, Metadata, Thresholds } from "./-advanced.tsx";
import { UsageCharges } from "./-charges.tsx";
import { Entitlements } from "./-entitlements.tsx";
import { FixedCharges } from "./-fixed.tsx";
import { codeOf, DECIMAL, INTEGER, TaxesInput } from "./-kit.tsx";
import { intervalKeys, longIntervals, type PlanValues, planValues } from "./-lib.ts";

/** A new form over the plan values. */
export function usePlanForm(defaultValues: PlanValues, onSubmit: (values: PlanValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

/**
 * The sections of the plan form. locked keeps what a plan with subscriptions
 * may not change (interval, currency, fee timing); editing keeps the code.
 */
export const PlanFields = withForm({
  defaultValues: planValues(),
  props: { editing: false, locked: false },
  render: function Render({ form, editing, locked }) {
    const t = useT();
    const org = useOrg();
    const { locale } = useI18n();
    const [codeTouched, setCodeTouched] = useState(editing);
    const interval = useStore(form.store, (s) => s.values.interval);
    const currency = useStore(form.store, (s) => s.values.currency);
    const showErrors = useStore(form.store, (s) => s.submissionAttempts > 0);
    const required = z.string().trim().min(1, t("common.required"));
    const long = longIntervals.includes(interval);
    return (
      <>
        {locked && <Callout tone="info">{t("plans.lockedHint")}</Callout>}
        <FormSection title={t("plans.sectionSettings")} description={t("plans.sectionSettingsHint")}>
          <FieldRow>
            <form.AppField
              name="name"
              validators={{ onBlur: required }}
              listeners={{
                onChange: ({ value }) => {
                  if (!codeTouched) form.setFieldValue("code", codeOf(value));
                },
              }}
            >
              {(f) => <f.TextField label={t("common.name")} placeholder={t("plans.namePlaceholder")} />}
            </form.AppField>
            <form.AppField
              name="code"
              validators={{ onBlur: required }}
              listeners={{ onChange: () => setCodeTouched(true) }}
            >
              {(f) => <f.TextField label={t("common.code")} description={t("plans.codeHint")} mono />}
            </form.AppField>
          </FieldRow>
          <form.AppField name="description">
            {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
          </form.AppField>
          <FieldRow>
            <form.AppField name="interval">
              {(f) => (
                <f.SelectField
                  label={t("plans.interval")}
                  options={intervalKeys.map((k) => ({ value: k, label: t(`plans.intervals.${k}`) }))}
                  disabled={locked}
                />
              )}
            </form.AppField>
            <form.AppField name="currency" validators={{ onSubmit: required }}>
              {(f) => (
                <f.ComboboxField
                  label={t("common.currency")}
                  items={currencyItems(locale)}
                  placeholder={t("common.select")}
                  disabled={locked}
                />
              )}
            </form.AppField>
          </FieldRow>
          <form.Field name="taxIds">
            {(f) => (
              <Field label={t("plans.taxes")} description={t("plans.taxesHint")} optional>
                <TaxesInput
                  value={f.state.value}
                  onChange={(v) => f.handleChange(v)}
                  disabled={!org.can("organization:taxes:read")}
                />
              </Field>
            )}
          </form.Field>
        </FormSection>

        <FormSection title={t("plans.sectionFee")} description={t("plans.sectionFeeHint")}>
          <FieldRow>
            <form.AppField
              name="amount"
              validators={{
                onBlur: ({ value }) =>
                  !value.trim()
                    ? t("common.required")
                    : DECIMAL.test(value.trim())
                      ? undefined
                      : t("plans.props.invalidNumber"),
              }}
            >
              {(f) => (
                <f.TextField
                  label={t("plans.feeAmount")}
                  description={t("plans.feeAmountHint")}
                  mono
                  inputMode="decimal"
                  prefix={currency}
                  placeholder="0"
                />
              )}
            </form.AppField>
            <form.AppField
              name="trialPeriodDays"
              validators={{
                onBlur: ({ value }) =>
                  value.trim() && !INTEGER.test(value.trim()) ? t("plans.props.invalidNumber") : undefined,
              }}
            >
              {(f) => (
                <f.TextField
                  label={t("plans.trial")}
                  description={t("plans.trialHint")}
                  optional
                  mono
                  inputMode="numeric"
                  suffix={t("plans.daysUnit")}
                />
              )}
            </form.AppField>
          </FieldRow>
          <form.Field name="payInAdvance">
            {(f) => (
              <Field label={t("plans.feeTiming")}>
                <RadioGroup
                  cards
                  aria-label={t("plans.feeTiming")}
                  disabled={locked}
                  value={f.state.value ? "advance" : "arrears"}
                  onValueChange={(v) => f.handleChange(v === "advance")}
                  options={[
                    { value: "advance", label: t("plans.charges.inAdvance"), description: t("plans.feeAdvanceHint") },
                    { value: "arrears", label: t("plans.charges.inArrears"), description: t("plans.feeArrearsHint") },
                  ]}
                />
              </Field>
            )}
          </form.Field>
          <form.AppField name="invoiceDisplayName">
            {(f) => (
              <f.TextField label={t("plans.invoiceDisplayName")} description={t("plans.feeDisplayHint")} optional />
            )}
          </form.AppField>
        </FormSection>

        <FormSection title={t("plans.sectionFixed")} description={t("plans.sectionFixedHint")}>
          {long && (
            <form.AppField name="billFixedChargesMonthly">
              {(f) => (
                <f.SwitchField label={t("plans.billFixedMonthly")} description={t("plans.billFixedMonthlyHint")} />
              )}
            </form.AppField>
          )}
          <FixedCharges form={form} showErrors={showErrors} editing={editing} />
        </FormSection>

        <FormSection title={t("plans.sectionCharges")} description={t("plans.sectionChargesHint")}>
          {long && (
            <form.AppField name="billChargesMonthly">
              {(f) => (
                <f.SwitchField label={t("plans.billChargesMonthly")} description={t("plans.billChargesMonthlyHint")} />
              )}
            </form.AppField>
          )}
          <UsageCharges form={form} showErrors={showErrors} />
        </FormSection>

        <FormSection title={t("plans.sectionThresholds")} description={t("plans.sectionThresholdsHint")}>
          <Thresholds form={form} />
        </FormSection>

        <FormSection title={t("plans.sectionCommitment")} description={t("plans.sectionCommitmentHint")}>
          <Commitment form={form} />
        </FormSection>

        {org.can("features:read") && (
          <FormSection title={t("plans.sectionEntitlements")} description={t("plans.sectionEntitlementsHint")}>
            <Entitlements form={form} />
          </FormSection>
        )}

        <FormSection title={t("common.metadata")} description={t("plans.metadataHint")}>
          <Metadata form={form} />
        </FormSection>
      </>
    );
  },
});
