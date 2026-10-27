import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { type Customer, CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { OrderType, QuoteService } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useState } from "react";
import { FormPage, FormSection } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { enumValues } from "~/lib/proto.ts";
import { customerName } from "../customers/-lib.ts";
import { CustomerPicker } from "../invoices/-pickers.tsx";
import { MultiPicker } from "../plans/-kit.tsx";
import { subscriptionName } from "../subscriptions/-lib.tsx";
import { orderTypeHintKey, orderTypeKey, useMembers } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/new")({
  validateSearch: (s: Record<string, unknown>): { customerId?: string } => ({
    customerId: typeof s.customerId === "string" && s.customerId ? s.customerId : undefined,
  }),
  component: NewQuote,
});

function NewQuote() {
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
  const [orderType, setOrderType] = useState(OrderType.SUBSCRIPTION_CREATION);
  const [subscriptionId, setSubscriptionId] = useState("");
  const [owners, setOwners] = useState<string[]>([]);
  const [tried, setTried] = useState(false);
  const members = useMembers();
  const amending = orderType === OrderType.SUBSCRIPTION_AMENDMENT;
  const subs = useQuery(
    SubscriptionService.method.listSubscriptions,
    { customerId: customer?.id ?? "", filter: 'status = "active"', pageSize: 100 },
    { enabled: amending && !!customer },
  );
  useEffect(() => {
    if (!amending || !customer) setSubscriptionId("");
  }, [amending, customer]);
  const create = useMutation(QuoteService.method.createQuote);
  const valid = !!customer && (!amending || !!subscriptionId);

  const back = () =>
    customerId
      ? navigate({ to: "/o/$org/customers/$customerId/quotes", params: { org: org.id, customerId } })
      : navigate({ to: "/o/$org/quotes", params: { org: org.id } });
  const submit = async () => {
    setTried(true);
    if (!valid || !customer) return;
    const res = await create.mutateAsync({
      quote: {
        customerId: customer.id,
        orderType,
        subscriptionId: amending ? subscriptionId : undefined,
        ownerIds: owners,
      },
    });
    await queryClient.invalidateQueries();
    toast(t("quotes.created"), { type: "success" });
    const quote = res.quote;
    if (!quote) return;
    const version = quote.currentVersion;
    if (version && org.can("quotes:update"))
      await navigate({
        to: "/o/$org/quotes/$quoteId/versions/$versionId/edit",
        params: { org: org.id, quoteId: quote.id, versionId: version.id },
      });
    else await navigate({ to: "/o/$org/quotes/$quoteId", params: { org: org.id, quoteId: quote.id } });
  };

  const subscriptionOptions = (subs.data?.subscriptions ?? []).map((s) => ({
    value: s.id,
    label: subscriptionName(s),
    hint: s.externalId,
  }));

  return (
    <FormPage
      title={t("quotes.new")}
      description={t("quotes.newHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            preset && customerId ? (
              <Link key="c" to="/o/$org/customers/$customerId" params={{ org: org.id, customerId }}>
                {customerName(preset)}
              </Link>
            ) : (
              <Link key="list" to="/o/$org/quotes" params={{ org: org.id }}>
                {t("quotes.title")}
              </Link>
            ),
            t("quotes.new"),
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
            {t("quotes.create")}
          </Button>
        </>
      }
    >
      <FormSection title={t("quotes.customerSection")} description={t("quotes.customerSectionHint")}>
        <Field label={t("quotes.customer")} error={tried && !customer ? t("common.required") : undefined}>
          {customerId ? (
            <Input value={customer ? customerName(customer) : ""} readOnly disabled />
          ) : (
            <CustomerPicker value={customer} onChange={setCustomer} />
          )}
        </Field>
      </FormSection>
      <FormSection title={t("quotes.orderType")} description={t("quotes.orderTypeSectionHint")}>
        <RadioGroup
          cards
          aria-label={t("quotes.orderType")}
          value={String(orderType)}
          onValueChange={(v) => setOrderType(Number(v) as OrderType)}
          options={enumValues(OrderType).map((v) => ({
            value: String(v),
            label: t(orderTypeKey(v)),
            description: t(orderTypeHintKey(v)),
          }))}
        />
        {amending && (
          <Field
            label={t("quotes.subscription")}
            description={
              customer && subs.isSuccess && subscriptionOptions.length === 0
                ? t("quotes.noActiveSubscription")
                : t("quotes.subscriptionHint")
            }
            error={tried && !subscriptionId ? t("common.required") : undefined}
          >
            <Select
              aria-label={t("quotes.subscription")}
              options={subscriptionOptions}
              value={subscriptionId || null}
              onValueChange={setSubscriptionId}
              placeholder={customer ? t("common.select") : t("quotes.pickCustomerFirst")}
              disabled={!customer}
            />
          </Field>
        )}
      </FormSection>
      {members.allowed && (
        <FormSection title={t("quotes.owners")} description={t("quotes.ownersHint")}>
          <Field label={t("quotes.owners")} optional>
            <MultiPicker
              aria-label={t("quotes.owners")}
              items={members.items}
              value={owners}
              onChange={setOwners}
              loading={members.loading}
              placeholder={t("quotes.addOwner")}
            />
          </Field>
        </FormSection>
      )}
    </FormPage>
  );
}
