import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { OrganizationService, ServerService } from "@tanvo/proto/tanvo/organization/v1/organization_pb";
import { Card, Section } from "@tanvo/ui/card";
import { CopyValue } from "@tanvo/ui/copy";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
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
  slug: "slug",
  email: "email",
  address: "address",
  documentNumberPrefix: "document_number_prefix",
  fromEmailEnabled: "from_email_enabled",
} as const;

function OrganizationSettings() {
  const t = useT();
  const { locale } = useI18n();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { data } = useSuspenseQuery(OrganizationService.method.getOrganization, {});
  const o = data.organization!;
  const server = useQuery(ServerService.method.getServerInfo, {}).data;
  const canUpdate = org.can("organization:update");
  const [logo, setLogo] = useState<File | null>(null);
  const initial = useMemo(
    () => ({
      slug: o.slug,
      email: o.email,
      address: addressValues(o.address),
      documentNumberPrefix: o.documentNumberPrefix,
      fromEmailEnabled: o.fromEmailEnabled,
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
            slug: str(v.slug),
            email: str(v.email),
            address: addressOf(v.address),
            documentNumberPrefix: str(v.documentNumberPrefix),
            fromEmailEnabled: v.fromEmailEnabled,
            logo: logo ? await fileBytes(logo) : undefined,
          },
          updateMask: { paths },
        });
        setLogo(null);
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
                <form.SubmitButton disabled={!dirty}>{t("common.save")}</form.SubmitButton>
              </form.AppForm>
            )
          }
        >
          <FormSection title={t("settings.sectionIdentity")} description={t("settings.sectionIdentityHint")}>
            <Field label={t("common.name")} description={t("settings.nameHint")}>
              <span className="text-body text-fg">{o.name}</span>
            </Field>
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

          <Section title={t("settings.sectionAbout")}>
            <Card>
              <DescriptionList
                columns={2}
                items={[
                  { label: t("common.id"), value: <CopyValue value={o.id} /> },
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
        </TabForm>
      </ServerErrors>
    </Main>
  );
}
