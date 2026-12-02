import { useStore } from "@tanstack/react-form";
import { createFileRoute } from "@tanstack/react-router";
import { IssuingDateAdjustment, IssuingDateAnchor } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { DocumentNumbering } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow, FormSection, LeaveGuard } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { TabForm } from "../../-layout.tsx";
import { changedPaths } from "../../-lib.ts";
import { useEntity, useUpdateEntity } from "./-entity.ts";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId/invoicing")({
  component: EntityInvoicing,
});

const fields = {
  documentNumbering: "document_numbering",
  documentNumberPrefix: "document_number_prefix",
  invoiceFooter: "invoice_footer",
  netPaymentTermDays: "net_payment_term_days",
  invoiceGracePeriodDays: "invoice_grace_period_days",
  finalizeZeroAmountInvoice: "finalize_zero_amount_invoice",
  issuingDateAnchor: "issuing_date_anchor",
  issuingDateAdjustment: "issuing_date_adjustment",
  skipCreditInvoicePaymentDelay: "skip_credit_invoice_payment_delay",
} as const;

const days = z.string().regex(/^\d{1,3}$/);

function EntityInvoicing() {
  const t = useT();
  const org = useOrg();
  const e = useEntity();
  const canUpdate = org.can("billing_entities:update") && !e.archivedAt;
  const errors = useServerErrors();
  const update = useUpdateEntity(true);
  const initial = useMemo(
    () => ({
      documentNumbering: e.documentNumbering === DocumentNumbering.PER_BILLING_ENTITY ? "entity" : "customer",
      documentNumberPrefix: e.documentNumberPrefix,
      invoiceFooter: e.invoiceFooter,
      netPaymentTermDays: String(e.netPaymentTermDays),
      invoiceGracePeriodDays: String(e.invoiceGracePeriodDays),
      finalizeZeroAmountInvoice: e.finalizeZeroAmountInvoice,
      issuingDateAnchor: e.issuingDateAnchor === IssuingDateAnchor.NEXT_PERIOD_START ? "nextStart" : "periodEnd",
      issuingDateAdjustment:
        e.issuingDateAdjustment === IssuingDateAdjustment.ALIGN_WITH_FINALIZATION_DATE ? "align" : "keep",
      skipCreditInvoicePaymentDelay: e.skipCreditInvoicePaymentDelay,
    }),
    [e],
  );
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const paths = changedPaths(initial, v, fields);
      if (paths.length === 0) return;
      try {
        await update.run(
          e.id,
          {
            documentNumbering:
              v.documentNumbering === "entity" ? DocumentNumbering.PER_BILLING_ENTITY : DocumentNumbering.PER_CUSTOMER,
            documentNumberPrefix: v.documentNumberPrefix.trim() || undefined,
            invoiceFooter: v.invoiceFooter.trim() || undefined,
            netPaymentTermDays: Number(v.netPaymentTermDays),
            invoiceGracePeriodDays: Number(v.invoiceGracePeriodDays),
            finalizeZeroAmountInvoice: v.finalizeZeroAmountInvoice,
            issuingDateAnchor:
              v.issuingDateAnchor === "nextStart"
                ? IssuingDateAnchor.NEXT_PERIOD_START
                : IssuingDateAnchor.CURRENT_PERIOD_END,
            issuingDateAdjustment:
              v.issuingDateAdjustment === "align"
                ? IssuingDateAdjustment.ALIGN_WITH_FINALIZATION_DATE
                : IssuingDateAdjustment.KEEP_ANCHOR,
            skipCreditInvoicePaymentDelay: v.skipCreditInvoicePaymentDelay,
          },
          paths,
        );
        form.reset(v);
        toast(t("common.saved"), { type: "success" });
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  const dirty = useStore(form.store, (s) => s.isDirty);
  const prefix = useStore(form.store, (s) => s.values.documentNumberPrefix || "INV");
  const perEntity = useStore(form.store, (s) => s.values.documentNumbering === "entity");
  const example = perEntity
    ? `${prefix}-${new Date().toISOString().slice(0, 7).replace("-", "")}-001`
    : `${prefix}-001-001`;

  return (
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
        <FormSection title={t("settings.sectionNumbering")} description={t("settings.sectionNumberingHint")}>
          <form.AppField name="documentNumbering">
            {(f) => (
              <f.RadioField
                label={t("settings.numbering")}
                cards
                options={[
                  {
                    value: "customer",
                    label: t("settings.numberingCustomer"),
                    description: t("settings.numberingCustomerHint"),
                    disabled: !canUpdate,
                  },
                  {
                    value: "entity",
                    label: t("settings.numberingEntity"),
                    description: t("settings.numberingEntityHint"),
                    disabled: !canUpdate,
                  },
                ]}
              />
            )}
          </form.AppField>
          <form.AppField
            name="documentNumberPrefix"
            validators={{ onChange: z.string().regex(/^[^a-z]{0,10}$/, t("settings.prefixInvalid")) }}
          >
            {(f) => (
              <f.TextField
                label={t("settings.invoicePrefix")}
                description={t("settings.invoicePrefixHint", { example })}
                mono
                maxLength={10}
                disabled={!canUpdate}
              />
            )}
          </form.AppField>
        </FormSection>

        <FormSection title={t("settings.sectionTerms")} description={t("settings.sectionTermsHint")}>
          <FieldRow>
            <form.AppField name="netPaymentTermDays" validators={{ onChange: days }}>
              {(f) => (
                <f.TextField
                  label={t("settings.netPaymentTerm")}
                  description={t("settings.netPaymentTermHint")}
                  inputMode="numeric"
                  suffix={t("settings.daysUnit")}
                  disabled={!canUpdate}
                />
              )}
            </form.AppField>
            <form.AppField name="invoiceGracePeriodDays" validators={{ onChange: days }}>
              {(f) => (
                <f.TextField
                  label={t("settings.gracePeriod")}
                  description={t("settings.gracePeriodHint")}
                  inputMode="numeric"
                  suffix={t("settings.daysUnit")}
                  disabled={!canUpdate}
                />
              )}
            </form.AppField>
          </FieldRow>
          <form.AppField name="finalizeZeroAmountInvoice">
            {(f) => (
              <f.SwitchField
                label={t("settings.finalizeZero")}
                description={t("settings.finalizeZeroHint")}
                disabled={!canUpdate}
              />
            )}
          </form.AppField>
          <form.AppField name="skipCreditInvoicePaymentDelay">
            {(f) => (
              <f.SwitchField
                label={t("settings.skipCreditDelay")}
                description={t("settings.skipCreditDelayHint")}
                disabled={!canUpdate}
              />
            )}
          </form.AppField>
        </FormSection>

        <FormSection title={t("settings.sectionIssuingDate")} description={t("settings.sectionIssuingDateHint")}>
          <form.AppField name="issuingDateAnchor">
            {(f) => (
              <f.RadioField
                label={t("settings.issuingAnchor")}
                options={[
                  { value: "periodEnd", label: t("settings.anchorPeriodEnd"), disabled: !canUpdate },
                  { value: "nextStart", label: t("settings.anchorNextStart"), disabled: !canUpdate },
                ]}
              />
            )}
          </form.AppField>
          <form.AppField name="issuingDateAdjustment">
            {(f) => (
              <f.RadioField
                label={t("settings.issuingAdjustment")}
                options={[
                  { value: "keep", label: t("settings.adjustKeep"), disabled: !canUpdate },
                  {
                    value: "align",
                    label: t("settings.adjustAlign"),
                    description: t("settings.adjustAlignHint"),
                    disabled: !canUpdate,
                  },
                ]}
              />
            )}
          </form.AppField>
        </FormSection>

        <FormSection title={t("settings.sectionFooter")} description={t("settings.sectionFooterHint")}>
          <form.AppField name="invoiceFooter" validators={{ onChange: z.string().max(600) }}>
            {(f) => <f.TextareaField label={t("settings.footer")} rows={4} optional />}
          </form.AppField>
        </FormSection>
        <LeaveGuard dirty={dirty} />
      </TabForm>
    </ServerErrors>
  );
}
