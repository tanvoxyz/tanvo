// The add-on form, shared by the creation and edit pages.
import { create } from "@bufbuild/protobuf";
import { useStore } from "@tanstack/react-form";
import { type AddOn, AddOnSchema } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { useState } from "react";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { currencyItems } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { changedPaths, codeOf, decimalSchema, str, TaxesInput } from "../plans/-kit.tsx";

/** The values of the add-on form. */
export type AddOnValues = {
  name: string;
  code: string;
  description: string;
  invoiceDisplayName: string;
  amount: string;
  currency: string;
  taxIds: string[];
};

/** The values of an add-on; a new one when a is unset. */
export function addOnValues(a?: AddOn): AddOnValues {
  return {
    name: a?.name ?? "",
    code: a?.code ?? "",
    description: a?.description ?? "",
    invoiceDisplayName: a?.invoiceDisplayName ?? "",
    amount: a?.amount?.amount ?? "",
    currency: a?.amount?.currency ?? "",
    taxIds: [...(a?.taxIds ?? [])],
  };
}

/** The add-on the values describe. */
export function addOnOf(v: AddOnValues, id?: string): AddOn {
  return create(AddOnSchema, {
    id,
    name: v.name.trim(),
    code: v.code.trim(),
    description: str(v.description),
    invoiceDisplayName: str(v.invoiceDisplayName),
    amount: { amount: v.amount.trim(), currency: v.currency },
    taxIds: v.taxIds,
  });
}

const fieldsOf: Partial<Record<keyof AddOnValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  invoiceDisplayName: ["invoice_display_name"],
  amount: ["amount"],
  currency: ["amount"],
  taxIds: ["tax_ids"],
};

/** The update mask of the values that changed. */
export function addOnChanges(initial: AddOnValues, v: AddOnValues): string[] {
  return changedPaths(fieldsOf, initial, v);
}

/** Maps the API's field paths to the form's. */
export function addOnFieldName(path: string): string | undefined {
  const p = path.replace(/^addOn\./, "");
  if (p === "amount.amount") return "amount";
  if (p === "amount.currency") return "currency";
  return p;
}

/** A new form over the add-on values. */
export function useAddOnForm(defaultValues: AddOnValues, onSubmit: (v: AddOnValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

/** The sections of the add-on form; editing keeps the code as it is. */
export const AddOnFields = withForm({
  defaultValues: addOnValues(),
  props: { editing: false },
  render: function Render({ form, editing }) {
    const t = useT();
    const org = useOrg();
    const { locale } = useI18n();
    const [codeTouched, setCodeTouched] = useState(editing);
    const currency = useStore(form.store, (s) => s.values.currency);
    const required = z.string().trim().min(1, t("common.required"));
    const amount = decimalSchema(t("common.required"), t("plans.props.invalidNumber"));
    return (
      <>
        <FormSection title={t("addOns.sectionSettings")} description={t("addOns.sectionSettingsHint")}>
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
              {(f) => <f.TextField label={t("common.name")} placeholder={t("addOns.namePlaceholder")} />}
            </form.AppField>
            <form.AppField
              name="code"
              validators={{ onBlur: required, onSubmit: required }}
              listeners={{ onChange: () => setCodeTouched(true) }}
            >
              {(f) => <f.TextField label={t("common.code")} description={t("addOns.codeHint")} mono />}
            </form.AppField>
          </FieldRow>
          <form.AppField name="description">
            {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
          </form.AppField>
        </FormSection>
        <FormSection title={t("addOns.sectionPrice")} description={t("addOns.sectionPriceHint")}>
          <FieldRow>
            <form.AppField name="amount" validators={{ onBlur: amount, onSubmit: amount }}>
              {(f) => (
                <f.TextField label={t("addOns.amount")} mono inputMode="decimal" prefix={currency} placeholder="0" />
              )}
            </form.AppField>
            <form.AppField name="currency" validators={{ onSubmit: required }}>
              {(f) => (
                <f.ComboboxField
                  label={t("common.currency")}
                  items={currencyItems(locale)}
                  placeholder={t("common.select")}
                />
              )}
            </form.AppField>
          </FieldRow>
          <form.AppField name="invoiceDisplayName">
            {(f) => (
              <f.TextField label={t("plans.invoiceDisplayName")} description={t("addOns.displayNameHint")} optional />
            )}
          </form.AppField>
          <form.Field name="taxIds">
            {(f) => (
              <Field label={t("plans.taxes")} description={t("addOns.taxesHint")} optional>
                <TaxesInput
                  value={f.state.value}
                  onChange={(v) => f.handleChange(v)}
                  disabled={!org.can("organization:taxes:read")}
                />
              </Field>
            )}
          </form.Field>
        </FormSection>
      </>
    );
  },
});
