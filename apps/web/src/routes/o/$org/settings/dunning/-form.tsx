// The dunning campaign form of the creation and edit pages: identity, the
// overdue thresholds per currency, the attempts and the emails.
import type { MessageInitShape } from "@bufbuild/protobuf";
import type { DunningCampaign, DunningCampaignSchema } from "@tanvo/proto/tanvo/dunning/v1/dunning_pb";
import { Button } from "@tanvo/ui/button";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { currencyItems } from "~/lib/options.ts";
import { changedPaths, str } from "../-lib.ts";

/** The values of the campaign form. */
export type CampaignValues = {
  code: string;
  name: string;
  description: string;
  thresholds: { id: string; currency: string; amount: string }[];
  daysBetweenAttempts: string;
  maxAttempts: string;
  bccEmails: string;
  appliedToOrganization: boolean;
};

/** The form values of a campaign, or of a new one. */
export function campaignValues(c?: DunningCampaign): CampaignValues {
  return {
    code: c?.code ?? "",
    name: c?.name ?? "",
    description: c?.description ?? "",
    thresholds: c?.thresholds.length
      ? c.thresholds.map((th) => ({ id: th.id, currency: th.amount?.currency ?? "", amount: th.amount?.amount ?? "" }))
      : [{ id: "", currency: "USD", amount: "" }],
    daysBetweenAttempts: String(c?.daysBetweenAttempts ?? 3),
    maxAttempts: String(c?.maxAttempts ?? 3),
    bccEmails: c?.bccEmails.join(", ") ?? "",
    appliedToOrganization: c?.appliedToOrganization ?? false,
  };
}

const fields = {
  name: "name",
  description: "description",
  thresholds: "thresholds",
  daysBetweenAttempts: "days_between_attempts",
  maxAttempts: "max_attempts",
  bccEmails: "bcc_emails",
  appliedToOrganization: "applied_to_organization",
} as const;

/** The update mask of the values that changed. */
export function campaignChanges(initial: CampaignValues, v: CampaignValues): string[] {
  return changedPaths(initial, v, fields);
}

const emails = (s: string) =>
  s
    .split(/[\s,;]+/)
    .map((e) => e.trim())
    .filter(Boolean);

/** The campaign of the values. */
export function campaignOf(
  v: CampaignValues,
  id?: string,
): Omit<MessageInitShape<typeof DunningCampaignSchema>, "$typeName"> {
  return {
    id,
    code: id ? undefined : str(v.code),
    name: str(v.name),
    description: str(v.description),
    thresholds: v.thresholds.map((th) => ({
      id: th.id || undefined,
      amount: { currency: th.currency, amount: th.amount.trim() },
    })),
    daysBetweenAttempts: Number(v.daysBetweenAttempts),
    maxAttempts: Number(v.maxAttempts),
    bccEmails: emails(v.bccEmails),
    appliedToOrganization: v.appliedToOrganization,
  };
}

/** A form over the campaign values. */
export function useCampaignForm(defaultValues: CampaignValues, onSubmit: (v: CampaignValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

/** The sections of the campaign form. */
export const CampaignFields = withForm({
  defaultValues: campaignValues(),
  props: { editing: false },
  render: function Render({ form, editing }) {
    const t = useT();
    const { locale } = useI18n();
    const required = { onBlur: z.string().trim().min(1, t("common.required")) };
    const currencies = currencyItems(locale);
    return (
      <>
        <FormSection title={t("dunning.sectionIdentity")} description={t("dunning.sectionIdentityHint")}>
          <FieldRow>
            <form.AppField name="name" validators={required}>
              {(f) => <f.TextField label={t("common.name")} />}
            </form.AppField>
            <form.AppField name="code" validators={editing ? undefined : required}>
              {(f) => <f.TextField label={t("common.code")} mono disabled={editing} />}
            </form.AppField>
          </FieldRow>
          <form.AppField name="description">
            {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
          </form.AppField>
        </FormSection>

        <FormSection title={t("dunning.sectionThresholds")} description={t("dunning.sectionThresholdsHint")}>
          <form.Field name="thresholds" mode="array">
            {(list) => (
              <div className="flex flex-col gap-3">
                {list.state.value.map((th, i) => (
                  <div key={th.id || i} className="grid grid-cols-[8rem_1fr_auto] items-end gap-2">
                    <form.AppField
                      name={`thresholds[${i}].currency`}
                      validators={{
                        onChange: ({ value, fieldApi }) =>
                          fieldApi.form.state.values.thresholds.some((o, j) => j !== i && o.currency === value)
                            ? t("dunning.currencyTaken")
                            : undefined,
                      }}
                    >
                      {(f) => <f.ComboboxField label={i === 0 ? t("common.currency") : undefined} items={currencies} />}
                    </form.AppField>
                    <form.AppField
                      name={`thresholds[${i}].amount`}
                      validators={{ onBlur: z.string().regex(/^\d+(\.\d+)?$/, t("dunning.amountInvalid")) }}
                    >
                      {(f) => (
                        <f.TextField
                          label={i === 0 ? t("dunning.threshold") : undefined}
                          aria-label={t("dunning.threshold")}
                          inputMode="decimal"
                          mono
                          suffix={th.currency}
                        />
                      )}
                    </form.AppField>
                    <Button
                      variant="ghost"
                      icon="close"
                      aria-label={t("common.remove")}
                      disabled={list.state.value.length === 1}
                      onClick={() => list.removeValue(i)}
                    />
                  </div>
                ))}
                <div>
                  <Button
                    size="sm"
                    icon="add"
                    onClick={() => {
                      const used = new Set(list.state.value.map((th) => th.currency));
                      const next = currencies.find((c) => !used.has(c.value))?.value ?? "";
                      list.pushValue({ id: "", currency: next, amount: "" });
                    }}
                  >
                    {t("dunning.addCurrency")}
                  </Button>
                </div>
              </div>
            )}
          </form.Field>
        </FormSection>

        <FormSection title={t("dunning.sectionAttempts")} description={t("dunning.sectionAttemptsHint")}>
          <FieldRow>
            <form.AppField
              name="daysBetweenAttempts"
              validators={{
                onBlur: z
                  .string()
                  .regex(/^\d+$/)
                  .refine((s) => +s >= 1 && +s <= 365, t("dunning.daysInvalid")),
              }}
            >
              {(f) => <f.TextField label={t("dunning.delay")} inputMode="numeric" suffix={t("settings.daysUnit")} />}
            </form.AppField>
            <form.AppField
              name="maxAttempts"
              validators={{
                onBlur: z
                  .string()
                  .regex(/^\d+$/)
                  .refine((s) => +s >= 1 && +s <= 100, t("dunning.attemptsInvalid")),
              }}
            >
              {(f) => <f.TextField label={t("dunning.maxAttempts")} inputMode="numeric" />}
            </form.AppField>
          </FieldRow>
          <form.AppField
            name="bccEmails"
            validators={{
              onBlur: z
                .string()
                .refine((s) => emails(s).every((e) => z.email().safeParse(e).success), t("dunning.bccInvalid")),
            }}
          >
            {(f) => <f.TextField label={t("dunning.bcc")} description={t("dunning.bccHint")} optional />}
          </form.AppField>
        </FormSection>

        <FormSection title={t("dunning.sectionDefault")} description={t("dunning.sectionDefaultHint")}>
          <form.AppField name="appliedToOrganization">
            {(f) => <f.SwitchField label={t("dunning.default")} description={t("dunning.defaultHint")} />}
          </form.AppField>
          <Field label={t("dunning.preview")} description={t("dunning.previewHint")}>
            <form.Subscribe selector={(s) => [s.values.maxAttempts, s.values.daysBetweenAttempts] as const}>
              {([attempts, days]) => (
                <span className="text-callout text-fg">
                  {t("dunning.attempts", { count: Number(attempts) || 0 })} ·{" "}
                  {t("dunning.every", { count: Number(days) || 0 })}
                </span>
              )}
            </form.Subscribe>
          </Field>
        </FormSection>
      </>
    );
  },
});
