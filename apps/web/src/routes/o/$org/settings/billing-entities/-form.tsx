// The billing entity form of the creation and edit pages: identity, legal
// information, address and the defaults of its customers.
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { type BillingEntity, BillingEntitySchema } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import type { ReactNode } from "react";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { countryItems, currencyItems, documentLocaleItems, timeZoneItems } from "~/lib/options.ts";
import { type AddressValues, addressOf, addressValues, changedPaths, str } from "../-lib.ts";

/** The values of the billing entity form. */
export type EntityValues = {
  code: string;
  name: string;
  legalName: string;
  legalNumber: string;
  taxIdentificationNumber: string;
  email: string;
  phone: string;
  address: AddressValues;
  timezone: string;
  defaultCurrency: string;
  documentLocale: string;
  euTaxManagement: boolean;
  einvoicing: boolean;
};

/** The form values of a billing entity, or of a new one. */
export function entityValues(e?: BillingEntity): EntityValues {
  return {
    code: e?.code ?? "",
    name: e?.name ?? "",
    legalName: e?.legalName ?? "",
    legalNumber: e?.legalNumber ?? "",
    taxIdentificationNumber: e?.taxIdentificationNumber ?? "",
    email: e?.email ?? "",
    phone: e?.phone ?? "",
    address: addressValues(e?.address),
    timezone: e?.timezone ?? "UTC",
    defaultCurrency: e?.defaultCurrency ?? "USD",
    documentLocale: e?.documentLocale ?? "en",
    euTaxManagement: e?.euTaxManagement ?? false,
    einvoicing: e?.einvoicing ?? false,
  };
}

const fieldsOf: Partial<Record<keyof EntityValues, string>> = {
  name: "name",
  legalName: "legal_name",
  legalNumber: "legal_number",
  taxIdentificationNumber: "tax_identification_number",
  email: "email",
  phone: "phone",
  address: "address",
  timezone: "timezone",
  defaultCurrency: "default_currency",
  documentLocale: "document_locale",
  euTaxManagement: "eu_tax_management",
  einvoicing: "einvoicing",
};

/** The update mask of the values that changed. */
export function entityChanges(initial: EntityValues, v: EntityValues): string[] {
  return changedPaths(initial, v, fieldsOf);
}

/** The billing entity of the values; empty values are left unset. */
export function entityOf(v: EntityValues, id?: string): BillingEntity {
  const init: MessageInitShape<typeof BillingEntitySchema> = {
    id,
    code: id ? undefined : str(v.code),
    name: str(v.name),
    legalName: str(v.legalName),
    legalNumber: str(v.legalNumber),
    taxIdentificationNumber: str(v.taxIdentificationNumber),
    email: str(v.email),
    phone: str(v.phone),
    address: addressOf(v.address),
    timezone: str(v.timezone),
    defaultCurrency: str(v.defaultCurrency),
    documentLocale: str(v.documentLocale),
    euTaxManagement: v.euTaxManagement,
    einvoicing: v.einvoicing,
  };
  return create(BillingEntitySchema, init);
}

/** A form over the billing entity values. */
export function useEntityForm(defaultValues: EntityValues, onSubmit: (v: EntityValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

/** The sections of the billing entity form; logo is the logo picker. */
export const EntityFields = withForm({
  defaultValues: entityValues(),
  props: { editing: false, logo: null as ReactNode },
  render: function Render({ form, editing, logo }) {
    const t = useT();
    const { locale } = useI18n();
    const required = { onBlur: z.string().trim().min(1, t("common.required")) };
    return (
      <>
        <FormSection title={t("settings.sectionIdentity")} description={t("settings.entityIdentityHint")}>
          <Field label={t("settings.logo")}>{logo}</Field>
          <FieldRow>
            <form.AppField name="name" validators={required}>
              {(f) => <f.TextField label={t("common.name")} />}
            </form.AppField>
            <form.AppField name="code" validators={editing ? undefined : required}>
              {(f) => (
                <f.TextField label={t("common.code")} description={t("settings.codeHint")} mono disabled={editing} />
              )}
            </form.AppField>
          </FieldRow>
        </FormSection>

        <FormSection title={t("settings.sectionLegal")} description={t("settings.sectionLegalHint")}>
          <form.AppField name="legalName">
            {(f) => <f.TextField label={t("settings.legalName")} optional />}
          </form.AppField>
          <FieldRow>
            <form.AppField name="legalNumber">
              {(f) => <f.TextField label={t("settings.legalNumber")} optional />}
            </form.AppField>
            <form.AppField name="taxIdentificationNumber">
              {(f) => <f.TextField label={t("settings.taxId")} optional />}
            </form.AppField>
          </FieldRow>
          <FieldRow>
            <form.AppField name="email">
              {(f) => <f.TextField label={t("settings.contactEmail")} type="email" optional />}
            </form.AppField>
            <form.AppField name="phone">
              {(f) => <f.TextField label={t("settings.phone")} type="tel" optional />}
            </form.AppField>
          </FieldRow>
        </FormSection>

        <FormSection title={t("settings.sectionAddress")} description={t("settings.entityAddressHint")}>
          <form.AppField name="address.line1">
            {(f) => <f.TextField placeholder={t("settings.line1")} aria-label={t("settings.line1")} />}
          </form.AppField>
          <form.AppField name="address.line2">
            {(f) => <f.TextField placeholder={t("settings.line2")} aria-label={t("settings.line2")} />}
          </form.AppField>
          <FieldRow>
            <form.AppField name="address.city">
              {(f) => <f.TextField placeholder={t("settings.city")} aria-label={t("settings.city")} />}
            </form.AppField>
            <form.AppField name="address.zipcode">
              {(f) => <f.TextField placeholder={t("settings.zipcode")} aria-label={t("settings.zipcode")} />}
            </form.AppField>
          </FieldRow>
          <FieldRow>
            <form.AppField name="address.state">
              {(f) => <f.TextField placeholder={t("settings.state")} aria-label={t("settings.state")} />}
            </form.AppField>
            <form.AppField name="address.country">
              {(f) => <f.ComboboxField items={countryItems(locale)} placeholder={t("settings.country")} />}
            </form.AppField>
          </FieldRow>
        </FormSection>

        <FormSection title={t("settings.sectionDefaults")} description={t("settings.sectionDefaultsHint")}>
          <FieldRow>
            <form.AppField name="defaultCurrency">
              {(f) => <f.ComboboxField label={t("settings.defaultCurrency")} items={currencyItems(locale)} />}
            </form.AppField>
            <form.AppField name="timezone">
              {(f) => <f.ComboboxField label={t("common.timezone")} items={timeZoneItems()} />}
            </form.AppField>
          </FieldRow>
          <FieldRow>
            <form.AppField name="documentLocale">
              {(f) => (
                <f.ComboboxField
                  label={t("settings.documentLocale")}
                  description={t("settings.documentLocaleHint")}
                  items={documentLocaleItems(locale)}
                />
              )}
            </form.AppField>
            <div />
          </FieldRow>
        </FormSection>

        <FormSection title={t("settings.sectionCompliance")} description={t("settings.sectionComplianceHint")}>
          <form.AppField name="euTaxManagement">
            {(f) => <f.SwitchField label={t("settings.euTax")} description={t("settings.euTaxHint")} />}
          </form.AppField>
          <form.AppField name="einvoicing">
            {(f) => <f.SwitchField label={t("settings.einvoicing")} description={t("settings.einvoicingHint")} />}
          </form.AppField>
        </FormSection>
      </>
    );
  },
});
