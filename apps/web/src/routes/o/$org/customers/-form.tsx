// The customer form, shared by the creation and edit pages.
import { create, isFieldSet, type MessageInitShape } from "@bufbuild/protobuf";
import { useQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import type { Address } from "@tanvo/proto/tanvo/common/v1/types_pb";
import { AccountType, type Customer, CustomerSchema, CustomerType } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Button } from "@tanvo/ui/button";
import { Checkbox } from "@tanvo/ui/checkbox";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { countryItems, currencyItems, documentLocaleItems, timeZoneItems } from "~/lib/options.ts";

type AddressValues = { line1: string; line2: string; city: string; state: string; zipcode: string; country: string };

/** The values of the customer form: strings, an empty one leaving the field unset. */
export type CustomerValues = {
  customerType: "company" | "individual";
  name: string;
  firstname: string;
  lastname: string;
  externalId: string;
  billingEntityId: string;
  partner: boolean;
  email: string;
  phone: string;
  url: string;
  legalName: string;
  legalNumber: string;
  taxIdentificationNumber: string;
  billingAddress: AddressValues;
  shippingSame: boolean;
  shippingAddress: AddressValues;
  currency: string;
  timezone: string;
  documentLocale: string;
  netPaymentTermDays: string;
  invoiceGracePeriodDays: string;
  metadata: { key: string; value: string; displayInInvoice: boolean }[];
};

const addressKeys = ["line1", "line2", "city", "state", "zipcode", "country"] as const;

function addressValues(a: Address | undefined): AddressValues {
  return {
    line1: a?.line1 ?? "",
    line2: a?.line2 ?? "",
    city: a?.city ?? "",
    state: a?.state ?? "",
    zipcode: a?.zipcode ?? "",
    country: a?.country ?? "",
  };
}

const sameAddress = (a: AddressValues, b: AddressValues) => addressKeys.every((k) => a[k] === b[k]);

/** The form values of a customer, or of a new one. */
export function customerValues(c?: Customer): CustomerValues {
  const billing = addressValues(c?.billingAddress);
  const shipping = addressValues(c?.shippingAddress);
  const days = (field: "netPaymentTermDays" | "invoiceGracePeriodDays") =>
    c && isFieldSet(c, CustomerSchema.field[field]) ? String(c[field]) : "";
  return {
    customerType: c?.customerType === CustomerType.INDIVIDUAL ? "individual" : "company",
    name: c?.name ?? "",
    firstname: c?.firstname ?? "",
    lastname: c?.lastname ?? "",
    externalId: c?.externalId ?? "",
    billingEntityId: c?.billingEntityId ?? "",
    partner: c?.accountType === AccountType.PARTNER,
    email: c?.email ?? "",
    phone: c?.phone ?? "",
    url: c?.url ?? "",
    legalName: c?.legalName ?? "",
    legalNumber: c?.legalNumber ?? "",
    taxIdentificationNumber: c?.taxIdentificationNumber ?? "",
    billingAddress: billing,
    shippingSame: !c || sameAddress(billing, shipping) || addressKeys.every((k) => !shipping[k]),
    shippingAddress: shipping,
    currency: c?.currency ?? "",
    timezone: c?.timezone ?? "",
    documentLocale: c?.documentLocale ?? "",
    netPaymentTermDays: days("netPaymentTermDays"),
    invoiceGracePeriodDays: days("invoiceGracePeriodDays"),
    metadata: (c?.metadata ?? []).map((m) => ({ key: m.key, value: m.value, displayInInvoice: m.displayInInvoice })),
  };
}

// The message fields each form value writes.
const fieldsOf: Record<keyof CustomerValues, string[]> = {
  customerType: ["customer_type"],
  name: ["name"],
  firstname: ["firstname"],
  lastname: ["lastname"],
  externalId: ["external_id"],
  billingEntityId: ["billing_entity_id"],
  partner: ["account_type"],
  email: ["email"],
  phone: ["phone"],
  url: ["url"],
  legalName: ["legal_name"],
  legalNumber: ["legal_number"],
  taxIdentificationNumber: ["tax_identification_number"],
  billingAddress: ["billing_address"],
  shippingSame: ["shipping_address"],
  shippingAddress: ["shipping_address"],
  currency: ["currency"],
  timezone: ["timezone"],
  documentLocale: ["document_locale"],
  netPaymentTermDays: ["net_payment_term_days"],
  invoiceGracePeriodDays: ["invoice_grace_period_days"],
  metadata: ["metadata"],
};

/** The customer the values describe; empty values are left unset. */
export function customerOf(v: CustomerValues, id?: string): Customer {
  const address = (a: AddressValues) =>
    addressKeys.some((k) => a[k].trim())
      ? Object.fromEntries(addressKeys.flatMap((k) => (a[k].trim() ? [[k, a[k].trim()]] : [])))
      : undefined;
  // Empty strings stay unset: a set empty string is a value, which most fields reject.
  const str = (x: string) => x.trim() || undefined;
  const init: MessageInitShape<typeof CustomerSchema> = {
    id,
    customerType: v.customerType === "individual" ? CustomerType.INDIVIDUAL : CustomerType.COMPANY,
    accountType: v.partner ? AccountType.PARTNER : AccountType.CUSTOMER,
    name: str(v.name),
    firstname: str(v.firstname),
    lastname: str(v.lastname),
    externalId: str(v.externalId),
    billingEntityId: str(v.billingEntityId),
    email: str(v.email),
    phone: str(v.phone),
    url: str(v.url),
    legalName: str(v.legalName),
    legalNumber: str(v.legalNumber),
    taxIdentificationNumber: str(v.taxIdentificationNumber),
    billingAddress: address(v.billingAddress),
    shippingAddress: address(v.shippingSame ? v.billingAddress : v.shippingAddress),
    currency: str(v.currency),
    timezone: str(v.timezone),
    documentLocale: str(v.documentLocale),
    metadata: v.metadata.filter((m) => m.key.trim()).map((m) => ({ ...m, key: m.key.trim() })),
  };
  if (v.netPaymentTermDays !== "") init.netPaymentTermDays = Number(v.netPaymentTermDays);
  if (v.invoiceGracePeriodDays !== "") init.invoiceGracePeriodDays = Number(v.invoiceGracePeriodDays);
  return create(CustomerSchema, init);
}

/** The update mask of the values that changed from initial. */
export function changedFields(initial: CustomerValues, v: CustomerValues): string[] {
  const paths = new Set<string>();
  for (const key of Object.keys(fieldsOf) as (keyof CustomerValues)[]) {
    if (JSON.stringify(initial[key]) !== JSON.stringify(v[key])) for (const f of fieldsOf[key]) paths.add(f);
  }
  // The shipping address follows the billing address while it is the same.
  if (v.shippingSame && paths.has("billing_address")) paths.add("shipping_address");
  return [...paths];
}

/** Maps the API's field paths (customer.billingAddress.line1) to the form's. */
export function customerFieldName(path: string): string | undefined {
  const rest = path.replace(/^customer\./, "");
  if (rest === "accountType") return "partner";
  return rest;
}

/** A new form over the customer values. */
export function useCustomerForm(defaultValues: CustomerValues, onSubmit: (values: CustomerValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

const daysSchema = z.string().regex(/^(\d{1,3})?$/);

/** The sections of the customer form. */
export const CustomerFields = withForm({
  defaultValues: customerValues(),
  props: { editing: false, currencyLocked: false },
  render: function Render({ form, editing, currencyLocked }) {
    const t = useT();
    const { locale } = useI18n();
    const entities = useQuery(BillingEntityService.method.listBillingEntities, {
      pageSize: 100,
      filter: "archived = false",
    });
    const entityOptions = (entities.data?.billingEntities ?? []).map((e) => ({
      value: e.id,
      label: e.name || e.code,
      hint: e.isDefault ? t("common.default") : undefined,
    }));
    const individual = useStore(form.store, (s) => s.values.customerType === "individual");
    const shippingSame = useStore(form.store, (s) => s.values.shippingSame);
    const metadataCount = useStore(form.store, (s) => s.values.metadata.length);
    const days = { onChange: daysSchema };
    return (
      <>
        <FormSection title={t("customers.sectionGeneral")} description={t("customers.sectionGeneralHint")}>
          <form.AppField name="customerType">
            {(f) => (
              <f.RadioField
                label={t("customers.type")}
                cards
                options={[
                  { value: "company", label: t("customers.type.company") },
                  { value: "individual", label: t("customers.type.individual") },
                ]}
              />
            )}
          </form.AppField>
          {individual ? (
            <FieldRow>
              <form.AppField name="firstname">{(f) => <f.TextField label={t("customers.firstname")} />}</form.AppField>
              <form.AppField name="lastname">{(f) => <f.TextField label={t("customers.lastname")} />}</form.AppField>
            </FieldRow>
          ) : null}
          <form.AppField name="name">{(f) => <f.TextField label={t("customers.name")} />}</form.AppField>
          <form.AppField name="externalId" validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}>
            {(f) => (
              <f.TextField
                label={t("customers.externalId")}
                description={t("customers.externalIdHint")}
                mono
                disabled={editing}
              />
            )}
          </form.AppField>
          {entityOptions.length > 1 && (
            <form.AppField name="billingEntityId">
              {(f) => (
                <f.SelectField
                  label={t("customers.billingEntity")}
                  description={t("customers.billingEntityHint")}
                  options={entityOptions}
                  placeholder={t("common.default")}
                  optional
                />
              )}
            </form.AppField>
          )}
          <form.AppField name="partner">
            {(f) => <f.SwitchField label={t("customers.partner")} description={t("customers.partnerHint")} />}
          </form.AppField>
        </FormSection>

        <FormSection title={t("customers.sectionContact")} description={t("customers.sectionContactHint")}>
          <form.AppField name="email">
            {(f) => <f.TextField label={t("customers.email")} description={t("customers.emailHint")} optional />}
          </form.AppField>
          <FieldRow>
            <form.AppField name="phone">
              {(f) => <f.TextField label={t("customers.phone")} type="tel" optional />}
            </form.AppField>
            <form.AppField name="url">
              {(f) => <f.TextField label={t("customers.url")} type="url" optional />}
            </form.AppField>
          </FieldRow>
        </FormSection>

        <FormSection title={t("customers.sectionLegal")} description={t("customers.sectionLegalHint")}>
          <form.AppField name="legalName">
            {(f) => <f.TextField label={t("customers.legalName")} optional />}
          </form.AppField>
          <FieldRow>
            <form.AppField name="legalNumber">
              {(f) => <f.TextField label={t("customers.legalNumber")} optional />}
            </form.AppField>
            <form.AppField name="taxIdentificationNumber">
              {(f) => <f.TextField label={t("customers.taxId")} optional />}
            </form.AppField>
          </FieldRow>
        </FormSection>

        <FormSection title={t("customers.sectionAddress")} description={t("customers.sectionAddressHint")}>
          <AddressFields form={form} prefix="billingAddress" title={t("customers.billingAddress")} locale={locale} />
          <form.AppField name="shippingSame">
            {(f) => <f.SwitchField label={t("customers.sameAsBilling")} />}
          </form.AppField>
          {!shippingSame && (
            <AddressFields
              form={form}
              prefix="shippingAddress"
              title={t("customers.shippingAddress")}
              locale={locale}
            />
          )}
        </FormSection>

        <FormSection title={t("customers.sectionBilling")} description={t("customers.sectionBillingHint")}>
          <FieldRow>
            <form.AppField name="currency">
              {(f) => (
                <f.ComboboxField
                  label={t("customers.currency")}
                  description={t("customers.currencyHint")}
                  items={currencyItems(locale)}
                  disabled={currencyLocked}
                  optional
                />
              )}
            </form.AppField>
            <form.AppField name="timezone">
              {(f) => <f.ComboboxField label={t("customers.timezone")} items={timeZoneItems()} optional />}
            </form.AppField>
          </FieldRow>
          <FieldRow>
            <form.AppField name="documentLocale">
              {(f) => (
                <f.ComboboxField label={t("customers.documentLocale")} items={documentLocaleItems(locale)} optional />
              )}
            </form.AppField>
            <div />
          </FieldRow>
          <FieldRow>
            <form.AppField name="netPaymentTermDays" validators={days}>
              {(f) => <f.TextField label={t("customers.netPaymentTerm")} inputMode="numeric" optional />}
            </form.AppField>
            <form.AppField name="invoiceGracePeriodDays" validators={days}>
              {(f) => (
                <f.TextField
                  label={t("customers.gracePeriod")}
                  description={t("customers.gracePeriodHint")}
                  inputMode="numeric"
                  optional
                />
              )}
            </form.AppField>
          </FieldRow>
        </FormSection>

        <FormSection title={t("customers.sectionMetadata")} description={t("customers.sectionMetadataHint")}>
          <form.Field name="metadata" mode="array">
            {(list) => (
              <div className="flex flex-col gap-2">
                {list.state.value.map((_, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: TanStack Form addresses array items by index.
                  <div key={i} className="grid grid-cols-[1fr_1fr_auto_auto] items-center gap-2">
                    <form.Field name={`metadata[${i}].key`}>
                      {(f) => (
                        <Input
                          size="sm"
                          aria-label={t("common.key")}
                          placeholder={t("common.key")}
                          value={f.state.value}
                          onChange={(e) => f.handleChange(e.target.value)}
                          maxLength={20}
                        />
                      )}
                    </form.Field>
                    <form.Field name={`metadata[${i}].value`}>
                      {(f) => (
                        <Input
                          size="sm"
                          aria-label={t("common.value")}
                          placeholder={t("common.value")}
                          value={f.state.value}
                          onChange={(e) => f.handleChange(e.target.value)}
                          maxLength={100}
                        />
                      )}
                    </form.Field>
                    <form.Field name={`metadata[${i}].displayInInvoice`}>
                      {(f) => (
                        <Checkbox
                          label={t("customers.displayInInvoice")}
                          checked={f.state.value}
                          onCheckedChange={(c) => f.handleChange(c)}
                        />
                      )}
                    </form.Field>
                    <Button
                      variant="ghost"
                      size="sm"
                      icon="delete"
                      aria-label={t("common.remove")}
                      onClick={() => list.removeValue(i)}
                    />
                  </div>
                ))}
                {metadataCount < 5 && (
                  <div>
                    <Button
                      variant="secondary"
                      size="sm"
                      icon="add"
                      onClick={() => list.pushValue({ key: "", value: "", displayInInvoice: false })}
                    >
                      {t("common.add")}
                    </Button>
                  </div>
                )}
              </div>
            )}
          </form.Field>
        </FormSection>
      </>
    );
  },
});

const AddressFields = withForm({
  defaultValues: customerValues(),
  props: { prefix: "billingAddress" as "billingAddress" | "shippingAddress", title: "", locale: "en" },
  render: function Render({ form, prefix, title, locale }) {
    const t = useT();
    return (
      <Field label={title}>
        <div className="flex flex-col gap-3 pt-1">
          <form.AppField name={`${prefix}.line1`}>
            {(f) => <f.TextField placeholder={t("customers.line1")} aria-label={t("customers.line1")} />}
          </form.AppField>
          <form.AppField name={`${prefix}.line2`}>
            {(f) => <f.TextField placeholder={t("customers.line2")} aria-label={t("customers.line2")} />}
          </form.AppField>
          <FieldRow>
            <form.AppField name={`${prefix}.city`}>
              {(f) => <f.TextField placeholder={t("customers.city")} aria-label={t("customers.city")} />}
            </form.AppField>
            <form.AppField name={`${prefix}.zipcode`}>
              {(f) => <f.TextField placeholder={t("customers.zipcode")} aria-label={t("customers.zipcode")} />}
            </form.AppField>
          </FieldRow>
          <FieldRow>
            <form.AppField name={`${prefix}.state`}>
              {(f) => <f.TextField placeholder={t("customers.state")} aria-label={t("customers.state")} />}
            </form.AppField>
            <form.AppField name={`${prefix}.country`}>
              {(f) => <f.ComboboxField items={countryItems(locale)} placeholder={t("customers.country")} />}
            </form.AppField>
          </FieldRow>
        </div>
      </Field>
    );
  },
});
