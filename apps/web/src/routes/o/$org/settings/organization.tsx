import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  CustomerPortalField,
  OrganizationService,
  ServerService,
} from "@tanvo/proto/tanvo/organization/v1/organization_pb";
import { Card, Section } from "@tanvo/ui/card";
import { CopyValue } from "@tanvo/ui/copy";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useI18n, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow, FormSection, LeaveGuard } from "~/components/page.tsx";
import { regionLabel } from "~/lib/cloud.tsx";
import { ensure } from "~/lib/loader.ts";
import { countryItems } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { LogoPicker } from "./-fields.tsx";
import { TabForm } from "./-layout.tsx";
import { addressOf, addressValues, changedPaths, fileBytes, str } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/settings/organization")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, OrganizationService.method.getOrganization, {}),
  component: OrganizationSettings,
});

const fields = {
  name: "name",
  slug: "slug",
  email: "email",
  address: "address",
  documentNumberPrefix: "document_number_prefix",
  fromEmailEnabled: "from_email_enabled",
  locked: "customer_portal_locked_fields",
} as const;

/** The customer portal fields, by group, with their labels. */
const portalFields: { group: MessageKey | null; fields: [CustomerPortalField, MessageKey][] }[] = [
  {
    group: null,
    fields: [
      [CustomerPortalField.CUSTOMER_TYPE, "customers.type"],
      [CustomerPortalField.NAME, "customers.name"],
      [CustomerPortalField.FIRSTNAME, "customers.firstname"],
      [CustomerPortalField.LASTNAME, "customers.lastname"],
      [CustomerPortalField.LEGAL_NAME, "customers.legalName"],
      [CustomerPortalField.TAX_IDENTIFICATION_NUMBER, "customers.taxId"],
      [CustomerPortalField.EMAIL, "customers.email"],
      [CustomerPortalField.DOCUMENT_LOCALE, "customers.documentLocale"],
    ],
  },
  {
    group: "customers.billingAddress",
    fields: [
      [CustomerPortalField.ADDRESS_LINE1, "customers.line1"],
      [CustomerPortalField.ADDRESS_LINE2, "customers.line2"],
      [CustomerPortalField.CITY, "customers.city"],
      [CustomerPortalField.ZIPCODE, "customers.zipcode"],
      [CustomerPortalField.STATE, "customers.state"],
      [CustomerPortalField.COUNTRY, "customers.country"],
    ],
  },
  { group: null, fields: [[CustomerPortalField.SHIPPING_ADDRESS, "customers.shippingAddress"]] },
];

/** The locked fields as a checkbox per field. */
function lockedValues(fields: CustomerPortalField[]): Record<string, boolean> {
  return Object.fromEntries(
    portalFields.flatMap((g) => g.fields.map(([f]) => [CustomerPortalField[f], fields.includes(f)])),
  );
}

function OrganizationSettings() {
  const t = useT();
  const { locale } = useI18n();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { data } = useSuspenseQuery(OrganizationService.method.getOrganization, {});
  const o = data.organization!;
  const server = useQuery(ServerService.method.getServerInfo, {}).data;
  const canUpdate = org.can("organization:update");
  const canLock = canUpdate && org.can("organization:taxes:update");
  const [logo, setLogo] = useState<File | null>(null);
  const initial = useMemo(
    () => ({
      name: o.name,
      slug: o.slug,
      email: o.email,
      address: addressValues(o.address),
      documentNumberPrefix: o.documentNumberPrefix,
      fromEmailEnabled: o.fromEmailEnabled,
      locked: lockedValues(o.customerPortalLockedFields),
    }),
    [o],
  );
  const errors = useServerErrors();
  const update = useMutation(OrganizationService.method.updateOrganization, { meta: { silent: true } });
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const paths = changedPaths(initial, v, fields);
      if (logo) paths.push("logo");
      if (paths.length === 0) return;
      try {
        await update.mutateAsync({
          organization: {
            id: o.id,
            name: v.name.trim(),
            slug: str(v.slug),
            email: str(v.email),
            address: addressOf(v.address),
            documentNumberPrefix: str(v.documentNumberPrefix),
            fromEmailEnabled: v.fromEmailEnabled,
            customerPortalLockedFields: Object.entries(v.locked)
              .filter(([, on]) => on)
              .map(([f]) => CustomerPortalField[f as keyof typeof CustomerPortalField]),
            logo: logo ? await fileBytes(logo) : undefined,
          },
          updateMask: { paths },
        });
        setLogo(null);
        form.reset(v);
        await queryClient.invalidateQueries();
        toast(t("common.saved"), { type: "success" });
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  const dirty = useStore(form.store, (s) => s.isDirty) || !!logo;

  return (
    <Main>
      <PageHeader title={t("settings.organization")} description={t("settings.organizationHint")} />
      <ServerErrors value={errors.value}>
        <TabForm
          onSubmit={() => form.handleSubmit()}
          actions={
            canUpdate && (
              <form.AppForm>
                <form.SubmitButton disabled={!dirty} disabledReason={t("common.noChanges")}>
                  {t("common.save")}
                </form.SubmitButton>
              </form.AppForm>
            )
          }
        >
          <FormSection title={t("settings.sectionIdentity")} description={t("settings.sectionIdentityHint")}>
            <form.AppField name="name" validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}>
              {(f) => (
                <f.TextField label={t("common.name")} description={t("settings.nameHint")} disabled={!canUpdate} />
              )}
            </form.AppField>
            <Field label={t("settings.logo")}>
              <LogoPicker name={o.name} src={o.logoUrl} file={logo} onChange={setLogo} disabled={!canUpdate} />
            </Field>
            <form.AppField
              name="slug"
              validators={{ onBlur: z.string().regex(/^[a-z0-9][a-z0-9-]{0,62}$/, t("settings.slugInvalid")) }}
            >
              {(f) => (
                <f.TextField
                  label={t("settings.slug")}
                  description={t("settings.slugHint")}
                  mono
                  disabled={!canUpdate}
                />
              )}
            </form.AppField>
            <form.AppField name="email">
              {(f) => (
                <f.TextField
                  label={t("settings.contactEmail")}
                  description={t("settings.contactEmailHint")}
                  type="email"
                  optional
                  disabled={!canUpdate}
                />
              )}
            </form.AppField>
          </FormSection>

          <FormSection title={t("settings.sectionAddress")} description={t("settings.sectionAddressHint")}>
            <form.AppField name="address.line1">
              {(f) => (
                <f.TextField placeholder={t("settings.line1")} aria-label={t("settings.line1")} disabled={!canUpdate} />
              )}
            </form.AppField>
            <form.AppField name="address.line2">
              {(f) => (
                <f.TextField placeholder={t("settings.line2")} aria-label={t("settings.line2")} disabled={!canUpdate} />
              )}
            </form.AppField>
            <FieldRow>
              <form.AppField name="address.city">
                {(f) => (
                  <f.TextField placeholder={t("settings.city")} aria-label={t("settings.city")} disabled={!canUpdate} />
                )}
              </form.AppField>
              <form.AppField name="address.zipcode">
                {(f) => (
                  <f.TextField
                    placeholder={t("settings.zipcode")}
                    aria-label={t("settings.zipcode")}
                    disabled={!canUpdate}
                  />
                )}
              </form.AppField>
            </FieldRow>
            <FieldRow>
              <form.AppField name="address.state">
                {(f) => (
                  <f.TextField
                    placeholder={t("settings.state")}
                    aria-label={t("settings.state")}
                    disabled={!canUpdate}
                  />
                )}
              </form.AppField>
              <form.AppField name="address.country">
                {(f) => (
                  <f.ComboboxField
                    items={countryItems(locale)}
                    placeholder={t("settings.country")}
                    disabled={!canUpdate}
                  />
                )}
              </form.AppField>
            </FieldRow>
          </FormSection>

          <FormSection title={t("settings.sectionDocuments")} description={t("settings.sectionDocumentsHint")}>
            <form.AppField
              name="documentNumberPrefix"
              validators={{ onBlur: z.string().trim().min(1, t("common.required")).max(10) }}
            >
              {(f) => (
                <f.TextField
                  label={t("settings.customerPrefix")}
                  description={t("settings.customerPrefixHint")}
                  mono
                  maxLength={10}
                  disabled={!canUpdate}
                />
              )}
            </form.AppField>
            <form.AppField name="fromEmailEnabled">
              {(f) => (
                <f.SwitchField
                  label={t("settings.fromEmail")}
                  description={t("settings.fromEmailHint")}
                  disabled={!canUpdate}
                />
              )}
            </form.AppField>
          </FormSection>

          <FormSection title={t("settings.sectionPortal")} description={t("settings.sectionPortalHint")}>
            <Field
              label={t("settings.portalLocked")}
              description={
                canUpdate && !canLock ? t("settings.portalLockedPermission") : t("settings.portalLockedHint")
              }
            >
              <div className="flex flex-col gap-3">
                {portalFields.map((g) => (
                  <fieldset key={g.fields[0][0]} className="flex flex-col gap-2">
                    {g.group && <legend className="mb-1 text-caption text-fg-muted">{t(g.group)}</legend>}
                    {g.fields.map(([f, label]) => (
                      <form.AppField key={f} name={`locked.${CustomerPortalField[f]}`}>
                        {(field) => <field.CheckboxField label={t(label)} disabled={!canLock} />}
                      </form.AppField>
                    ))}
                  </fieldset>
                ))}
              </div>
            </Field>
          </FormSection>

          <Section title={t("settings.sectionAbout")}>
            <Card>
              <DescriptionList
                columns={2}
                items={[
                  { label: t("common.id"), value: <CopyValue value={o.id} /> },
                  org.cloud?.region && {
                    label: t("cloud.region"),
                    value: regionLabel(org.cloud.region),
                  },
                  { label: t("common.createdAt"), value: <DateTime value={dateOf(o.createdAt)} /> },
                  { label: t("settings.logRetention"), value: t("common.days", { count: o.auditLogsRetentionDays }) },
                  { label: t("settings.maxWallets"), value: o.maxWalletsPerCustomer },
                  server && {
                    label: t("settings.serverVersion"),
                    value: <span className="font-mono">{server.version}</span>,
                  },
                  server && {
                    label: t("settings.serverRevision"),
                    value: <span className="font-mono">{server.revision.slice(0, 12) || "—"}</span>,
                  },
                ]}
              />
            </Card>
          </Section>
          <LeaveGuard dirty={dirty} />
        </TabForm>
      </ServerErrors>
    </Main>
  );
}
