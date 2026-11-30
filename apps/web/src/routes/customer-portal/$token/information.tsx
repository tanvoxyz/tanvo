import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate, useRouter } from "@tanstack/react-router";
import type { Address } from "@tanvo/proto/tanvo/common/v1/types_pb";
import { CustomerType } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { CustomerPortalField } from "@tanvo/proto/tanvo/organization/v1/organization_pb";
import {
  CustomerPortalService,
  type PortalCustomer,
  PortalProfileSchema,
} from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import { ServerErrors, useAppForm, useServerErrors, withForm } from "~/components/form.tsx";
import { ButtonLink } from "~/components/link.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { countryItems, documentLocaleItems } from "~/lib/options.ts";
import { PortalPageTitle, usePortalToken } from "../-lib.tsx";

export const Route = createFileRoute("/customer-portal/$token/information")({
  component: Information,
});

type AddressValues = { line1: string; line2: string; city: string; state: string; zipcode: string; country: string };

/** The values of the billing information form: an empty string leaves a field unset. */
type ProfileValues = {
  customerType: "" | "company" | "individual";
  name: string;
  firstname: string;
  lastname: string;
  legalName: string;
  taxIdentificationNumber: string;
  email: string;
  documentLocale: string;
  billingAddress: AddressValues;
  shippingSame: boolean;
  shippingAddress: AddressValues;
};

const addressKeys = ["line1", "line2", "city", "state", "zipcode", "country"] as const;

const addressValues = (a: Address | undefined): AddressValues => ({
  line1: a?.line1 ?? "",
  line2: a?.line2 ?? "",
  city: a?.city ?? "",
  state: a?.state ?? "",
  zipcode: a?.zipcode ?? "",
  country: a?.country ?? "",
});

function profileValues(c: PortalCustomer | undefined): ProfileValues {
  const billing = addressValues(c?.billingAddress);
  const shipping = addressValues(c?.shippingAddress);
  return {
    customerType:
      c?.customerType === CustomerType.INDIVIDUAL
        ? "individual"
        : c?.customerType === CustomerType.COMPANY
          ? "company"
          : "",
    name: c?.name ?? "",
    firstname: c?.firstname ?? "",
    lastname: c?.lastname ?? "",
    legalName: c?.legalName ?? "",
    taxIdentificationNumber: c?.taxIdentificationNumber ?? "",
    email: c?.email ?? "",
    documentLocale: c?.documentLocale ?? "",
    billingAddress: billing,
    shippingSame: addressKeys.every((k) => billing[k] === shipping[k]) || addressKeys.every((k) => !shipping[k]),
    shippingAddress: shipping,
  };
}

// The profile fields each form value writes.
const fieldsOf: Record<keyof ProfileValues, string[]> = {
  customerType: ["customer_type"],
  name: ["name"],
  firstname: ["firstname"],
  lastname: ["lastname"],
  legalName: ["legal_name"],
  taxIdentificationNumber: ["tax_identification_number"],
  email: ["email"],
  documentLocale: ["document_locale"],
  billingAddress: ["billing_address"],
  shippingSame: ["shipping_address"],
  shippingAddress: ["shipping_address"],
};

function changedFields(initial: ProfileValues, v: ProfileValues, shippingLocked: boolean): string[] {
  const paths = new Set<string>();
  for (const key of Object.keys(fieldsOf) as (keyof ProfileValues)[]) {
    if (JSON.stringify(initial[key]) !== JSON.stringify(v[key])) for (const f of fieldsOf[key]) paths.add(f);
  }
  // The shipping address follows the billing address while it is the same.
  // A locked shipping address is never sent.
  if (v.shippingSame && paths.has("billing_address") && !shippingLocked) paths.add("shipping_address");
  return [...paths];
}

function profileOf(v: ProfileValues) {
  const str = (x: string) => x.trim() || undefined;
  const address = (a: AddressValues) =>
    addressKeys.some((k) => a[k].trim())
      ? Object.fromEntries(addressKeys.flatMap((k) => (a[k].trim() ? [[k, a[k].trim()]] : [])))
      : undefined;
  const init: MessageInitShape<typeof PortalProfileSchema> = {
    customerType:
      v.customerType === "individual"
        ? CustomerType.INDIVIDUAL
        : v.customerType === "company"
          ? CustomerType.COMPANY
          : undefined,
    name: str(v.name),
    firstname: str(v.firstname),
    lastname: str(v.lastname),
    legalName: str(v.legalName),
    taxIdentificationNumber: str(v.taxIdentificationNumber),
    email: str(v.email),
    documentLocale: str(v.documentLocale),
    billingAddress: address(v.billingAddress),
    shippingAddress: address(v.shippingSame ? v.billingAddress : v.shippingAddress),
  };
  return create(PortalProfileSchema, init);
}

const emailPattern = /^[^\s@,]+@[^\s@,]+\.[^\s@,]+$/;

function Information() {
  const t = useT();
  const { locale } = useI18n();
  const token = usePortalToken();
  const navigate = useNavigate();
  const router = useRouter();
  const queryClient = useQueryClient();
  const customer = useSuspenseQuery(CustomerPortalService.method.getPortalCustomer, {}).data.customer;
  // The fields the organization locked are shown read-only.
  const lockedFields = useSuspenseQuery(CustomerPortalService.method.getPortalOrganization, {}).data.organization
    ?.customerPortalLockedFields;
  const locked = (f: CustomerPortalField) => lockedFields?.includes(f) ?? false;
  const initial = profileValues(customer);
  const update = useMutation(CustomerPortalService.method.updatePortalCustomer, { meta: { silent: true } });
  const server = useServerErrors();
  const home = () => navigate({ to: "/customer-portal/$token", params: { token } });

  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value }) => {
      const paths = changedFields(initial, value, locked(CustomerPortalField.SHIPPING_ADDRESS));
      if (paths.length > 0) {
        try {
          await update.mutateAsync({ profile: profileOf(value), updateMask: { paths } });
        } catch (err) {
          server.capture(err);
          return;
        }
        await queryClient.invalidateQueries();
        // The portal's language follows the document locale.
        if (paths.includes("document_locale")) await router.invalidate();
        toast(t("portal.infoSaved"), { type: "success" });
      }
      await home();
    },
  });
  const individual = useStore(form.store, (s) => s.values.customerType === "individual");
  const shippingSame = useStore(form.store, (s) => s.values.shippingSame);
  const emails = (value: string) =>
    value
      .split(",")
      .map((e) => e.trim())
      .filter(Boolean)
      .every((e) => emailPattern.test(e))
      ? undefined
      : t("portal.emailInvalid");

  return (
    <>
      <PortalPageTitle title={t("portal.editInfo")} />
      <ServerErrors value={server.value}>
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            e.stopPropagation();
            void form.handleSubmit();
          }}
          className="flex flex-col gap-8"
        >
          <FormSection title={t("portal.sectionIdentity")} description={t("portal.sectionIdentityHint")}>
            <form.AppField name="customerType">
              {(f) => (
                <f.RadioField
                  label={t("portal.customerType")}
                  cards
                  disabled={locked(CustomerPortalField.CUSTOMER_TYPE)}
                  options={[
                    { value: "company", label: t("portal.type.company") },
                    { value: "individual", label: t("portal.type.individual") },
                  ]}
                />
              )}
            </form.AppField>
            <form.AppField name="name">
              {(f) => <f.TextField label={t("common.name")} disabled={locked(CustomerPortalField.NAME)} />}
            </form.AppField>
            {individual && (
              <FieldRow>
                <form.AppField name="firstname">
                  {(f) => (
                    <f.TextField
                      label={t("portal.firstname")}
                      optional
                      disabled={locked(CustomerPortalField.FIRSTNAME)}
                    />
                  )}
                </form.AppField>
                <form.AppField name="lastname">
                  {(f) => (
                    <f.TextField
                      label={t("portal.lastname")}
                      optional
                      disabled={locked(CustomerPortalField.LASTNAME)}
                    />
                  )}
                </form.AppField>
              </FieldRow>
            )}
            <form.AppField name="legalName">
              {(f) => (
                <f.TextField label={t("portal.legalName")} optional disabled={locked(CustomerPortalField.LEGAL_NAME)} />
              )}
            </form.AppField>
            <form.AppField name="taxIdentificationNumber">
              {(f) => (
                <f.TextField
                  label={t("portal.taxId")}
                  optional
                  disabled={locked(CustomerPortalField.TAX_IDENTIFICATION_NUMBER)}
                />
              )}
            </form.AppField>
          </FormSection>

          <FormSection title={t("portal.sectionContact")} description={t("portal.sectionContactHint")}>
            <form.AppField name="email" validators={{ onBlur: ({ value }) => emails(value) }}>
              {(f) => (
                <f.TextField
                  label={t("common.email")}
                  description={t("portal.emailHint")}
                  type="email"
                  optional
                  disabled={locked(CustomerPortalField.EMAIL)}
                />
              )}
            </form.AppField>
            <form.AppField name="documentLocale">
              {(f) => (
                <f.ComboboxField
                  label={t("portal.documentLocale")}
                  description={t("portal.documentLocaleHint")}
                  items={documentLocaleItems(locale)}
                  optional
                  disabled={locked(CustomerPortalField.DOCUMENT_LOCALE)}
                />
              )}
            </form.AppField>
          </FormSection>

          <FormSection title={t("portal.sectionAddress")} description={t("portal.sectionAddressHint")}>
            <AddressFields
              form={form}
              prefix="billingAddress"
              title={t("portal.billingAddress")}
              locale={locale}
              locked={lockedFields ?? []}
            />
            <form.AppField name="shippingSame">
              {(f) => (
                <f.SwitchField
                  label={t("portal.sameAsBilling")}
                  disabled={locked(CustomerPortalField.SHIPPING_ADDRESS)}
                />
              )}
            </form.AppField>
            {!shippingSame && (
              <AddressFields
                form={form}
                prefix="shippingAddress"
                title={t("portal.shippingAddress")}
                locale={locale}
                locked={lockedFields ?? []}
              />
            )}
          </FormSection>

          <div className="flex justify-end gap-2 border-t border-divider pt-5">
            <ButtonLink to="/customer-portal/$token" params={{ token }} variant="ghost">
              {t("common.cancel")}
            </ButtonLink>
            <form.AppForm>
              <form.SubmitButton>{t("common.save")}</form.SubmitButton>
            </form.AppForm>
          </div>
        </form>
      </ServerErrors>
    </>
  );
}

const emptyAddress: AddressValues = { line1: "", line2: "", city: "", state: "", zipcode: "", country: "" };

const AddressFields = withForm({
  defaultValues: {
    customerType: "",
    name: "",
    firstname: "",
    lastname: "",
    legalName: "",
    taxIdentificationNumber: "",
    email: "",
    documentLocale: "",
    billingAddress: emptyAddress,
    shippingSame: true,
    shippingAddress: emptyAddress,
  } as ProfileValues,
  props: {
    prefix: "billingAddress" as "billingAddress" | "shippingAddress",
    title: "",
    locale: "en",
    locked: [] as CustomerPortalField[],
  },
  render: function Render({ form, prefix, title, locale, locked }) {
    const t = useT();
    // The shipping address is locked as a whole, the billing address field
    // by field.
    const off = (f: CustomerPortalField) =>
      locked.includes(prefix === "shippingAddress" ? CustomerPortalField.SHIPPING_ADDRESS : f);
    return (
      <Field label={title}>
        <div className="flex flex-col gap-3 pt-1">
          <form.AppField name={`${prefix}.line1`}>
            {(f) => (
              <f.TextField
                placeholder={t("portal.line1")}
                aria-label={t("portal.line1")}
                disabled={off(CustomerPortalField.ADDRESS_LINE1)}
              />
            )}
          </form.AppField>
          <form.AppField name={`${prefix}.line2`}>
            {(f) => (
              <f.TextField
                placeholder={t("portal.line2")}
                aria-label={t("portal.line2")}
                disabled={off(CustomerPortalField.ADDRESS_LINE2)}
              />
            )}
          </form.AppField>
          <FieldRow>
            <form.AppField name={`${prefix}.city`}>
              {(f) => (
                <f.TextField
                  placeholder={t("portal.city")}
                  aria-label={t("portal.city")}
                  disabled={off(CustomerPortalField.CITY)}
                />
              )}
            </form.AppField>
            <form.AppField name={`${prefix}.zipcode`}>
              {(f) => (
                <f.TextField
                  placeholder={t("portal.zipcode")}
                  aria-label={t("portal.zipcode")}
                  disabled={off(CustomerPortalField.ZIPCODE)}
                />
              )}
            </form.AppField>
          </FieldRow>
          <FieldRow>
            <form.AppField name={`${prefix}.state`}>
              {(f) => (
                <f.TextField
                  placeholder={t("portal.state")}
                  aria-label={t("portal.state")}
                  disabled={off(CustomerPortalField.STATE)}
                />
              )}
            </form.AppField>
            <form.AppField name={`${prefix}.country`}>
              {(f) => (
                <f.ComboboxField
                  items={countryItems(locale)}
                  placeholder={t("portal.country")}
                  disabled={off(CustomerPortalField.COUNTRY)}
                />
              )}
            </form.AppField>
          </FieldRow>
        </div>
      </Field>
    );
  },
});
