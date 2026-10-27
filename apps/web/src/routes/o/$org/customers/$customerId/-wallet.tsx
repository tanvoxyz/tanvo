// Helpers of the wallet pages: badges, the labels of transactions and the
// editor of recurring top-up rules.
import type { MessageInitShape } from "@bufbuild/protobuf";
import { Interval, PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import {
  RecurringMethod,
  type RecurringTransactionRule,
  type RecurringTransactionRuleSchema,
  RecurringTrigger,
  SettlementStatus,
  TransactionSource,
  TransactionStatus,
  type Wallet,
  WalletStatus,
} from "@tanvo/proto/tanvo/wallet/v1/wallet_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { Segmented } from "@tanvo/ui/tabs";
import { enumKey } from "~/lib/proto.ts";
import { isDecimal } from "../../invoices/-decimal.ts";
import { dayString, endOfDay, startOfDay } from "../../subscriptions/-form.tsx";
import { intervalKey } from "../../subscriptions/-lib.tsx";

/** The badge of a wallet's state. */
export function WalletStatusBadge({ w }: { w: Pick<Wallet, "status" | "depletedOngoingBalance"> }) {
  const t = useT();
  if (w.status === WalletStatus.TERMINATED)
    return (
      <Badge tone="neutral" dot>
        {t("wallets.status.terminated")}
      </Badge>
    );
  return (
    <span className="inline-flex items-center gap-1.5">
      <Badge tone="success" dot>
        {t("wallets.status.active")}
      </Badge>
      {w.depletedOngoingBalance && <Badge tone="warning">{t("wallets.depleted")}</Badge>}
    </span>
  );
}

/** The label of a transaction's nature. */
export const transactionStatusKey = (v: TransactionStatus) =>
  `wallets.txStatus.${enumKey(TransactionStatus, v)}` as MessageKey;

/** The label of a transaction's settlement. */
export const settlementKey = (v: SettlementStatus) =>
  `wallets.settlement.${enumKey(SettlementStatus, v)}` as MessageKey;

/** The label of what created a transaction. */
export const sourceKey = (v: TransactionSource) => `wallets.source.${enumKey(TransactionSource, v)}` as MessageKey;

/** The tone of a transaction's settlement. */
export const settlementTone = (v: SettlementStatus) =>
  v === SettlementStatus.SETTLED ? "success" : v === SettlementStatus.FAILED ? "danger" : "warning";

/** A recurring rule in a form. */
export type RuleEdit = {
  key: number;
  id: string;
  trigger: "interval" | "threshold";
  interval: Interval;
  thresholdCredits: string;
  method: "fixed" | "target";
  paidCredits: string;
  grantedCredits: string;
  targetOngoingBalance: string;
  grantsTargetTopUp: boolean;
  invoiceRequiresSuccessfulPayment: boolean;
  startedAt: string;
  expiresAt: string;
  transactionName: string;
};

/** A new recurring rule. */
export const newRule = (key: number): RuleEdit => ({
  key,
  id: "",
  trigger: "interval",
  interval: Interval.MONTHLY,
  thresholdCredits: "",
  method: "fixed",
  paidCredits: "",
  grantedCredits: "",
  targetOngoingBalance: "",
  grantsTargetTopUp: false,
  invoiceRequiresSuccessfulPayment: false,
  startedAt: "",
  expiresAt: "",
  transactionName: "",
});

/** A stored recurring rule as a form rule. */
export const ruleEdit = (r: RecurringTransactionRule, key: number): RuleEdit => ({
  key,
  id: r.id,
  trigger: r.trigger === RecurringTrigger.THRESHOLD ? "threshold" : "interval",
  interval: r.interval || Interval.MONTHLY,
  thresholdCredits: r.thresholdCredits,
  method: r.method === RecurringMethod.TARGET ? "target" : "fixed",
  paidCredits: r.paidCredits,
  grantedCredits: r.grantedCredits,
  targetOngoingBalance: r.targetOngoingBalance,
  grantsTargetTopUp: r.grantsTargetTopUp,
  invoiceRequiresSuccessfulPayment: r.invoiceRequiresSuccessfulPayment,
  startedAt: dayString(r.startedAt),
  expiresAt: dayString(r.expiresAt),
  transactionName: r.transactionName,
});

const dec = (v: string) => !v.trim() || isDecimal(v);

/** Whether a form rule is complete and valid. */
export function ruleValid(r: RuleEdit): boolean {
  if (r.trigger === "threshold" && !isDecimal(r.thresholdCredits)) return false;
  if (r.method === "target") return isDecimal(r.targetOngoingBalance);
  return dec(r.paidCredits) && dec(r.grantedCredits) && !!(r.paidCredits.trim() || r.grantedCredits.trim());
}

/** A form rule as the API's message. */
export function ruleInit(r: RuleEdit): MessageInitShape<typeof RecurringTransactionRuleSchema> {
  const threshold = r.trigger === "threshold";
  const target = r.method === "target";
  return {
    id: r.id || undefined,
    trigger: threshold ? RecurringTrigger.THRESHOLD : RecurringTrigger.INTERVAL,
    interval: threshold ? undefined : r.interval,
    thresholdCredits: threshold ? r.thresholdCredits.trim() : undefined,
    method: target ? RecurringMethod.TARGET : RecurringMethod.FIXED,
    paidCredits: !target ? r.paidCredits.trim() || undefined : undefined,
    grantedCredits: !target ? r.grantedCredits.trim() || undefined : undefined,
    targetOngoingBalance: target ? r.targetOngoingBalance.trim() : undefined,
    grantsTargetTopUp: target ? r.grantsTargetTopUp : undefined,
    invoiceRequiresSuccessfulPayment: r.invoiceRequiresSuccessfulPayment,
    startedAt: startOfDay(r.startedAt),
    expiresAt: endOfDay(r.expiresAt),
    transactionName: r.transactionName.trim() || undefined,
  };
}

const intervals = [Interval.WEEKLY, Interval.MONTHLY, Interval.QUARTERLY, Interval.SEMIANNUAL, Interval.YEARLY];

function RuleFields({
  r,
  onChange,
  onRemove,
  tried,
}: {
  r: RuleEdit;
  onChange: (r: RuleEdit) => void;
  onRemove: () => void;
  tried: boolean;
}) {
  const t = useT();
  const set = (p: Partial<RuleEdit>) => onChange({ ...r, ...p });
  const bad = (v: string, required = false) =>
    tried && (required ? !isDecimal(v) : !dec(v)) ? t("wallets.invalid") : undefined;
  return (
    <Card>
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Segmented
            size="sm"
            aria-label={t("wallets.ruleTrigger")}
            value={r.trigger}
            onValueChange={(v) => set({ trigger: v })}
            options={[
              { value: "interval", label: t("wallets.trigger.interval") },
              { value: "threshold", label: t("wallets.trigger.threshold") },
            ]}
          />
          <Button size="sm" variant="ghost" icon="delete" onClick={onRemove}>
            {t("wallets.removeRule")}
          </Button>
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          {r.trigger === "interval" ? (
            <Field label={t("wallets.ruleInterval")}>
              <Select
                aria-label={t("wallets.ruleInterval")}
                options={intervals.map((v) => ({ value: enumKey(Interval, v), label: t(intervalKey(v)) }))}
                value={enumKey(Interval, r.interval)}
                onValueChange={(v) =>
                  set({ interval: intervals.find((x) => enumKey(Interval, x) === v) ?? Interval.MONTHLY })
                }
              />
            </Field>
          ) : (
            <Field
              label={t("wallets.thresholdCredits")}
              description={t("wallets.thresholdCreditsHint")}
              error={bad(r.thresholdCredits, true)}
            >
              <Input
                value={r.thresholdCredits}
                inputMode="decimal"
                mono
                onChange={(e) => set({ thresholdCredits: e.target.value })}
              />
            </Field>
          )}
          <Field label={t("wallets.ruleMethod")}>
            <Select
              aria-label={t("wallets.ruleMethod")}
              options={[
                { value: "fixed", label: t("wallets.method.fixed") },
                { value: "target", label: t("wallets.method.target") },
              ]}
              value={r.method}
              onValueChange={(v) => set({ method: v === "target" ? "target" : "fixed" })}
            />
          </Field>
        </div>
        {r.method === "fixed" ? (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t("wallets.paidCredits")} optional error={bad(r.paidCredits)}>
              <Input
                value={r.paidCredits}
                inputMode="decimal"
                mono
                onChange={(e) => set({ paidCredits: e.target.value })}
              />
            </Field>
            <Field label={t("wallets.grantedCredits")} optional error={bad(r.grantedCredits)}>
              <Input
                value={r.grantedCredits}
                inputMode="decimal"
                mono
                onChange={(e) => set({ grantedCredits: e.target.value })}
              />
            </Field>
          </div>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label={t("wallets.targetBalance")}
              description={t("wallets.targetBalanceHint")}
              error={bad(r.targetOngoingBalance, true)}
            >
              <Input
                value={r.targetOngoingBalance}
                inputMode="decimal"
                mono
                onChange={(e) => set({ targetOngoingBalance: e.target.value })}
              />
            </Field>
            <Switch
              className="self-end pb-2"
              label={t("wallets.grantTarget")}
              checked={r.grantsTargetTopUp}
              onCheckedChange={(c) => set({ grantsTargetTopUp: c })}
            />
          </div>
        )}
        <div className="grid gap-4 sm:grid-cols-3">
          <Field label={t("wallets.ruleStart")} optional>
            <Input type="date" value={r.startedAt} onChange={(e) => set({ startedAt: e.target.value })} />
          </Field>
          <Field label={t("wallets.ruleEnd")} optional>
            <Input
              type="date"
              value={r.expiresAt}
              min={r.startedAt || undefined}
              onChange={(e) => set({ expiresAt: e.target.value })}
            />
          </Field>
          <Field label={t("wallets.transactionName")} optional>
            <Input
              value={r.transactionName}
              maxLength={255}
              onChange={(e) => set({ transactionName: e.target.value })}
            />
          </Field>
        </div>
        <Switch
          label={t("wallets.requiresPayment")}
          description={t("wallets.requiresPaymentHint")}
          checked={r.invoiceRequiresSuccessfulPayment}
          onCheckedChange={(c) => set({ invoiceRequiresSuccessfulPayment: c })}
        />
        {tried && !ruleValid(r) && <p className="text-callout text-danger-fg">{t("wallets.ruleIncomplete")}</p>}
      </div>
    </Card>
  );
}

/** The editor of a wallet's recurring top-up rules. */
export function RulesEditor({
  rules,
  onChange,
  nextKey,
  tried,
}: {
  rules: RuleEdit[];
  onChange: (rules: RuleEdit[]) => void;
  nextKey: () => number;
  tried: boolean;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3">
      {rules.map((r, i) => (
        <RuleFields
          key={r.key}
          r={r}
          tried={tried}
          onChange={(x) => onChange(rules.map((y, j) => (j === i ? x : y)))}
          onRemove={() => onChange(rules.filter((_, j) => j !== i))}
        />
      ))}
      <div>
        <Button size="sm" icon="add" onClick={() => onChange([...rules, newRule(nextKey())])}>
          {t("wallets.addRule")}
        </Button>
      </div>
    </div>
  );
}

/** The payment method choices of top-up invoices. */
export function PaymentMethodSelect({
  value,
  onChange,
}: {
  value: PaymentMethodType;
  onChange: (v: PaymentMethodType) => void;
}) {
  const t = useT();
  return (
    <Select
      aria-label={t("wallets.paymentMethod")}
      options={[
        { value: "unspecified", label: t("subscriptions.paymentMethod.inherit") },
        { value: "provider", label: t("subscriptions.paymentMethod.provider") },
        { value: "manual", label: t("subscriptions.paymentMethod.manual") },
      ]}
      value={enumKey(PaymentMethodType, value)}
      onValueChange={(v) =>
        onChange(
          v === "provider"
            ? PaymentMethodType.PROVIDER
            : v === "manual"
              ? PaymentMethodType.MANUAL
              : PaymentMethodType.UNSPECIFIED,
        )
      }
    />
  );
}
