// The form of a wallet, shared by its create and edit pages.
import { useQuery } from "@connectrpc/connect-query";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { FeeType, PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import type { Wallet } from "@tanvo/proto/tanvo/wallet/v1/wallet_pb";
import { Badge } from "@tanvo/ui/badge";
import { Checkbox, Switch } from "@tanvo/ui/checkbox";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { isDecimal } from "../../invoices/-decimal.ts";
import { feeTypeKey } from "../../invoices/-lib.tsx";
import { MetricPicker } from "../../subscriptions/-alerts.tsx";
import { dayString } from "../../subscriptions/-form.tsx";
import { PaymentMethodSelect, type RuleEdit, RulesEditor, ruleEdit, ruleValid } from "./-wallet.tsx";

/** The values of the wallet form. */
export type WalletEdit = {
  name: string;
  code: string;
  rateAmount: string;
  priority: string;
  expiresAt: string;
  paidTopUpMin: string;
  paidTopUpMax: string;
  invoiceRequiresSuccessfulPayment: boolean;
  feeTypes: FeeType[];
  metricIds: string[];
  paymentMethodType: PaymentMethodType;
  purchaseOrderNumber: string;
  traceable: boolean;
  paidCredits: string;
  grantedCredits: string;
  transactionName: string;
  ignoreLimits: boolean;
  rules: RuleEdit[];
};

/** The form values of a new wallet. */
export const newWallet = (): WalletEdit => ({
  name: "",
  code: "",
  rateAmount: "1",
  priority: "",
  expiresAt: "",
  paidTopUpMin: "",
  paidTopUpMax: "",
  invoiceRequiresSuccessfulPayment: false,
  feeTypes: [],
  metricIds: [],
  paymentMethodType: PaymentMethodType.UNSPECIFIED,
  purchaseOrderNumber: "",
  traceable: false,
  paidCredits: "",
  grantedCredits: "",
  transactionName: "",
  ignoreLimits: false,
  rules: [],
});

/** The form values of a stored wallet. */
export const walletEdit = (w: Wallet, key: () => number): WalletEdit => ({
  ...newWallet(),
  name: w.name,
  code: w.code,
  rateAmount: w.rateAmount,
  priority: w.priority ? String(w.priority) : "",
  expiresAt: dayString(w.expiresAt),
  paidTopUpMin: w.paidTopUpMinAmount,
  paidTopUpMax: w.paidTopUpMaxAmount,
  invoiceRequiresSuccessfulPayment: w.invoiceRequiresSuccessfulPayment,
  feeTypes: [...w.allowedFeeTypes],
  metricIds: [...w.billableMetricIds],
  paymentMethodType: w.paymentMethodType,
  purchaseOrderNumber: w.purchaseOrderNumber,
  traceable: w.traceable,
  rules: w.recurringTransactionRules.map((r) => ruleEdit(r, key())),
});

const opt = (v: string) => !v.trim() || isDecimal(v);

/** Whether the wallet form is valid. */
export function walletValid(v: WalletEdit, creating: boolean): boolean {
  const priority = !v.priority.trim() || (/^\d+$/.test(v.priority.trim()) && +v.priority >= 1 && +v.priority <= 50);
  const limits =
    opt(v.paidTopUpMin) &&
    opt(v.paidTopUpMax) &&
    (!v.paidTopUpMin.trim() || !v.paidTopUpMax.trim() || Number(v.paidTopUpMin) <= Number(v.paidTopUpMax));
  return (
    priority &&
    limits &&
    (!creating ||
      (isDecimal(v.rateAmount) && Number(v.rateAmount) > 0 && opt(v.paidCredits) && opt(v.grantedCredits))) &&
    v.rules.every(ruleValid)
  );
}

const feeTypes = [FeeType.SUBSCRIPTION, FeeType.CHARGE, FeeType.FIXED_CHARGE, FeeType.COMMITMENT];

function MetricBadge({ id, onRemove }: { id: string; onRemove: () => void }) {
  const t = useT();
  const m = useQuery(BillableMetricService.method.getBillableMetric, { billableMetricId: id }).data?.billableMetric;
  return (
    <Badge>
      {m?.name ?? id.slice(0, 8)}
      <button
        type="button"
        className="ml-1 text-fg-muted hover:text-fg"
        aria-label={t("common.remove")}
        onClick={onRemove}
      >
        ×
      </button>
    </Badge>
  );
}

/**
 * The fields of a wallet. Without privileged (`wallets:update`), the
 * granted credits, the paid top-up limit override and the recurring rules
 * are left out, as the server refuses them.
 */
export function WalletFields({
  value,
  onChange,
  currency,
  creating,
  privileged,
  tried,
  nextKey,
}: {
  value: WalletEdit;
  onChange: (v: WalletEdit) => void;
  currency: string;
  creating: boolean;
  privileged: boolean;
  tried: boolean;
  nextKey: () => number;
}) {
  const t = useT();
  const set = (p: Partial<WalletEdit>) => onChange({ ...value, ...p });
  const err = (ok: boolean) => (tried && !ok ? t("wallets.invalid") : undefined);
  return (
    <>
      <FormSection title={t("wallets.general")} description={t("wallets.generalHint")}>
        <FieldRow>
          <Field label={t("common.name")} optional>
            <Input value={value.name} onChange={(e) => set({ name: e.target.value })} maxLength={255} />
          </Field>
          <Field label={t("common.code")} optional description={t("wallets.codeHint")}>
            <Input
              value={value.code}
              onChange={(e) => set({ code: e.target.value })}
              maxLength={255}
              mono
              disabled={!creating}
            />
          </Field>
        </FieldRow>
        <FieldRow>
          <Field label={t("common.currency")}>
            <Input value={currency} readOnly disabled mono />
          </Field>
          <Field
            label={t("wallets.rate")}
            description={t("wallets.rateHint", { currency })}
            error={creating ? err(isDecimal(value.rateAmount) && Number(value.rateAmount) > 0) : undefined}
          >
            <Input
              value={value.rateAmount}
              onChange={(e) => set({ rateAmount: e.target.value })}
              inputMode="decimal"
              suffix={currency}
              mono
              disabled={!creating}
            />
          </Field>
        </FieldRow>
        <FieldRow>
          <Field
            label={t("wallets.priority")}
            optional
            description={t("wallets.priorityHint")}
            error={err(
              !value.priority.trim() ||
                (/^\d+$/.test(value.priority.trim()) && +value.priority >= 1 && +value.priority <= 50),
            )}
          >
            <Input
              value={value.priority}
              onChange={(e) => set({ priority: e.target.value })}
              inputMode="numeric"
              mono
            />
          </Field>
          <Field label={t("wallets.expiresAt")} optional description={t("wallets.expiresAtHint")}>
            <Input type="date" value={value.expiresAt} onChange={(e) => set({ expiresAt: e.target.value })} />
          </Field>
        </FieldRow>
        {creating && (
          <Switch
            label={t("wallets.traceable")}
            description={t("wallets.traceableHint")}
            checked={value.traceable}
            onCheckedChange={(c) => set({ traceable: c })}
          />
        )}
      </FormSection>
      {creating && (
        <FormSection title={t("wallets.initialTopUp")} description={t("wallets.initialTopUpHint")}>
          <FieldRow>
            <Field label={t("wallets.paidCredits")} optional error={err(opt(value.paidCredits))}>
              <Input
                value={value.paidCredits}
                onChange={(e) => set({ paidCredits: e.target.value })}
                inputMode="decimal"
                mono
              />
            </Field>
            {privileged && (
              <Field label={t("wallets.grantedCredits")} optional error={err(opt(value.grantedCredits))}>
                <Input
                  value={value.grantedCredits}
                  onChange={(e) => set({ grantedCredits: e.target.value })}
                  inputMode="decimal"
                  mono
                />
              </Field>
            )}
          </FieldRow>
          <Field label={t("wallets.transactionName")} optional>
            <Input
              value={value.transactionName}
              onChange={(e) => set({ transactionName: e.target.value })}
              maxLength={255}
            />
          </Field>
          {privileged && (
            <Switch
              label={t("wallets.ignoreLimits")}
              checked={value.ignoreLimits}
              onCheckedChange={(c) => set({ ignoreLimits: c })}
            />
          )}
        </FormSection>
      )}
      <FormSection title={t("wallets.topUps")} description={t("wallets.topUpsHint")}>
        <FieldRow>
          <Field label={t("wallets.minTopUp")} optional error={err(opt(value.paidTopUpMin))}>
            <Input
              value={value.paidTopUpMin}
              onChange={(e) => set({ paidTopUpMin: e.target.value })}
              inputMode="decimal"
              suffix={currency}
              mono
            />
          </Field>
          <Field
            label={t("wallets.maxTopUp")}
            optional
            error={err(
              opt(value.paidTopUpMax) &&
                (!value.paidTopUpMin.trim() ||
                  !value.paidTopUpMax.trim() ||
                  Number(value.paidTopUpMin) <= Number(value.paidTopUpMax)),
            )}
          >
            <Input
              value={value.paidTopUpMax}
              onChange={(e) => set({ paidTopUpMax: e.target.value })}
              inputMode="decimal"
              suffix={currency}
              mono
            />
          </Field>
        </FieldRow>
        <FieldRow>
          <Field label={t("wallets.paymentMethod")}>
            <PaymentMethodSelect value={value.paymentMethodType} onChange={(v) => set({ paymentMethodType: v })} />
          </Field>
          <Field label={t("subscriptions.purchaseOrder")} optional>
            <Input
              value={value.purchaseOrderNumber}
              onChange={(e) => set({ purchaseOrderNumber: e.target.value })}
              maxLength={255}
            />
          </Field>
        </FieldRow>
        <Switch
          label={t("wallets.requiresPayment")}
          description={t("wallets.requiresPaymentHint")}
          checked={value.invoiceRequiresSuccessfulPayment}
          onCheckedChange={(c) => set({ invoiceRequiresSuccessfulPayment: c })}
        />
      </FormSection>
      <FormSection title={t("wallets.appliesTo")} description={t("wallets.appliesToHint")}>
        <div className="flex flex-col gap-2">
          {feeTypes.map((ft) => (
            <Checkbox
              key={ft}
              label={t(feeTypeKey(ft))}
              checked={value.feeTypes.includes(ft)}
              onCheckedChange={(c) =>
                set({ feeTypes: c ? [...value.feeTypes, ft] : value.feeTypes.filter((x) => x !== ft) })
              }
            />
          ))}
        </div>
        <Field label={t("wallets.metrics")} optional description={t("wallets.metricsHint")}>
          <div className="flex flex-col gap-2">
            {value.metricIds.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {value.metricIds.map((id) => (
                  <MetricBadge
                    key={id}
                    id={id}
                    onRemove={() => set({ metricIds: value.metricIds.filter((x) => x !== id) })}
                  />
                ))}
              </div>
            )}
            <MetricPicker
              value=""
              onChange={(id) => id && !value.metricIds.includes(id) && set({ metricIds: [...value.metricIds, id] })}
            />
          </div>
        </Field>
      </FormSection>
      {privileged && (
        <FormSection title={t("wallets.rules")} description={t("wallets.rulesHint")}>
          <RulesEditor rules={value.rules} onChange={(rules) => set({ rules })} nextKey={nextKey} tried={tried} />
        </FormSection>
      )}
    </>
  );
}
