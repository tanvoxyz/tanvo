// The integration form of the connect page and the settings tab: identity,
// the provider's credentials and settings, and the sync switches.
import type { Integration } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { useT } from "@tanvo/ui/i18n";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { changedPaths } from "../-lib.ts";
import {
  type ProviderInfo,
  providers,
  type SettingsValues,
  type SyncKey,
  settingsChanges,
  settingsValues,
  syncLabels,
  targetedObjects,
} from "./-providers.ts";

/** The values of the integration form. */
export type IntegrationValues = {
  code: string;
  name: string;
  syncInvoices: boolean;
  syncCreditNotes: boolean;
  syncPayments: boolean;
  syncSubscriptions: boolean;
  settings: SettingsValues;
};

/** The form values of an integration of provider p, or of a new one. */
export function integrationValues(p: ProviderInfo, i?: Integration): IntegrationValues {
  return {
    code: i?.code ?? p.name,
    name: i?.name ?? p.label,
    syncInvoices: i?.syncInvoices ?? false,
    syncCreditNotes: i?.syncCreditNotes ?? false,
    syncPayments: i?.syncPayments ?? false,
    syncSubscriptions: i?.syncSubscriptions ?? false,
    settings: settingsValues(p, i),
  };
}

const fields: Partial<Record<keyof IntegrationValues, string>> = {
  code: "code",
  name: "name",
  syncInvoices: "sync_invoices",
  syncCreditNotes: "sync_credit_notes",
  syncPayments: "sync_payments",
  syncSubscriptions: "sync_subscriptions",
};

/** The update mask of the values that changed. */
export function integrationChanges(p: ProviderInfo, initial: IntegrationValues, v: IntegrationValues): string[] {
  return [...changedPaths(initial, v, fields), ...settingsChanges(p, initial.settings, v.settings)];
}

/** A form over the integration values. */
export function useIntegrationForm(
  defaultValues: IntegrationValues,
  onSubmit: (v: IntegrationValues) => Promise<void>,
) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

/** The sections of the integration form of a provider. */
export const IntegrationFields = withForm({
  defaultValues: integrationValues(providers[0]!),
  props: { provider: providers[0]!, editing: false, disabled: false },
  render: function Render({ form, provider, editing, disabled }) {
    const t = useT();
    const required = z.string().trim().min(1, t("common.required"));
    const url = z.union([z.literal(""), z.url({ protocol: /^https?$/, error: t("integrations.urlInvalid") })]);
    return (
      <>
        <FormSection title={t("settings.sectionIdentity")} description={t("integrations.identityHint")}>
          <FieldRow>
            <form.AppField name="name" validators={{ onBlur: required }}>
              {(f) => <f.TextField label={t("common.name")} disabled={disabled} />}
            </form.AppField>
            <form.AppField name="code" validators={{ onBlur: required }}>
              {(f) => (
                <f.TextField
                  label={t("common.code")}
                  description={t("integrations.codeHint")}
                  mono
                  disabled={disabled}
                />
              )}
            </form.AppField>
          </FieldRow>
        </FormSection>

        {provider.fields.length > 0 && (
          <FormSection
            title={t("integrations.sectionConnection")}
            description={t(editing ? "integrations.connectionEditHint" : "integrations.connectionHint", {
              provider: provider.label,
            })}
          >
            {provider.fields.map((s) => {
              const name = `settings.${s.key}` as const;
              if (s.kind === "switch")
                return (
                  <form.AppField key={s.key} name={name}>
                    {(f) => <f.SwitchField label={t(s.label)} description={s.hint && t(s.hint)} disabled={disabled} />}
                  </form.AppField>
                );
              if (s.kind === "targetedObject")
                return (
                  <form.AppField key={s.key} name={name}>
                    {(f) => (
                      <f.RadioField
                        label={t(s.label)}
                        description={s.hint && t(s.hint)}
                        options={targetedObjects.map((o) => ({ value: o.value, label: t(o.label) }))}
                      />
                    )}
                  </form.AppField>
                );
              const validator =
                s.required && !(s.secret && editing) ? (s.url ? url.and(required) : required) : s.url ? url : undefined;
              return (
                <form.AppField
                  key={s.key}
                  name={name}
                  // The field is typed string | boolean by its dynamic name; text settings hold strings.
                  validators={validator ? ({ onBlur: validator } as never) : undefined}
                >
                  {(f) => (
                    <f.TextField
                      label={t(s.label)}
                      description={s.secret && editing ? t("integrations.secretKeep") : s.hint ? t(s.hint) : undefined}
                      optional={!s.required}
                      type={s.secret ? "password" : s.url ? "url" : "text"}
                      autoComplete="off"
                      placeholder={s.secret && editing ? "••••••••" : undefined}
                      mono={s.secret || s.url}
                      disabled={disabled}
                    />
                  )}
                </form.AppField>
              );
            })}
          </FormSection>
        )}

        {provider.sync.length > 0 && (
          <FormSection title={t("integrations.sectionSync")} description={t("integrations.sectionSyncHint")}>
            {provider.sync.map((k: SyncKey) => (
              <form.AppField key={k} name={k}>
                {(f) => (
                  <f.SwitchField
                    label={t(syncLabels[k].label)}
                    description={t(syncLabels[k].hint)}
                    disabled={disabled}
                  />
                )}
              </form.AppField>
            ))}
          </FormSection>
        )}
      </>
    );
  },
});
