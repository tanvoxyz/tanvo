import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import type { Plan } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { type Customer, CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import {
  SubscriptionService,
  TerminationCreditNote,
  TerminationInvoice,
} from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { customerName } from "../customers/-lib.ts";
import { CustomerPicker } from "../invoices/-pickers.tsx";
import {
  billingTimeOf,
  DatesFields,
  endOfDay,
  InvoicingFields,
  newExternalId,
  noOverrides,
  type Overrides,
  OverridesFields,
  overridesOf,
  overridesValid,
  PlanPicker,
  type Settings,
  startOfDay,
  usePlan,
} from "./-form.tsx";

type NewSubscriptionSearch = { customerId?: string };

export const Route = createFileRoute("/o/$org/subscriptions/new")({
  validateSearch: (s: Record<string, unknown>): NewSubscriptionSearch => ({
    customerId: typeof s.customerId === "string" && s.customerId ? s.customerId : undefined,
  }),
  component: NewSubscription,
});

const today = () => new Date().toISOString().slice(0, 10);

function NewSubscription() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { customerId } = Route.useSearch();
  const preset = useQuery(
    CustomerService.method.getCustomer,
    { customerId: customerId ?? "" },
    { enabled: !!customerId },
  ).data?.customer;
  const [customer, setCustomer] = useState<Customer>();
  useEffect(() => {
    if (preset) setCustomer(preset);
  }, [preset]);
  const [picked, setPicked] = useState<Plan>();
  const plan = usePlan(picked?.id);
  const [externalId, setExternalId] = useState(newExternalId);
  const [settings, setSettings] = useState<Settings>(() => ({
    name: "",
    billingTime: "calendar",
    subscriptionAt: today(),
    endingAt: "",
    purchaseOrderNumber: "",
    progressiveBillingDisabled: false,
    consolidateInvoice: true,
    onTerminationCreditNote: TerminationCreditNote.UNSPECIFIED,
    onTerminationInvoice: TerminationInvoice.GENERATE,
    paymentMethodType: PaymentMethodType.UNSPECIFIED,
  }));
  const [overrides, setOverrides] = useState<Overrides>(noOverrides);
  useEffect(() => {
    if (picked) setOverrides(noOverrides());
  }, [picked]);
  const [tried, setTried] = useState(false);
  const create = useMutation(SubscriptionService.method.createSubscription);
  const patch = (p: Partial<Settings>) => setSettings((s) => ({ ...s, ...p }));
  const valid =
    !!customer &&
    !!picked &&
    !!externalId.trim() &&
    !!settings.subscriptionAt &&
    (!settings.endingAt || settings.endingAt >= settings.subscriptionAt) &&
    overridesValid(overrides);

  const back = () =>
    customerId
      ? navigate({ to: "/o/$org/customers/$customerId/subscriptions", params: { org: org.id, customerId } })
      : navigate({ to: "/o/$org/subscriptions", params: { org: org.id } });
  const submit = async () => {
    setTried(true);
    if (!valid || !customer || !picked) return;
    const res = await create.mutateAsync({
      subscription: {
        customerId: customer.id,
        planId: picked.id,
        externalId: externalId.trim(),
        name: settings.name.trim() || undefined,
        billingTime: billingTimeOf(settings.billingTime),
        subscriptionAt: startOfDay(settings.subscriptionAt),
        endingAt: endOfDay(settings.endingAt),
        purchaseOrderNumber: settings.purchaseOrderNumber.trim() || undefined,
        progressiveBillingDisabled: settings.progressiveBillingDisabled,
        consolidateInvoice: settings.consolidateInvoice,
        onTerminationCreditNote: settings.onTerminationCreditNote || undefined,
        onTerminationInvoice: settings.onTerminationInvoice,
        paymentMethodType: settings.paymentMethodType || undefined,
        planOverrides: overridesOf(plan, overrides),
      },
    });
    await queryClient.invalidateQueries();
    toast(t("subscriptions.created"), { type: "success" });
    await navigate({
      to: "/o/$org/subscriptions/$subscriptionId",
      params: { org: org.id, subscriptionId: res.subscription?.id ?? "" },
    });
  };

  return (
    <FormPage
      title={t("subscriptions.new")}
      description={t("subscriptions.newHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            customer && customerId ? (
              <Link key="c" to="/o/$org/customers/$customerId" params={{ org: org.id, customerId }}>
                {customerName(customer)}
              </Link>
            ) : (
              <Link key="list" to="/o/$org/subscriptions" params={{ org: org.id }}>
                {t("subscriptions.title")}
              </Link>
            ),
            t("subscriptions.new"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" loading={create.isPending} disabled={tried && !valid}>
            {t("subscriptions.create")}
          </Button>
        </>
      }
    >
      <FormSection title={t("subscriptions.planSection")} description={t("subscriptions.planSectionHint")}>
        <Field label={t("subscriptions.customer")} error={tried && !customer ? t("common.required") : undefined}>
          {customerId ? (
            <Input value={customer ? customerName(customer) : ""} readOnly disabled />
          ) : (
            <CustomerPicker value={customer} onChange={setCustomer} />
          )}
        </Field>
        <Field
          label={t("subscriptions.plan")}
          description={
            customer?.currency ? t("subscriptions.planCurrency", { currency: customer.currency }) : undefined
          }
          error={tried && !picked ? t("common.required") : undefined}
        >
          <PlanPicker value={picked} onChange={setPicked} currency={customer?.currency || undefined} />
        </Field>
        <FieldRow>
          <Field label={t("subscriptions.name")} optional description={t("subscriptions.nameHint")}>
            <Input value={settings.name} onChange={(e) => patch({ name: e.target.value })} maxLength={255} />
          </Field>
          <Field
            label={t("subscriptions.externalId")}
            description={t("subscriptions.externalIdHint")}
            error={tried && !externalId.trim() ? t("common.required") : undefined}
          >
            <Input value={externalId} onChange={(e) => setExternalId(e.target.value)} maxLength={255} mono />
          </Field>
        </FieldRow>
      </FormSection>
      <DatesFields value={settings} onChange={patch} creating startLocked={false} />
      {plan && <OverridesFields plan={plan} value={overrides} onChange={setOverrides} />}
      <InvoicingFields value={settings} onChange={patch} />
    </FormPage>
  );
}
