import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import type { Plan } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useState } from "react";
import { FormPage, FormSection } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import {
  noOverrides,
  type Overrides,
  OverridesFields,
  overridesOf,
  overridesValid,
  PlanPicker,
  usePlan,
} from "./-form.tsx";
import { subscriptionName } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId_/change-plan")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, SubscriptionService.method.getSubscription, {
      subscriptionId: params.subscriptionId,
    }),
  component: ChangePlan,
});

function ChangePlan() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  const current = usePlan(s.planId);
  const [picked, setPicked] = useState<Plan>();
  const plan = usePlan(picked?.id);
  const [name, setName] = useState(s.name);
  const [overrides, setOverrides] = useState<Overrides>(noOverrides);
  useEffect(() => {
    if (picked) setOverrides(noOverrides());
  }, [picked]);
  const [tried, setTried] = useState(false);
  const change = useMutation(SubscriptionService.method.changeSubscriptionPlan);
  const valid = !!picked && overridesValid(overrides);
  const back = () => navigate({ to: "/o/$org/subscriptions/$subscriptionId", params: { org: org.id, subscriptionId } });
  const currentAmount = Number(current?.amount?.amount ?? 0);
  const nextAmount = picked ? Number(picked.amount?.amount ?? 0) : undefined;
  const downgrade = nextAmount !== undefined && nextAmount < currentAmount;

  const submit = async () => {
    setTried(true);
    if (!valid || !picked) return;
    const res = await change.mutateAsync({
      subscriptionId,
      planId: picked.id,
      name: name.trim() || undefined,
      planOverrides: overridesOf(plan, overrides),
    });
    await queryClient.invalidateQueries();
    toast(t("subscriptions.planChanged"), { type: "success" });
    await navigate({
      to: "/o/$org/subscriptions/$subscriptionId",
      params: { org: org.id, subscriptionId: res.subscription?.id || subscriptionId },
    });
  };

  return (
    <FormPage
      title={t("subscriptions.changePlan")}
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
            t("subscriptions.changePlan"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" loading={change.isPending} disabled={tried && !valid}>
            {t("subscriptions.changePlan")}
          </Button>
        </>
      }
    >
      <FormSection title={t("subscriptions.planSection")} description={t("subscriptions.changePlanHint")}>
        <Field label={t("subscriptions.currentPlan")}>
          <Input
            value={
              current
                ? `${current.name}${current.amount ? ` · ${f.money(current.amount.amount, current.amount.currency)}` : ""}`
                : ""
            }
            readOnly
            disabled
          />
        </Field>
        <Field
          label={t("subscriptions.newPlan")}
          description={
            current?.amount ? t("subscriptions.planCurrency", { currency: current.amount.currency }) : undefined
          }
          error={tried && !picked ? t("common.required") : undefined}
        >
          <PlanPicker
            value={picked}
            onChange={setPicked}
            currency={current?.amount?.currency || undefined}
            exclude={s.parentPlanId || s.planId}
          />
        </Field>
        {picked && (
          <Callout tone="info" title={t(downgrade ? "subscriptions.downgrade" : "subscriptions.upgrade")}>
            {t(downgrade ? "subscriptions.downgradeHint" : "subscriptions.upgradeHint")}
          </Callout>
        )}
        <Field label={t("subscriptions.name")} optional description={t("subscriptions.nameHint")}>
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={255} />
        </Field>
      </FormSection>
      {plan && <OverridesFields plan={plan} value={overrides} onChange={setOverrides} />}
    </FormPage>
  );
}
