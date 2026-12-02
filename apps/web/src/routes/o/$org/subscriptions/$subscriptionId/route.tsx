import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet } from "@tanstack/react-router";
import { UsageAttributionService } from "@tanvo/proto/tanvo/attribution/v1/attribution_pb";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { InTimeZone, useT } from "@tanvo/ui/i18n";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { CustomerName } from "../../invoices/-lib.tsx";
import { subscriptionState, useSubscriptionActions } from "../-actions.tsx";
import { SubscriptionStatusBadge, subscriptionName } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId")({
  // The customer too, whose time zone the subscription's dates are in.
  loader: async ({ context, params }) => {
    const { subscription } = await ensure(context.queryClient, params.org, SubscriptionService.method.getSubscription, {
      subscriptionId: params.subscriptionId,
    });
    await ensure(context.queryClient, params.org, CustomerService.method.getCustomer, {
      customerId: subscription?.customerId ?? "",
    });
  },
  component: SubscriptionLayout,
});

function SubscriptionLayout() {
  const t = useT();
  const org = useOrg();
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  const customer = useSuspenseQuery(CustomerService.method.getCustomer, { customerId: s.customerId }).data.customer;
  const params = { org: org.id, subscriptionId };
  const { active, live } = subscriptionState(s);
  const canUpdate = org.can("subscriptions:update");
  // The attribution tab shows once the organization has attribution types.
  const attributionTypes = useQuery(
    UsageAttributionService.method.listUsageAttributionTypes,
    { pageSize: 1 },
    { enabled: org.can("usage_attribution_types:read") },
  );
  const hasAttribution = (attributionTypes.data?.usageAttributionTypes.length ?? 0) > 0;

  const { items, dialogs } = useSubscriptionActions(s);
  const name = subscriptionName(s);
  return (
    <InTimeZone timeZone={customer?.applicableTimezone}>
      <Main>
        <PageHeader
          breadcrumbs={
            <Breadcrumbs
              items={[
                <Link key="list" to="/o/$org/subscriptions" params={{ org: org.id }}>
                  {t("subscriptions.title")}
                </Link>,
                name,
              ]}
            />
          }
          title={name}
          badges={<SubscriptionStatusBadge s={s} />}
          description={
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <Link
                to="/o/$org/customers/$customerId"
                params={{ org: org.id, customerId: s.customerId }}
                className="text-accent-fg hover:underline"
              >
                <CustomerName id={s.customerId} />
              </Link>
              <CopyValue value={s.externalId} />
            </span>
          }
          actions={
            <>
              {canUpdate && live && (
                <ButtonLink to="/o/$org/subscriptions/$subscriptionId/edit" params={params} icon="edit">
                  {t("common.edit")}
                </ButtonLink>
              )}
              {canUpdate && active && (
                <ButtonLink to="/o/$org/subscriptions/$subscriptionId/change-plan" params={params} icon="plans">
                  {t("subscriptions.changePlan")}
                </ButtonLink>
              )}
              <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
            </>
          }
        />
        <LinkTabs
          tabs={[
            { to: "/o/$org/subscriptions/$subscriptionId", params, label: t("common.overview"), exact: true },
            {
              to: "/o/$org/subscriptions/$subscriptionId/usage",
              params,
              label: t("subscriptions.tabUsage"),
              hidden: !live || !org.can("customers:read"),
            },
            {
              to: "/o/$org/subscriptions/$subscriptionId/attribution",
              params,
              label: t("subscriptions.tabAttribution"),
              hidden: !hasAttribution || !org.can("attributed_usage:read"),
            },
            {
              to: "/o/$org/subscriptions/$subscriptionId/invoices",
              params,
              label: t("subscriptions.tabInvoices"),
              hidden: !org.can("invoices:read"),
            },
            { to: "/o/$org/subscriptions/$subscriptionId/alerts", params, label: t("subscriptions.tabAlerts") },
            {
              to: "/o/$org/subscriptions/$subscriptionId/entitlements",
              params,
              label: t("subscriptions.tabEntitlements"),
              hidden: !org.can("features:read"),
            },
          ]}
        />
        <Outlet />
        {dialogs}
      </Main>
    </InTimeZone>
  );
}
