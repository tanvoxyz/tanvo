import { create } from "@bufbuild/protobuf";
import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { IssuingDateAdjustment, IssuingDateAnchor, PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import {
  type AppliedCoupon,
  type Coupon,
  CouponFrequency,
  CouponService,
  CouponStatus,
  CouponType,
} from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import {
  type Customer,
  type CustomerConnection,
  CustomerSchema,
  CustomerService,
  ZeroAmountFinalization,
} from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { DunningCampaignService } from "@tanvo/proto/tanvo/dunning/v1/dunning_pb";
import { IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { InvoiceCustomSectionService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { PaymentMethodService } from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import { TaxService } from "@tanvo/proto/tanvo/tax/v1/tax_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Checkbox, Switch } from "@tanvo/ui/checkbox";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { Confirm, Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useDeferredValue, useState } from "react";
import { FieldRow } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumKey, maskOf } from "~/lib/proto.ts";
import { isDecimal } from "../../invoices/-decimal.ts";
import { MoneyOf } from "../../invoices/-lib.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/settings")({
  component: CustomerSettings,
});

function CustomerSettings() {
  const { customerId } = Route.useParams();
  const c = useSuspenseQuery(CustomerService.method.getCustomer, { customerId }).data.customer!;
  const org = useOrg();
  return (
    <div className="flex flex-col gap-8 px-6 py-6">
      <InvoicingSettings key={c.updatedAt?.seconds.toString()} c={c} canEdit={org.can("customers:update")} />
      {org.can("coupons:read") && <AppliedCoupons c={c} />}
      <Connections c={c} canEdit={org.can("customers:update")} />
      {org.can("payment_methods:read") && <PaymentMethods customerId={c.id} />}
    </div>
  );
}

/** An enum shown as a select whose unspecified value means "inherited". */
function EnumSelect<E extends number>({
  label,
  description,
  names,
  values,
  value,
  onChange,
  keyOf,
  disabled,
}: {
  label: string;
  description?: string;
  names: Record<number, string>;
  values: readonly E[];
  value: E;
  onChange: (v: E) => void;
  keyOf: (v: E) => MessageKey;
  disabled?: boolean;
}) {
  const t = useT();
  return (
    <Field label={label} description={description}>
      <Select
        aria-label={label}
        disabled={disabled}
        options={values.map((v) => ({ value: enumKey(names, v), label: t(keyOf(v)) }))}
        value={enumKey(names, value)}
        onValueChange={(k) => onChange(values.find((v) => enumKey(names, v) === k) ?? values[0]!)}
      />
    </Field>
  );
}

type InvoicingEdit = Pick<
  Customer,
  | "finalizeZeroAmountInvoice"
  | "issuingDateAnchor"
  | "issuingDateAdjustment"
  | "paymentMethodType"
  | "taxIds"
  | "skipInvoiceCustomSections"
  | "invoiceCustomSectionIds"
  | "appliedDunningCampaignId"
  | "excludeFromDunningCampaign"
>;

const invoicingPaths: Record<keyof InvoicingEdit, string> = {
  finalizeZeroAmountInvoice: "finalize_zero_amount_invoice",
  issuingDateAnchor: "issuing_date_anchor",
  issuingDateAdjustment: "issuing_date_adjustment",
  paymentMethodType: "payment_method_type",
  taxIds: "tax_ids",
  skipInvoiceCustomSections: "skip_invoice_custom_sections",
  invoiceCustomSectionIds: "invoice_custom_section_ids",
  appliedDunningCampaignId: "applied_dunning_campaign_id",
  excludeFromDunningCampaign: "exclude_from_dunning_campaign",
};

const invoicingOf = (c: Customer): InvoicingEdit => ({
  finalizeZeroAmountInvoice: c.finalizeZeroAmountInvoice || ZeroAmountFinalization.INHERIT,
  issuingDateAnchor: c.issuingDateAnchor,
  issuingDateAdjustment: c.issuingDateAdjustment,
  paymentMethodType: c.paymentMethodType,
  taxIds: [...c.taxIds],
  skipInvoiceCustomSections: c.skipInvoiceCustomSections,
  invoiceCustomSectionIds: [...c.invoiceCustomSectionIds],
  appliedDunningCampaignId: c.appliedDunningCampaignId,
  excludeFromDunningCampaign: c.excludeFromDunningCampaign,
});

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** A list of checkboxes choosing ids. */
function IdChecks({
  items,
  value,
  onChange,
  disabled,
}: {
  items: { id: string; label: string; hint?: string }[];
  value: string[];
  onChange: (ids: string[]) => void;
  disabled?: boolean;
}) {
  return (
    <div className="flex flex-col gap-2">
      {items.map((i) => (
        <Checkbox
          key={i.id}
          label={i.label}
          description={i.hint}
          disabled={disabled}
          checked={value.includes(i.id)}
          onCheckedChange={(on) => onChange(on ? [...value, i.id] : value.filter((x) => x !== i.id))}
        />
      ))}
    </div>
  );
}

function InvoicingSettings({ c, canEdit }: { c: Customer; canEdit: boolean }) {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const initial = invoicingOf(c);
  const [v, setV] = useState(initial);
  const set = (patch: Partial<InvoicingEdit>) => setV((s) => ({ ...s, ...patch }));
  const taxes = useQuery(
    TaxService.method.listTaxes,
    { pageSize: 200 },
    { enabled: org.can("organization:taxes:read") },
  );
  const sections = useQuery(
    InvoiceCustomSectionService.method.listInvoiceCustomSections,
    { pageSize: 100 },
    { enabled: org.can("invoice_custom_sections:read") },
  );
  const campaigns = useQuery(
    DunningCampaignService.method.listDunningCampaigns,
    { pageSize: 100 },
    { enabled: org.can("dunning_campaigns:read") },
  );
  const update = useMutation(CustomerService.method.updateCustomer);
  const changed = (Object.keys(invoicingPaths) as (keyof InvoicingEdit)[]).filter((k) => !same(v[k], initial[k]));
  const disabled = !canEdit;

  const save = async () => {
    await update.mutateAsync({
      customer: create(CustomerSchema, { id: c.id, ...v }),
      updateMask: maskOf(changed.map((k) => invoicingPaths[k])),
    });
    await queryClient.invalidateQueries();
    toast(t("customers.settingsSaved"), { type: "success" });
  };

  return (
    <Section
      title={t("customers.invoicingSettings")}
      description={t("customers.invoicingSettingsHint")}
      actions={
        canEdit && (
          <div className="flex gap-2">
            {changed.length > 0 && (
              <Button size="sm" variant="ghost" onClick={() => setV(initial)}>
                {t("common.discard")}
              </Button>
            )}
            <Button size="sm" variant="primary" disabled={!changed.length} loading={update.isPending} onClick={save}>
              {t("common.save")}
            </Button>
          </div>
        )
      }
    >
      <Card>
        <div className="flex flex-col gap-5">
          <FieldRow>
            <EnumSelect
              label={t("customers.zeroAmount")}
              description={t("customers.zeroAmountHint")}
              names={ZeroAmountFinalization}
              values={[ZeroAmountFinalization.INHERIT, ZeroAmountFinalization.FINALIZE, ZeroAmountFinalization.SKIP]}
              value={v.finalizeZeroAmountInvoice}
              onChange={(x) => set({ finalizeZeroAmountInvoice: x })}
              keyOf={(x) => `customers.zeroAmount.${enumKey(ZeroAmountFinalization, x)}` as MessageKey}
              disabled={disabled}
            />
            <EnumSelect
              label={t("customers.paymentMethodType")}
              description={t("customers.paymentMethodTypeHint")}
              names={PaymentMethodType}
              values={[PaymentMethodType.UNSPECIFIED, PaymentMethodType.PROVIDER, PaymentMethodType.MANUAL]}
              value={v.paymentMethodType}
              onChange={(x) => set({ paymentMethodType: x })}
              keyOf={(x) => `customers.paymentMethodType.${enumKey(PaymentMethodType, x)}` as MessageKey}
              disabled={disabled}
            />
          </FieldRow>
          <FieldRow>
            <EnumSelect
              label={t("customers.issuingDateAnchor")}
              description={t("customers.issuingDateAnchorHint")}
              names={IssuingDateAnchor}
              values={[
                IssuingDateAnchor.UNSPECIFIED,
                IssuingDateAnchor.CURRENT_PERIOD_END,
                IssuingDateAnchor.NEXT_PERIOD_START,
              ]}
              value={v.issuingDateAnchor}
              onChange={(x) => set({ issuingDateAnchor: x })}
              keyOf={(x) => `customers.anchor.${enumKey(IssuingDateAnchor, x)}` as MessageKey}
              disabled={disabled}
            />
            <EnumSelect
              label={t("customers.issuingDateAdjustment")}
              description={t("customers.issuingDateAdjustmentHint")}
              names={IssuingDateAdjustment}
              values={[
                IssuingDateAdjustment.UNSPECIFIED,
                IssuingDateAdjustment.KEEP_ANCHOR,
                IssuingDateAdjustment.ALIGN_WITH_FINALIZATION_DATE,
              ]}
              value={v.issuingDateAdjustment}
              onChange={(x) => set({ issuingDateAdjustment: x })}
              keyOf={(x) => `customers.adjustment.${enumKey(IssuingDateAdjustment, x)}` as MessageKey}
              disabled={disabled}
            />
          </FieldRow>
          {taxes.data && (
            <Field label={t("customers.taxes")} description={t("customers.taxesHint")}>
              {taxes.data.taxes.length === 0 ? (
                <p className="text-callout text-fg-muted">{t("customers.noTaxes")}</p>
              ) : (
                <IdChecks
                  disabled={disabled}
                  items={taxes.data.taxes.map((x) => ({ id: x.id, label: `${x.name} (${x.rate}%)`, hint: x.code }))}
                  value={v.taxIds}
                  onChange={(taxIds) => set({ taxIds })}
                />
              )}
            </Field>
          )}
          {sections.data && (
            <Field label={t("customers.customSections")} description={t("customers.customSectionsHint")}>
              <div className="flex flex-col gap-3">
                <Switch
                  label={t("customers.skipCustomSections")}
                  disabled={disabled}
                  checked={v.skipInvoiceCustomSections}
                  onCheckedChange={(on) =>
                    set({ skipInvoiceCustomSections: on, invoiceCustomSectionIds: on ? [] : v.invoiceCustomSectionIds })
                  }
                />
                {!v.skipInvoiceCustomSections &&
                  (sections.data.invoiceCustomSections.length === 0 ? (
                    <p className="text-callout text-fg-muted">{t("customers.noCustomSections")}</p>
                  ) : (
                    <>
                      <p className="text-caption text-fg-muted">{t("customers.customSectionsInherit")}</p>
                      <IdChecks
                        disabled={disabled}
                        items={sections.data.invoiceCustomSections.map((x) => ({
                          id: x.id,
                          label: x.name,
                          hint: x.code,
                        }))}
                        value={v.invoiceCustomSectionIds}
                        onChange={(invoiceCustomSectionIds) => set({ invoiceCustomSectionIds })}
                      />
                    </>
                  ))}
              </div>
            </Field>
          )}
          {campaigns.data && (
            <Field label={t("customers.dunningCampaign")} description={t("customers.dunningCampaignHint")}>
              <div className="flex flex-col gap-3">
                <Switch
                  label={t("customers.excludeFromDunning")}
                  disabled={disabled}
                  checked={v.excludeFromDunningCampaign}
                  onCheckedChange={(on) =>
                    set({
                      excludeFromDunningCampaign: on,
                      appliedDunningCampaignId: on ? "" : v.appliedDunningCampaignId,
                    })
                  }
                />
                {!v.excludeFromDunningCampaign && (
                  <Select
                    aria-label={t("customers.dunningCampaign")}
                    disabled={disabled}
                    options={[
                      { value: "", label: t("customers.dunningDefault") },
                      ...campaigns.data.dunningCampaigns.map((x) => ({ value: x.id, label: x.name })),
                    ]}
                    value={v.appliedDunningCampaignId}
                    onValueChange={(appliedDunningCampaignId) => set({ appliedDunningCampaignId })}
                  />
                )}
              </div>
            </Field>
          )}
        </div>
      </Card>
    </Section>
  );
}

const frequencyKey = (v: CouponFrequency) => `customers.frequency.${enumKey(CouponFrequency, v)}` as MessageKey;

function AppliedCoupons({ c }: { c: Customer }) {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const queryClient = useQueryClient();
  const q = useQuery(CouponService.method.listAppliedCoupons, { customerId: c.id, pageSize: 100 });
  const terminate = useMutation(CouponService.method.terminateAppliedCoupon);
  const [applying, setApplying] = useState(false);
  const [removing, setRemoving] = useState<AppliedCoupon>();
  const coupons = (q.data?.appliedCoupons ?? []).filter((x) => x.status !== CouponStatus.TERMINATED);
  return (
    <Section
      title={t("customers.coupons")}
      description={t("customers.couponsHint")}
      actions={
        org.can("coupons:attach") && (
          <Button size="sm" icon="add" onClick={() => setApplying(true)}>
            {t("customers.applyCoupon")}
          </Button>
        )
      }
    >
      <Card padded={false}>
        {coupons.length === 0 ? (
          <p className="px-5 py-4 text-callout text-fg-muted">{t("customers.noCoupons")}</p>
        ) : (
          <ul className="divide-y divide-border text-callout">
            {coupons.map((x) => (
              <li key={x.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
                <span className="flex min-w-0 flex-col">
                  <span className="font-medium text-fg">{x.couponName || x.couponCode}</span>
                  <span className="text-fg-muted">
                    {x.amount ? <MoneyOf m={x.amount} /> : `${f.number(x.percentageRate || "0")}%`} ·{" "}
                    {t(frequencyKey(x.frequency))}
                    {x.frequency === CouponFrequency.RECURRING &&
                      ` · ${t("customers.periodsLeft", { count: x.frequencyDurationRemaining })}`}
                    {x.remainingAmount && (
                      <>
                        {" · "}
                        {t("customers.remaining")} <MoneyOf m={x.remainingAmount} />
                      </>
                    )}
                  </span>
                  <span className="text-caption text-fg-subtle">
                    {t("customers.appliedOn")} <DateTime value={dateOf(x.createdAt)} />
                  </span>
                </span>
                {org.can("coupons:detach") && (
                  <Button size="sm" variant="ghost" icon="close" onClick={() => setRemoving(x)}>
                    {t("common.remove")}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>
      {applying && <ApplyCouponDialog c={c} onOpenChange={setApplying} />}
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(undefined)}
        danger
        title={t("customers.removeCouponTitle")}
        description={t("customers.removeCouponHint")}
        confirmLabel={t("common.remove")}
        onConfirm={async () => {
          await terminate.mutateAsync({ appliedCouponId: removing!.id });
          await queryClient.invalidateQueries();
          toast(t("customers.couponRemoved"), { type: "success" });
        }}
      />
    </Section>
  );
}

function ApplyCouponDialog({ c, onOpenChange }: { c: Customer; onOpenChange: (open: boolean) => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(CouponService.method.listCoupons, {
    search: search || undefined,
    filter: 'status = "active"',
    pageSize: 20,
  });
  const [coupon, setCoupon] = useState<Coupon>();
  const [amount, setAmount] = useState("");
  const [rate, setRate] = useState("");
  const [frequency, setFrequency] = useState(CouponFrequency.ONCE);
  const [duration, setDuration] = useState("");
  const [tried, setTried] = useState(false);
  const apply = useMutation(CouponService.method.applyCoupon);
  const fixed = coupon?.couponType === CouponType.FIXED_AMOUNT;
  const currency = coupon?.amount?.currency || c.currency;
  const pick = (x: Coupon | undefined) => {
    setCoupon(x);
    setAmount(x?.amount?.amount ?? "");
    setRate(x?.percentageRate ?? "");
    setFrequency(x?.frequency || CouponFrequency.ONCE);
    setDuration(x?.frequencyDuration ? String(x.frequencyDuration) : "");
  };
  const mismatch = fixed && !!c.currency && !!coupon?.amount?.currency && c.currency !== coupon.amount.currency;
  const valueOk = fixed ? isDecimal(amount) && Number(amount) > 0 : isDecimal(rate) && Number(rate) > 0;
  const durationOk =
    frequency !== CouponFrequency.RECURRING || (Number.isInteger(Number(duration)) && Number(duration) >= 1);
  const valid = !!coupon && valueOk && durationOk && !mismatch;
  const items: ComboboxItem[] = (q.data?.coupons ?? []).map((x) => ({ value: x.id, label: x.name, hint: x.code }));

  const submit = async () => {
    setTried(true);
    if (!valid) return;
    await apply.mutateAsync({
      appliedCoupon: {
        couponId: coupon.id,
        customerId: c.id,
        amount: fixed ? { amount, currency } : undefined,
        percentageRate: fixed ? undefined : rate,
        frequency,
        frequencyDuration: frequency === CouponFrequency.RECURRING ? Number(duration) : undefined,
      },
    });
    await queryClient.invalidateQueries();
    toast(t("customers.couponApplied"), { type: "success" });
    onOpenChange(false);
  };

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t("customers.applyCoupon")}
      description={t("customers.applyCouponHint")}
      footer={
        <>
          <DialogClose />
          <Button variant="primary" loading={apply.isPending} disabled={tried && !valid} onClick={submit}>
            {t("customers.applyCoupon")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field
          label={t("customers.coupon")}
          error={tried && !coupon ? t("common.required") : mismatch ? t("customers.couponCurrency") : undefined}
        >
          <Combobox
            aria-label={t("customers.coupon")}
            placeholder={t("customers.searchCoupon")}
            items={items}
            value={coupon ? { value: coupon.id, label: coupon.name } : null}
            onValueChange={(i) => pick(i ? q.data?.coupons.find((x) => x.id === i.value) : undefined)}
            onInputValueChange={setText}
            loading={q.isFetching}
          />
        </Field>
        {coupon && (
          <>
            <FieldRow>
              {fixed ? (
                <Field
                  label={t("customers.couponAmount", { currency })}
                  error={tried && !valueOk ? t("customers.positive") : undefined}
                >
                  <Input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" mono />
                </Field>
              ) : (
                <Field
                  label={t("customers.couponRate")}
                  error={tried && !valueOk ? t("customers.positive") : undefined}
                >
                  <Input value={rate} onChange={(e) => setRate(e.target.value)} inputMode="decimal" mono />
                </Field>
              )}
              <Field label={t("customers.couponFrequency")}>
                <Select
                  aria-label={t("customers.couponFrequency")}
                  options={[CouponFrequency.ONCE, CouponFrequency.RECURRING, CouponFrequency.FOREVER].map((x) => ({
                    value: enumKey(CouponFrequency, x),
                    label: t(frequencyKey(x)),
                  }))}
                  value={enumKey(CouponFrequency, frequency)}
                  onValueChange={(k) =>
                    setFrequency(
                      [CouponFrequency.ONCE, CouponFrequency.RECURRING, CouponFrequency.FOREVER].find(
                        (x) => enumKey(CouponFrequency, x) === k,
                      ) ?? CouponFrequency.ONCE,
                    )
                  }
                />
              </Field>
            </FieldRow>
            {frequency === CouponFrequency.RECURRING && (
              <Field
                label={t("customers.couponDuration")}
                description={t("customers.couponDurationHint")}
                error={tried && !durationOk ? t("customers.positive") : undefined}
              >
                <Input value={duration} onChange={(e) => setDuration(e.target.value)} inputMode="numeric" mono />
              </Field>
            )}
          </>
        )}
      </div>
    </Dialog>
  );
}

function Connections({ c, canEdit }: { c: Customer; canEdit: boolean }) {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const integrations = useQuery(
    IntegrationService.method.listIntegrations,
    { pageSize: 100 },
    { enabled: org.can("organization:integrations:read") },
  );
  const del = useMutation(CustomerService.method.deleteCustomerConnection);
  const [editing, setEditing] = useState<CustomerConnection | "new">();
  const [removing, setRemoving] = useState<CustomerConnection>();
  const nameOf = (id: string) => integrations.data?.integrations.find((i) => i.id === id)?.name;
  const available = (integrations.data?.integrations ?? []).filter(
    (i) => !c.connections.some((x) => x.integrationId === i.id),
  );
  return (
    <Section
      title={t("customers.connections")}
      description={t("customers.connectionsHint")}
      actions={
        canEdit &&
        available.length > 0 && (
          <Button size="sm" icon="add" onClick={() => setEditing("new")}>
            {t("customers.addConnection")}
          </Button>
        )
      }
    >
      <Card padded={false}>
        {c.connections.length === 0 ? (
          <p className="px-5 py-4 text-callout text-fg-muted">{t("customers.noConnections")}</p>
        ) : (
          <ul className="divide-y divide-border text-callout">
            {c.connections.map((x) => (
              <li key={x.integrationId} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
                <span className="flex min-w-0 flex-col">
                  <span className="flex items-center gap-2 font-medium text-fg">
                    {nameOf(x.integrationId) ?? <span className="capitalize">{x.provider}</span>}
                    {x.isDefault && <Badge tone="info">{t("common.default")}</Badge>}
                  </span>
                  <span className="text-fg-muted">
                    <span className="capitalize">{x.provider}</span>
                    {x.externalCustomerId && (
                      <>
                        {" · "}
                        <span className="font-mono">{x.externalCustomerId}</span>
                      </>
                    )}
                    {x.syncWithProvider && ` · ${t("customers.syncWithProvider")}`}
                  </span>
                </span>
                {canEdit && (
                  <Menu
                    trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />}
                    items={[
                      { label: t("common.edit"), icon: "edit", onClick: () => setEditing(x) },
                      "separator",
                      { label: t("common.remove"), icon: "delete", danger: true, onClick: () => setRemoving(x) },
                    ]}
                  />
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>
      {editing && (
        <ConnectionDialog
          customerId={c.id}
          connection={editing === "new" ? undefined : editing}
          integrations={editing === "new" ? available : (integrations.data?.integrations ?? [])}
          onOpenChange={(o) => !o && setEditing(undefined)}
        />
      )}
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(undefined)}
        danger
        title={t("customers.removeConnectionTitle")}
        description={t("customers.removeConnectionHint")}
        confirmLabel={t("common.remove")}
        onConfirm={async () => {
          await del.mutateAsync({ customerId: c.id, integrationId: removing!.integrationId });
          await queryClient.invalidateQueries();
          toast(t("customers.connectionRemoved"), { type: "success" });
        }}
      />
    </Section>
  );
}

function ConnectionDialog({
  customerId,
  connection,
  integrations,
  onOpenChange,
}: {
  customerId: string;
  connection: CustomerConnection | undefined;
  integrations: { id: string; name: string; code: string }[];
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [integrationId, setIntegrationId] = useState(connection?.integrationId ?? integrations[0]?.id ?? "");
  const [externalId, setExternalId] = useState(connection?.externalCustomerId ?? "");
  const [sync, setSync] = useState(connection?.syncWithProvider ?? false);
  const [subsidiary, setSubsidiary] = useState(connection?.subsidiaryId ?? "");
  const [isDefault, setIsDefault] = useState(connection?.isDefault ?? false);
  const [tried, setTried] = useState(false);
  const upsert = useMutation(CustomerService.method.upsertCustomerConnection);
  const valid = !!integrationId && (sync || !!externalId.trim());
  const submit = async () => {
    setTried(true);
    if (!valid) return;
    await upsert.mutateAsync({
      customerId,
      connection: {
        integrationId,
        externalCustomerId: externalId.trim(),
        syncWithProvider: sync,
        subsidiaryId: subsidiary.trim(),
        providerPaymentMethods: connection?.providerPaymentMethods ?? [],
        isDefault,
      },
    });
    await queryClient.invalidateQueries();
    toast(t("customers.connectionSaved"), { type: "success" });
    onOpenChange(false);
  };
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t(connection ? "customers.editConnection" : "customers.addConnection")}
      description={t("customers.connectionHint")}
      footer={
        <>
          <DialogClose />
          <Button variant="primary" loading={upsert.isPending} disabled={tried && !valid} onClick={submit}>
            {t("common.save")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field label={t("customers.integration")}>
          <Select
            aria-label={t("customers.integration")}
            disabled={!!connection}
            options={integrations.map((i) => ({ value: i.id, label: i.name || i.code }))}
            value={integrationId}
            onValueChange={setIntegrationId}
          />
        </Field>
        <Field
          label={t("customers.providerCustomerId")}
          description={t("customers.providerCustomerIdHint")}
          error={tried && !valid ? t("customers.providerCustomerIdRequired") : undefined}
        >
          <Input value={externalId} onChange={(e) => setExternalId(e.target.value)} maxLength={255} mono />
        </Field>
        <Field label={t("customers.subsidiary")} description={t("customers.subsidiaryHint")} optional>
          <Input value={subsidiary} onChange={(e) => setSubsidiary(e.target.value)} maxLength={255} mono />
        </Field>
        <Switch
          label={t("customers.syncConnection")}
          description={t("customers.syncConnectionHint")}
          checked={sync}
          onCheckedChange={setSync}
        />
        <Switch
          label={t("customers.defaultConnection")}
          description={t("customers.defaultConnectionHint")}
          checked={isDefault}
          onCheckedChange={setIsDefault}
        />
      </div>
    </Dialog>
  );
}

function PaymentMethods({ customerId }: { customerId: string }) {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const q = useQuery(PaymentMethodService.method.listPaymentMethods, { customerId, pageSize: 100 });
  const setDefault = useMutation(PaymentMethodService.method.setDefaultPaymentMethod);
  const del = useMutation(PaymentMethodService.method.deletePaymentMethod);
  const [removing, setRemoving] = useState<string>();
  const methods = q.data?.paymentMethods ?? [];
  return (
    <Section title={t("customers.paymentMethods")} description={t("customers.paymentMethodsHint")}>
      <Card padded={false}>
        {methods.length === 0 ? (
          <p className="px-5 py-4 text-callout text-fg-muted">{t("customers.noPaymentMethods")}</p>
        ) : (
          <ul className="divide-y divide-border text-callout">
            {methods.map((m) => {
              const d = m.details;
              const items: MenuEntry[] = [
                ...(!m.isDefault && org.can("payment_methods:update")
                  ? [
                      {
                        label: t("customers.makeDefault"),
                        icon: "check" as const,
                        onClick: async () => {
                          await setDefault.mutateAsync({ customerId, paymentMethodId: m.id });
                          await queryClient.invalidateQueries();
                          toast(t("customers.defaultSet"), { type: "success" });
                        },
                      },
                    ]
                  : []),
                ...(org.can("payment_methods:delete")
                  ? [
                      {
                        label: t("common.delete"),
                        icon: "delete" as const,
                        danger: true,
                        onClick: () => setRemoving(m.id),
                      },
                    ]
                  : []),
              ];
              return (
                <li key={m.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
                  <span className="flex min-w-0 flex-col">
                    <span className="flex items-center gap-2 font-medium text-fg">
                      <span className="capitalize">{d?.brand || d?.type || t("customers.paymentMethod")}</span>
                      {d?.last4 && <span className="font-mono">•••• {d.last4}</span>}
                      {m.isDefault && <Badge tone="info">{t("common.default")}</Badge>}
                    </span>
                    <span className="text-fg-muted">
                      {d?.expMonth ? `${String(d.expMonth).padStart(2, "0")}/${d.expYear} · ` : ""}
                      <span className="font-mono">{m.providerMethodId}</span>
                    </span>
                  </span>
                  {items.length > 0 && (
                    <Menu
                      trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />}
                      items={items}
                    />
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </Card>
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(undefined)}
        danger
        title={t("customers.deletePaymentMethodTitle")}
        description={t("customers.deletePaymentMethodHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ customerId, paymentMethodId: removing! });
          await queryClient.invalidateQueries();
          toast(t("customers.paymentMethodDeleted"), { type: "success" });
        }}
      />
    </Section>
  );
}
