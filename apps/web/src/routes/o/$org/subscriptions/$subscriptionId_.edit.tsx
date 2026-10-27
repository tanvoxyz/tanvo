import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { SubscriptionService, SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { Switch } from "@tanvo/ui/checkbox";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useRef, useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { maskOf } from "~/lib/proto.ts";
import { isDecimal } from "../invoices/-decimal.ts";
import {
  DatesFields,
  dayString,
  endOfDay,
  InvoicingFields,
  noOverrides,
  type Overrides,
  OverridesFields,
  overridesOf,
  overridesValid,
  type Settings,
  startOfDay,
  usePlan,
} from "./-form.tsx";
import { subscriptionName } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, SubscriptionService.method.getSubscription, {
      subscriptionId: params.subscriptionId,
    }),
  component: EditSubscription,
});

type Threshold = { key: number; amount: string; name: string; recurring: boolean };

function EditSubscription() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  const plan = usePlan(s.planId);
  const pending = s.status === SubscriptionStatus.PENDING || s.status === SubscriptionStatus.INCOMPLETE;
  const [settings, setSettings] = useState<Settings>(() => ({
    name: s.name,
    billingTime: "calendar",
    subscriptionAt: dayString(s.subscriptionAt),
    endingAt: dayString(s.endingAt),
    purchaseOrderNumber: s.purchaseOrderNumber,
    progressiveBillingDisabled: s.progressiveBillingDisabled,
    consolidateInvoice: s.consolidateInvoice,
    onTerminationCreditNote: s.onTerminationCreditNote,
    onTerminationInvoice: s.onTerminationInvoice,
    paymentMethodType: s.paymentMethodType,
  }));
  const [overrides, setOverrides] = useState<Overrides>(noOverrides);
  const nextKey = useRef(0);
  const [thresholds, setThresholds] = useState<Threshold[]>(() =>
    s.usageThresholds.map((th) => ({
      key: nextKey.current++,
      amount: th.amount,
      name: th.thresholdDisplayName,
      recurring: th.recurring,
    })),
  );
  const [thresholdsChanged, setThresholdsChanged] = useState(false);
  const [tried, setTried] = useState(false);
  const update = useMutation(SubscriptionService.method.updateSubscription);
  const patch = (p: Partial<Settings>) => setSettings((v) => ({ ...v, ...p }));
  const setTh = (next: Threshold[]) => {
    setThresholds(next);
    setThresholdsChanged(true);
  };
  const thresholdsValid =
    thresholds.every((th) => isDecimal(th.amount) && Number(th.amount) > 0) &&
    thresholds.filter((th) => th.recurring).length <= 1;
  const valid =
    !!settings.subscriptionAt &&
    (!settings.endingAt || settings.endingAt >= settings.subscriptionAt) &&
    overridesValid(overrides) &&
    thresholdsValid;
  const back = () => navigate({ to: "/o/$org/subscriptions/$subscriptionId", params: { org: org.id, subscriptionId } });

  const submit = async () => {
    setTried(true);
    if (!valid) return;
    const planOverrides = overridesOf(plan, overrides);
    const paths = [
      "name",
      "ending_at",
      "purchase_order_number",
      "progressive_billing_disabled",
      "consolidate_invoice",
      "on_termination_credit_note",
      "on_termination_invoice",
      "payment_method_type",
      ...(pending ? ["subscription_at"] : []),
      ...(planOverrides ? ["plan_overrides"] : []),
      ...(thresholdsChanged ? ["usage_thresholds"] : []),
    ];
    await update.mutateAsync({
      subscription: {
        id: s.id,
        name: settings.name.trim() || undefined,
        subscriptionAt: pending ? startOfDay(settings.subscriptionAt) : undefined,
        endingAt: endOfDay(settings.endingAt),
        purchaseOrderNumber: settings.purchaseOrderNumber.trim() || undefined,
        progressiveBillingDisabled: settings.progressiveBillingDisabled,
        consolidateInvoice: settings.consolidateInvoice,
        onTerminationCreditNote: settings.onTerminationCreditNote || undefined,
        onTerminationInvoice: settings.onTerminationInvoice || undefined,
        paymentMethodType: settings.paymentMethodType || undefined,
        planOverrides,
        usageThresholds: thresholds.map((th) => ({
          amount: th.amount.trim(),
          recurring: th.recurring,
          thresholdDisplayName: th.name.trim() || undefined,
        })),
      },
      updateMask: maskOf(paths),
    });
    await queryClient.invalidateQueries();
    toast(t("subscriptions.saved"), { type: "success" });
    await back();
  };

  return (
    <FormPage
      title={t("subscriptions.edit")}
      description={subscriptionName(s)}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/subscriptions" params={{ org: org.id }}>
              {t("subscriptions.title")}
            </Link>,
            <Link key="s" to="/o/$org/subscriptions/$subscriptionId" params={{ org: org.id, subscriptionId }}>
              {subscriptionName(s)}
            </Link>,
            t("common.edit"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" loading={update.isPending} disabled={tried && !valid}>
            {t("common.save")}
          </Button>
        </>
      }
    >
      <FormSection title={t("subscriptions.planSection")}>
        <FieldRow>
          <Field label={t("subscriptions.name")} optional description={t("subscriptions.nameHint")}>
            <Input value={settings.name} onChange={(e) => patch({ name: e.target.value })} maxLength={255} />
          </Field>
          <Field label={t("subscriptions.externalId")} description={t("subscriptions.externalIdLocked")}>
            <Input value={s.externalId} readOnly disabled mono />
          </Field>
        </FieldRow>
      </FormSection>
      <DatesFields value={settings} onChange={patch} creating={false} startLocked={!pending} />
      {plan && <OverridesFields plan={plan} value={overrides} onChange={setOverrides} />}
      <FormSection title={t("subscriptions.thresholds")} description={t("subscriptions.thresholdsHint")}>
        {thresholds.map((th, i) => (
          <div key={th.key} className="flex flex-wrap items-end gap-3">
            <Field
              label={t("common.amount")}
              className="w-40"
              error={tried && !(isDecimal(th.amount) && Number(th.amount) > 0) ? t("subscriptions.invalid") : undefined}
            >
              <Input
                value={th.amount}
                inputMode="decimal"
                mono
                suffix={plan?.amount?.currency}
                onChange={(e) => setTh(thresholds.map((x, j) => (j === i ? { ...x, amount: e.target.value } : x)))}
              />
            </Field>
            <Field label={t("subscriptions.thresholdName")} optional className="min-w-48 flex-1">
              <Input
                value={th.name}
                maxLength={255}
                onChange={(e) => setTh(thresholds.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)))}
              />
            </Field>
            <Switch
              className="pb-2"
              label={t("subscriptions.recurring")}
              checked={th.recurring}
              onCheckedChange={(c) => setTh(thresholds.map((x, j) => (j === i ? { ...x, recurring: c } : x)))}
            />
            <Button
              icon="delete"
              variant="ghost"
              aria-label={t("common.remove")}
              onClick={() => setTh(thresholds.filter((_, j) => j !== i))}
            />
          </div>
        ))}
        {tried && thresholds.filter((th) => th.recurring).length > 1 && (
          <p className="text-callout text-danger-fg">{t("subscriptions.oneRecurring")}</p>
        )}
        <div>
          <Button
            size="sm"
            icon="add"
            onClick={() => setTh([...thresholds, { key: nextKey.current++, amount: "", name: "", recurring: false }])}
          >
            {t("subscriptions.addThreshold")}
          </Button>
        </div>
      </FormSection>
      <InvoicingFields value={settings} onChange={patch} />
    </FormPage>
  );
}
