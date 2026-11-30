// The rate card form, shared by the creation and edit pages: the priced
// product, currency and billing, and on creation the first rate.
import { create } from "@bufbuild/protobuf";
import { useQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { RegroupPaidFees } from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import { PricingUnitService } from "@tanvo/proto/tanvo/catalog/v1/pricing_unit_pb";
import { ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { BillingTiming, type RateCard, RateCardSchema } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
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
import { changedPaths, codeOf, str, TaxesInput } from "../../plans/-kit.tsx";
import { inAdvance, productTypeKey } from "../-lib.ts";
import { type RateContext, RateFields, rateErrors, rateOf, rateValues, useRateMessages } from "../-rates.tsx";

/** The values of the rate card form. */
export type RateCardValues = {
  name: string;
  code: string;
  description: string;
  productId: string;
  productFilterId: string;
  currency: string;
  timing: "arrears" | "advance";
  proration: boolean;
  displayOnInvoice: boolean;
  regroup: boolean;
  pricingUnitId: string;
  taxIds: string[];
  rate: ReturnType<typeof rateValues>;
};

const NONE = "__none__";

/** The values of a rate card; a new one, for productId when given, when c is unset. */
export function rateCardValues(c?: RateCard, productId = ""): RateCardValues {
  return {
    name: c?.name ?? "",
    code: c?.code ?? "",
    description: c?.description ?? "",
    productId: c?.productId ?? productId,
    productFilterId: c?.productFilterId || NONE,
    currency: c?.currency ?? "",
    timing: c && inAdvance(c.billingTiming) ? "advance" : "arrears",
    proration: c?.proration ?? false,
    displayOnInvoice: c?.displayOnInvoice ?? true,
    regroup: c?.regroupPaidFees === RegroupPaidFees.INVOICE,
    pricingUnitId: c?.pricingUnitId || NONE,
    taxIds: [...(c?.taxIds ?? [])],
    rate: rateValues(),
  };
}

/** The rate context of the values, given whether the product is fixed. */
export function contextOf(v: RateCardValues, fixed: boolean): RateContext {
  return { fixed, arrears: v.timing === "arrears", pricingUnit: v.pricingUnitId !== NONE };
}

/** The rate card the values describe; with its first rate on creation. */
export function rateCardOf(v: RateCardValues, opts: { id?: string; fixed: boolean; withRate: boolean }): RateCard {
  const advance = v.timing === "advance";
  return create(RateCardSchema, {
    id: opts.id,
    name: v.name.trim(),
    code: v.code.trim(),
    description: str(v.description),
    productId: opts.id ? undefined : v.productId,
    productFilterId: opts.id || v.productFilterId === NONE ? undefined : v.productFilterId,
    currency: v.currency,
    billingTiming: advance ? BillingTiming.ADVANCE : BillingTiming.ARREARS,
    proration: v.proration,
    displayOnInvoice: v.displayOnInvoice,
    regroupPaidFees: advance && v.regroup && !opts.fixed ? RegroupPaidFees.INVOICE : RegroupPaidFees.UNSPECIFIED,
    pricingUnitId: v.pricingUnitId === NONE ? undefined : v.pricingUnitId,
    taxIds: v.taxIds,
    rates: opts.withRate ? [rateOf(v.rate, contextOf(v, opts.fixed))] : [],
  });
}

const fieldsOf: Partial<Record<keyof RateCardValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  currency: ["currency"],
  timing: ["billing_timing", "regroup_paid_fees"],
  proration: ["proration"],
  displayOnInvoice: ["display_on_invoice"],
  regroup: ["regroup_paid_fees"],
  pricingUnitId: ["pricing_unit_id"],
  taxIds: ["tax_ids"],
};

/** The update mask of the values that changed. */
export function rateCardChanges(initial: RateCardValues, v: RateCardValues): string[] {
  return changedPaths(fieldsOf, initial, v);
}

/** Maps the API's field paths to the form's. */
export function rateCardFieldName(path: string): string | undefined {
  const p = path.replace(/^rateCard\./, "").replace(/^rates\.\d+\./, "rate.");
  if (p === "billingTiming") return "timing";
  if (p === "regroupPaidFees") return "regroup";
  return p;
}

/** A new form over the rate card values. */
export function useRateCardForm(defaultValues: RateCardValues, onSubmit: (v: RateCardValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

/** Whether the product of the id is fixed, from the products picked from. */
export function useProducts() {
  return useQuery(ProductService.method.listProducts, { pageSize: 1000 }).data?.products ?? [];
}

/**
 * The sections of the rate card form. editing keeps the product; locked
 * (the card has rates) keeps the currency, billing and pricing unit.
 */
export const RateCardFields = withForm({
  defaultValues: rateCardValues(),
  props: { editing: false, locked: false },
  render: function Render({ form, editing, locked }) {
    const t = useT();
    const org = useOrg();
    const { locale } = useI18n();
    const messages = useRateMessages();
    const [codeTouched, setCodeTouched] = useState(editing);
    const products = useProducts();
    const productId = useStore(form.store, (s) => s.values.productId);
    const values = useStore(form.store, (s) => s.values);
    const showErrors = useStore(form.store, (s) => s.submissionAttempts > 0);
    const product = products.find((p) => p.id === productId);
    const fixed = product ? productTypeKey(product.productType) === "fixed" : false;
    const filters = useQuery(
      ProductService.method.listProductFilters,
      { productId, pageSize: 1000 },
      { enabled: !editing && !!productId && !fixed && org.can("product_filters:read") },
    ).data?.filters;
    const units = useQuery(
      PricingUnitService.method.listPricingUnits,
      { pageSize: 1000 },
      { enabled: org.can("pricing_units:read") },
    ).data?.pricingUnits;
    const required = z.string().trim().min(1, t("common.required"));
    const ctx = contextOf(values, fixed);
    const unit = units?.find((u) => u.id === values.pricingUnitId);
    return (
      <>
        {locked && <Callout tone="info">{t("products.rateCards.lockedHint")}</Callout>}
        <FormSection
          title={t("products.rateCards.sectionSettings")}
          description={t("products.rateCards.sectionSettingsHint")}
        >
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
              {(f) => <f.TextField label={t("common.name")} />}
            </form.AppField>
            <form.AppField
              name="code"
              validators={{ onBlur: required, onSubmit: required }}
              listeners={{ onChange: () => setCodeTouched(true) }}
            >
              {(f) => <f.TextField label={t("common.code")} mono />}
            </form.AppField>
          </FieldRow>
          <form.AppField name="description">
            {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
          </form.AppField>
          <FieldRow>
            <form.AppField name="productId" validators={{ onSubmit: required }}>
              {(f) => (
                <f.ComboboxField
                  label={t("products.rateCards.product")}
                  items={products.map((p) => ({ value: p.id, label: p.name, hint: p.code }))}
                  placeholder={t("common.select")}
                  disabled={editing}
                />
              )}
            </form.AppField>
            {!fixed && (filters?.length ?? 0) > 0 && (
              <form.AppField name="productFilterId">
                {(f) => (
                  <f.SelectField
                    label={t("products.rateCards.filter")}
                    description={t("products.rateCards.filterHint")}
                    optional
                    options={[
                      { value: NONE, label: t("products.rateCards.noFilter") },
                      ...(filters ?? []).map((x) => ({ value: x.id, label: x.name, hint: x.code })),
                    ]}
                    disabled={editing}
                  />
                )}
              </form.AppField>
            )}
          </FieldRow>
          <FieldRow>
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
            {org.can("pricing_units:read") && (
              <form.AppField name="pricingUnitId">
                {(f) => (
                  <f.SelectField
                    label={t("plans.charges.pricingUnit")}
                    description={t("plans.charges.pricingUnitHint")}
                    optional
                    options={[
                      { value: NONE, label: t("products.rateCards.cardCurrency") },
                      ...(units ?? []).map((u) => ({ value: u.id, label: u.name, hint: u.shortName })),
                    ]}
                    disabled={locked}
                  />
                )}
              </form.AppField>
            )}
          </FieldRow>
        </FormSection>

        <FormSection
          title={t("products.rateCards.sectionBilling")}
          description={t("products.rateCards.sectionBillingHint")}
        >
          <form.Field name="timing">
            {(f) => (
              <Field label={t("plans.charges.timing")}>
                <RadioGroup
                  cards
                  aria-label={t("plans.charges.timing")}
                  disabled={locked}
                  value={f.state.value}
                  onValueChange={(v) => f.handleChange(v)}
                  options={[
                    {
                      value: "arrears",
                      label: t("plans.charges.inArrears"),
                      description: t("plans.fixed.inArrearsHint"),
                    },
                    {
                      value: "advance",
                      label: t("plans.charges.inAdvance"),
                      description: t("plans.fixed.inAdvanceHint"),
                    },
                  ]}
                />
              </Field>
            )}
          </form.Field>
          {values.timing === "advance" && !fixed && (
            <form.AppField name="regroup">
              {(f) => (
                <f.SwitchField
                  label={t("plans.charges.invoicing.regroup")}
                  description={t("plans.charges.invoicing.regroupHint")}
                  disabled={locked}
                />
              )}
            </form.AppField>
          )}
          <form.AppField name="proration">
            {(f) => (
              <f.SwitchField
                label={t("plans.charges.prorated")}
                description={t("products.rateCards.prorationHint")}
                disabled={locked}
              />
            )}
          </form.AppField>
          <form.AppField name="displayOnInvoice">
            {(f) => (
              <f.SwitchField
                label={t("products.rateCards.displayOnInvoice")}
                description={t("products.rateCards.displayOnInvoiceHint")}
                disabled={locked}
              />
            )}
          </form.AppField>
          <form.Field name="taxIds">
            {(f) => (
              <Field label={t("plans.taxes")} optional>
                <TaxesInput
                  value={f.state.value}
                  onChange={(v) => f.handleChange(v)}
                  disabled={!org.can("organization:taxes:read")}
                />
              </Field>
            )}
          </form.Field>
        </FormSection>

        {!editing && (
          <FormSection
            title={t("products.rateCards.sectionRate")}
            description={t("products.rateCards.sectionRateHint")}
          >
            <form.Field
              name="rate"
              validators={{
                onSubmit: ({ fieldApi }) => {
                  const v = fieldApi.form.state.values;
                  return Object.keys(rateErrors(v.rate, contextOf(v, fixed), messages)).length
                    ? t("plans.props.invalidNumber")
                    : undefined;
                },
              }}
            >
              {(f) => (
                <RateFields
                  value={f.state.value}
                  onChange={(v) => f.handleChange(v)}
                  ctx={ctx}
                  currency={unit?.shortName ?? values.currency}
                  errors={rateErrors(f.state.value, ctx, messages)}
                  show={showErrors}
                />
              )}
            </form.Field>
          </FormSection>
        )}
      </>
    );
  },
});
