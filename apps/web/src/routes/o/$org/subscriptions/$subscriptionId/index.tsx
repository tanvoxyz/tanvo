import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import {
  ActivationRuleStatus,
  BillingTime,
  CancellationReason,
  SubscriptionService,
  TerminationCreditNote,
  TerminationInvoice,
} from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { Skeleton } from "@tanvo/ui/skeleton";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumKey } from "~/lib/proto.ts";
import { lastInstant, nextBilling } from "~/lib/subscription.ts";
import { isDecimal } from "../../invoices/-decimal.ts";
import { MoneyOf } from "../../invoices/-lib.tsx";
import { creditNoteKey } from "../-form.tsx";
import { intervalKey } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId/")({
  component: SubscriptionOverview,
});

function HistoricalUsageDialog({
  subscriptionId,
  value,
  currency,
  open,
  onOpenChange,
}: {
  subscriptionId: string;
  value: string;
  currency: string;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [amount, setAmount] = useState(value);
  const update = useMutation(SubscriptionService.method.updateLifetimeUsage);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={t("subscriptions.historicalUsage")}
      description={t("subscriptions.historicalUsageHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            disabled={!isDecimal(amount)}
            loading={update.isPending}
            onClick={async () => {
              await update.mutateAsync({ subscriptionId, externalHistoricalUsageAmount: amount.trim() });
              await queryClient.invalidateQueries();
              toast(t("subscriptions.historicalUsageSaved"), { type: "success" });
              onOpenChange(false);
            }}
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <Field label={t("common.amount")}>
        <Input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" suffix={currency} mono />
      </Field>
    </Dialog>
  );
}

function LifetimeUsage({ subscriptionId, canEdit }: { subscriptionId: string; canEdit: boolean }) {
  const t = useT();
  const f = useFormat();
  const q = useQuery(SubscriptionService.method.getLifetimeUsage, { subscriptionId });
  const [editing, setEditing] = useState(false);
  const u = q.data?.lifetimeUsage;
  if (q.isPending) return <Skeleton className="h-32 w-full" />;
  if (!u) return null;
  const currency = u.currentUsageAmount?.currency ?? u.invoicedUsageAmount?.currency ?? "";
  return (
    <Section
      title={t("subscriptions.lifetimeUsage")}
      description={
        u.refreshedAt ? t("subscriptions.refreshedAt", { date: f.dateTime(dateOf(u.refreshedAt)!) }) : undefined
      }
      actions={
        canEdit && (
          <Button size="sm" icon="edit" onClick={() => setEditing(true)}>
            {t("subscriptions.editHistoricalUsage")}
          </Button>
        )
      }
    >
      <Card>
        <DescriptionList
          columns={3}
          items={[
            { label: t("subscriptions.invoicedUsage"), value: <MoneyOf m={u.invoicedUsageAmount} /> },
            { label: t("subscriptions.currentUsage"), value: <MoneyOf m={u.currentUsageAmount} /> },
            { label: t("subscriptions.historicalUsage"), value: <MoneyOf m={u.externalHistoricalUsageAmount} /> },
          ]}
        />
        {u.usageThresholds.length > 0 && (
          <ul className="mt-4 flex flex-col gap-2 border-border border-t pt-4 text-callout">
            {u.usageThresholds.map((th) => (
              <li key={`${th.amount}-${th.recurring}`} className="flex flex-wrap items-center justify-between gap-2">
                <span className="flex items-center gap-2">
                  {f.money(th.amount, currency)}
                  {th.recurring && <Badge>{t("subscriptions.recurring")}</Badge>}
                </span>
                <span className="text-fg-muted">
                  {th.reachedAt
                    ? t("subscriptions.thresholdReached", { date: f.date(dateOf(th.reachedAt)!) })
                    : t("subscriptions.thresholdRemaining", { amount: f.money(th.remainingAmount, currency) })}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Card>
      {editing && (
        <HistoricalUsageDialog
          subscriptionId={subscriptionId}
          value={u.externalHistoricalUsageAmount?.amount ?? "0"}
          currency={currency}
          open
          onOpenChange={setEditing}
        />
      )}
    </Section>
  );
}

function SubscriptionOverview() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  const plan = useQuery(PlanService.method.getPlan, { planId: s.planId }, { enabled: !!s.planId }).data?.plan;
  const downgrade = useQuery(
    PlanService.method.getPlan,
    { planId: s.downgradePlanId },
    { enabled: !!s.downgradePlanId },
  ).data?.plan;
  const ts = (v: Parameters<typeof dateOf>[0], time = false) =>
    v ? <DateTime value={dateOf(v)} time={time} /> : undefined;
  const planLink = (id: string, label: string) => (
    <Link to="/o/$org/plans/$planId" params={{ org: org.id, planId: id }} className="text-accent-fg hover:underline">
      {label}
    </Link>
  );
  const subLink = (id: string) => (
    <Link
      to="/o/$org/subscriptions/$subscriptionId"
      params={{ org: org.id, subscriptionId: id }}
      className="text-accent-fg hover:underline"
    >
      {t("subscriptions.viewSubscription")}
    </Link>
  );
  const periodStart = dateOf(s.currentPeriodStartedAt);
  const periodEnd = dateOf(s.currentPeriodEndedAt);

  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section title={t("subscriptions.planSection")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                {
                  label: t("subscriptions.plan"),
                  value: plan ? (
                    <span className="flex flex-wrap items-center gap-1.5">
                      {planLink(s.parentPlanId || plan.id, plan.name)}
                      {s.parentPlanId && <Badge tone="accent">{t("subscriptions.overridden")}</Badge>}
                    </span>
                  ) : undefined,
                },
                {
                  label: t("subscriptions.price"),
                  value: plan?.amount ? (
                    <span>
                      <MoneyOf m={plan.amount} /> / {t(intervalKey(plan.interval))}
                    </span>
                  ) : undefined,
                },
                {
                  label: t("subscriptions.billingTime"),
                  value: t(
                    s.billingTime === BillingTime.ANNIVERSARY
                      ? "subscriptions.billingTime.anniversary"
                      : "subscriptions.billingTime.calendar",
                  ),
                },
                {
                  label: t("subscriptions.currentPeriod"),
                  value:
                    periodStart && periodEnd ? `${f.date(periodStart)} – ${f.date(lastInstant(periodEnd))}` : undefined,
                },
                { label: t("subscriptions.nextBilling"), value: nextBilling(s) && <DateTime value={nextBilling(s)} /> },
                !!downgrade && {
                  label: t("subscriptions.downgradeTo"),
                  value: planLink(downgrade.id, downgrade.name),
                },
                !!s.previousSubscriptionId && {
                  label: t("subscriptions.previousSubscription"),
                  value: subLink(s.previousSubscriptionId),
                },
                !!s.nextSubscriptionId && {
                  label: t("subscriptions.nextSubscription"),
                  value: subLink(s.nextSubscriptionId),
                },
              ]}
            />
          </Card>
        </Section>
        {s.activationRules.length > 0 && (
          <Section title={t("subscriptions.activationRules")}>
            <Card>
              <DescriptionList
                items={s.activationRules.map((r) => ({
                  label: t("subscriptions.activationPayment"),
                  value: (
                    <span className="flex flex-wrap items-center gap-2">
                      <Badge
                        tone={
                          r.status === ActivationRuleStatus.SATISFIED
                            ? "success"
                            : r.status === ActivationRuleStatus.PENDING
                              ? "warning"
                              : "neutral"
                        }
                      >
                        {t(`subscriptions.activation.${enumKey(ActivationRuleStatus, r.status)}` as MessageKey)}
                      </Badge>
                      {r.expiresAt && (
                        <span className="text-fg-muted">
                          {t("subscriptions.expiresOn", { date: f.dateTime(dateOf(r.expiresAt)!) })}
                        </span>
                      )}
                    </span>
                  ),
                }))}
              />
            </Card>
          </Section>
        )}
        {org.can("subscriptions:read") && (
          <LifetimeUsage subscriptionId={subscriptionId} canEdit={org.can("subscriptions:update")} />
        )}
      </div>
      <div className="flex flex-col gap-6">
        <Section title={t("subscriptions.dates")}>
          <Card>
            <DescriptionList
              items={[
                { label: t("subscriptions.startDate"), value: ts(s.subscriptionAt) },
                { label: t("subscriptions.startedAt"), value: ts(s.startedAt, true) },
                { label: t("subscriptions.trialEnded"), value: ts(s.trialEndedAt) },
                { label: t("subscriptions.endDate"), value: ts(s.endingAt) },
                { label: t("subscriptions.terminatedAt"), value: ts(s.terminatedAt, true) },
                {
                  label: t("subscriptions.canceledAt"),
                  value: s.canceledAt ? (
                    <span>
                      <DateTime value={dateOf(s.canceledAt)} time />
                      {s.cancellationReason !== CancellationReason.UNSPECIFIED && (
                        <span className="text-fg-muted">
                          {" · "}
                          {t(
                            `subscriptions.cancellation.${enumKey(CancellationReason, s.cancellationReason)}` as MessageKey,
                          )}
                        </span>
                      )}
                    </span>
                  ) : undefined,
                },
                { label: t("common.createdAt"), value: ts(s.createdAt, true) },
              ]}
            />
          </Card>
        </Section>
        <Section title={t("subscriptions.invoicing")}>
          <Card>
            <DescriptionList
              items={[
                { label: t("subscriptions.purchaseOrder"), value: s.purchaseOrderNumber || undefined },
                {
                  label: t("subscriptions.paymentMethod"),
                  value: t(
                    s.paymentMethodType === PaymentMethodType.PROVIDER
                      ? "subscriptions.paymentMethod.provider"
                      : s.paymentMethodType === PaymentMethodType.MANUAL
                        ? "subscriptions.paymentMethod.manual"
                        : "subscriptions.paymentMethod.inherit",
                  ),
                },
                {
                  label: t("subscriptions.onTerminationCreditNote"),
                  value:
                    s.onTerminationCreditNote === TerminationCreditNote.UNSPECIFIED
                      ? t("common.default")
                      : t(creditNoteKey(s.onTerminationCreditNote)),
                },
                {
                  label: t("subscriptions.terminationInvoice"),
                  value: t(s.onTerminationInvoice === TerminationInvoice.SKIP ? "common.no" : "common.yes"),
                },
                {
                  label: t("subscriptions.consolidateInvoice"),
                  value: t(s.consolidateInvoice ? "common.yes" : "common.no"),
                },
                {
                  label: t("subscriptions.progressiveBilling"),
                  value: t(s.progressiveBillingDisabled ? "common.no" : "common.yes"),
                },
              ]}
            />
          </Card>
        </Section>
      </div>
    </div>
  );
}
