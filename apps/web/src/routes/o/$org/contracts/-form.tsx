// The fields of the contract forms and the API messages they make.
import type { MessageInitShape } from "@bufbuild/protobuf";
import { useQuery } from "@connectrpc/connect-query";
import type { Plan } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { InvoiceCustomSectionService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { PaymentMethodService } from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import type { Contract, ContractSchema } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { BillingTime } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Switch } from "@tanvo/ui/checkbox";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dayOf, enumKey, protoDay } from "~/lib/proto.ts";
import { MultiPicker } from "../plans/-kit.tsx";
import { dayString, endOfDay, PlanPicker, startOfDay } from "../subscriptions/-form.tsx";

/** The values of a contract form; empty strings are unset. */
export type ContractValues = {
  name: string;
  plan: Plan | undefined;
  billingTime: "calendar" | "anniversary";
  startedAt: string;
  endedAt: string;
  anchor: string;
  purchaseOrderNumber: string;
  consolidateInvoice: boolean;
  paymentMethodType: PaymentMethodType;
  paymentMethodId: string;
  billingEntityId: string;
  skipSections: boolean;
  sectionIds: string[];
};

/** Which fields a form edits: every one when creating or for a pending contract, fewer for an active one. */
export type ContractFormMode = "create" | "pending" | "active";

const today = () => new Date().toISOString().slice(0, 10);

/** The values of a new contract. */
export const newContractValues = (): ContractValues => ({
  name: "",
  plan: undefined,
  billingTime: "calendar",
  startedAt: today(),
  endedAt: "",
  anchor: "",
  purchaseOrderNumber: "",
  consolidateInvoice: true,
  paymentMethodType: PaymentMethodType.UNSPECIFIED,
  paymentMethodId: "",
  billingEntityId: "",
  skipSections: false,
  sectionIds: [],
});

/** The values of an existing contract, with its plan once loaded. */
export const contractValues = (c: Contract, plan: Plan | undefined): ContractValues => ({
  name: c.name,
  plan,
  billingTime: c.billingTime === BillingTime.ANNIVERSARY ? "anniversary" : "calendar",
  startedAt: dayString(c.startedAt),
  endedAt: dayString(c.endedAt),
  anchor: dayOf(c.billingAnchorDate) ?? "",
  purchaseOrderNumber: c.purchaseOrderNumber,
  consolidateInvoice: c.consolidateInvoice,
  paymentMethodType: c.paymentMethodType,
  paymentMethodId: c.paymentMethodId,
  billingEntityId: c.billingEntityId,
  skipSections: c.skipInvoiceCustomSections,
  sectionIds: [...c.invoiceCustomSectionIds],
});

/** The errors of a contract form, by field. */
export function contractErrors(v: ContractValues, mode: ContractFormMode, required: string, endBeforeStart: string) {
  return {
    startedAt: mode !== "active" && !v.startedAt ? required : undefined,
    endedAt: v.endedAt && v.startedAt && v.endedAt < v.startedAt ? endBeforeStart : undefined,
  };
}

/** The contract message of the values; unset strings are left out. */
export function contractOf(v: ContractValues): MessageInitShape<typeof ContractSchema> {
  const provider = v.paymentMethodType === PaymentMethodType.PROVIDER;
  return {
    name: v.name.trim() || undefined,
    planCode: v.plan?.code,
    billingTime: v.billingTime === "anniversary" ? BillingTime.ANNIVERSARY : BillingTime.CALENDAR,
    startedAt: startOfDay(v.startedAt),
    endedAt: endOfDay(v.endedAt),
    billingAnchorDate: protoDay(v.anchor || undefined),
    purchaseOrderNumber: v.purchaseOrderNumber.trim() || undefined,
    consolidateInvoice: v.consolidateInvoice,
    paymentMethodType: v.paymentMethodType || undefined,
    paymentMethodId: provider ? v.paymentMethodId || undefined : undefined,
    billingEntityId: v.billingEntityId || undefined,
    skipInvoiceCustomSections: v.skipSections,
    invoiceCustomSectionIds: v.skipSections ? [] : v.sectionIds,
  };
}

/** The update paths an edit form sends, those whose value changed. */
export function contractPaths(before: ContractValues, after: ContractValues, mode: ContractFormMode): string[] {
  const a = contractOf(before);
  const b = contractOf(after);
  const same = (x: unknown, y: unknown) => JSON.stringify(x ?? null) === JSON.stringify(y ?? null);
  const fields: [keyof typeof b, string, boolean][] = [
    ["name", "name", true],
    ["planCode", "plan_code", mode !== "active"],
    ["billingTime", "billing_time", mode !== "active"],
    ["startedAt", "started_at", mode !== "active"],
    ["billingAnchorDate", "billing_anchor_date", mode !== "active"],
    ["endedAt", "ended_at", true],
    ["purchaseOrderNumber", "purchase_order_number", true],
    ["consolidateInvoice", "consolidate_invoice", true],
    ["paymentMethodType", "payment_method_type", true],
    ["paymentMethodId", "payment_method_id", true],
    ["billingEntityId", "billing_entity_id", true],
    ["skipInvoiceCustomSections", "skip_invoice_custom_sections", true],
    ["invoiceCustomSectionIds", "invoice_custom_section_ids", true],
  ];
  return fields.filter(([k, , allowed]) => allowed && !same(a[k], b[k])).map(([, path]) => path);
}

/** The schedule of a contract: its plan, billing time, start and billing anchor, then its end. */
export function ScheduleFields({
  value,
  onChange,
  mode,
  planChanged,
  errors,
}: {
  value: ContractValues;
  onChange: (patch: Partial<ContractValues>) => void;
  mode: ContractFormMode;
  planChanged?: boolean;
  errors: { startedAt?: string; endedAt?: string };
}) {
  const t = useT();
  const locked = mode === "active";
  return (
    <FormSection title={t("contracts.schedule")} description={t("contracts.scheduleHint")}>
      {locked && <Callout tone="info">{t("contracts.activeLocked")}</Callout>}
      <Field label={t("contracts.plan")} optional description={t("contracts.planHint")}>
        {locked ? (
          <span className="text-body text-fg">{value.plan?.name ?? t("contracts.noPlan")}</span>
        ) : (
          <PlanPicker value={value.plan} onChange={(plan) => onChange({ plan })} />
        )}
      </Field>
      {planChanged && <Callout tone="warning">{t("contracts.planChangeWarning")}</Callout>}
      <Field label={t("contracts.billingTime")} description={t("contracts.billingTimeHint")}>
        <Select
          aria-label={t("contracts.billingTime")}
          value={value.billingTime}
          disabled={locked}
          onValueChange={(v) => onChange({ billingTime: v })}
          options={[
            { value: "calendar", label: t("subscriptions.billingTime.calendar") },
            { value: "anniversary", label: t("subscriptions.billingTime.anniversary") },
          ]}
        />
      </Field>
      <FieldRow>
        <Field label={t("contracts.startDate")} description={t("contracts.startDateHint")} error={errors.startedAt}>
          <Input
            type="date"
            value={value.startedAt}
            disabled={locked}
            onChange={(e) => onChange({ startedAt: e.target.value })}
          />
        </Field>
        <Field label={t("contracts.anchorDate")} optional description={t("contracts.anchorDateHint")}>
          <Input
            type="date"
            value={value.anchor}
            disabled={locked}
            onChange={(e) => onChange({ anchor: e.target.value })}
          />
        </Field>
      </FieldRow>
      <Field label={t("contracts.endDate")} optional description={t("contracts.endDateHint")} error={errors.endedAt}>
        <Input
          type="date"
          value={value.endedAt}
          min={value.startedAt || undefined}
          onChange={(e) => onChange({ endedAt: e.target.value })}
        />
      </Field>
    </FormSection>
  );
}

const paymentTypes = [PaymentMethodType.UNSPECIFIED, PaymentMethodType.PROVIDER, PaymentMethodType.MANUAL];
const paymentTypeKeys: Record<PaymentMethodType, MessageKey> = {
  [PaymentMethodType.UNSPECIFIED]: "subscriptions.paymentMethod.inherit",
  [PaymentMethodType.PROVIDER]: "subscriptions.paymentMethod.provider",
  [PaymentMethodType.MANUAL]: "subscriptions.paymentMethod.manual",
};
const DEFAULT = "default";

/** The invoicing and payment settings of a contract. */
export function ContractInvoicingFields({
  value,
  onChange,
  customerId,
}: {
  value: ContractValues;
  onChange: (patch: Partial<ContractValues>) => void;
  customerId: string | undefined;
}) {
  const t = useT();
  const org = useOrg();
  const entities = useQuery(
    BillingEntityService.method.listBillingEntities,
    { pageSize: 100 },
    { enabled: org.can("billing_entities:read") },
  );
  const sections = useQuery(
    InvoiceCustomSectionService.method.listInvoiceCustomSections,
    { pageSize: 100 },
    { enabled: org.can("invoice_custom_sections:read") },
  );
  const provider = value.paymentMethodType === PaymentMethodType.PROVIDER;
  const methods = useQuery(
    PaymentMethodService.method.listPaymentMethods,
    { customerId: customerId ?? "", pageSize: 100 },
    { enabled: provider && !!customerId && org.can("payment_methods:read") },
  );
  const entityOptions = [
    { value: DEFAULT, label: t("contracts.customerDefault") },
    ...(entities.data?.billingEntities ?? [])
      .filter((e) => !e.archivedAt || e.id === value.billingEntityId)
      .map((e) => ({ value: e.id, label: e.name, hint: e.code })),
  ];
  const methodOptions = [
    { value: DEFAULT, label: t("contracts.defaultPaymentMethod") },
    ...(methods.data?.paymentMethods ?? []).map((m) => ({
      value: m.id,
      label: [
        m.details?.brand || m.details?.type || t("contracts.paymentMethod"),
        m.details?.last4 && `•••• ${m.details.last4}`,
      ]
        .filter(Boolean)
        .join(" "),
      hint: m.providerMethodId,
    })),
  ];
  return (
    <FormSection title={t("contracts.invoicing")} description={t("contracts.invoicingHint")}>
      <FieldRow>
        <Field label={t("contracts.purchaseOrder")} optional>
          <Input
            value={value.purchaseOrderNumber}
            maxLength={255}
            onChange={(e) => onChange({ purchaseOrderNumber: e.target.value })}
          />
        </Field>
        <Field label={t("contracts.billingEntity")} description={t("contracts.billingEntityHint")}>
          <Select
            aria-label={t("contracts.billingEntity")}
            options={entityOptions}
            value={value.billingEntityId || DEFAULT}
            disabled={!org.can("billing_entities:read")}
            onValueChange={(v) => onChange({ billingEntityId: v === DEFAULT ? "" : v })}
          />
        </Field>
      </FieldRow>
      <FieldRow>
        <Field label={t("contracts.paymentMethodType")}>
          <Select
            aria-label={t("contracts.paymentMethodType")}
            options={paymentTypes.map((p) => ({
              value: enumKey(PaymentMethodType, p),
              label: t(paymentTypeKeys[p]),
            }))}
            value={enumKey(PaymentMethodType, value.paymentMethodType)}
            onValueChange={(v) =>
              onChange({
                paymentMethodType: paymentTypes.find((p) => enumKey(PaymentMethodType, p) === v) ?? 0,
                paymentMethodId: "",
              })
            }
          />
        </Field>
        {provider && (
          <Field label={t("contracts.paymentMethod")} description={t("contracts.paymentMethodHint")}>
            <Select
              aria-label={t("contracts.paymentMethod")}
              options={methodOptions}
              value={value.paymentMethodId || DEFAULT}
              disabled={!customerId || !org.can("payment_methods:read")}
              onValueChange={(v) => onChange({ paymentMethodId: v === DEFAULT ? "" : v })}
            />
          </Field>
        )}
      </FieldRow>
      <Switch
        label={t("contracts.consolidateInvoice")}
        description={t("contracts.consolidateInvoiceHint")}
        checked={value.consolidateInvoice}
        onCheckedChange={(consolidateInvoice) => onChange({ consolidateInvoice })}
      />
      {sections.data && (
        <Field label={t("contracts.customSections")} description={t("contracts.customSectionsHint")}>
          <div className="flex flex-col gap-3">
            <Switch
              label={t("contracts.skipCustomSections")}
              checked={value.skipSections}
              onCheckedChange={(skipSections) => onChange({ skipSections })}
            />
            {!value.skipSections && sections.data.invoiceCustomSections.length > 0 && (
              <MultiPicker
                aria-label={t("contracts.customSections")}
                placeholder={t("contracts.customSectionsInherit")}
                items={sections.data.invoiceCustomSections.map((x) => ({ value: x.id, label: x.name, hint: x.code }))}
                value={value.sectionIds}
                onChange={(sectionIds) => onChange({ sectionIds })}
              />
            )}
          </div>
        </Field>
      )}
    </FormSection>
  );
}
