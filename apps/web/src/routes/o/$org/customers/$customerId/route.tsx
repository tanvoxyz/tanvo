import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { AccountType, CustomerService, CustomerType } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { InTimeZone, useFormat, useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { customerName } from "../-lib.ts";

export const Route = createFileRoute("/o/$org/customers/$customerId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, CustomerService.method.getCustomer, { customerId: params.customerId }),
  component: CustomerLayout,
});

function CustomerLayout() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const { customerId } = Route.useParams();
  const { data } = useSuspenseQuery(CustomerService.method.getCustomer, { customerId });
  const c = data.customer!;
  const name = customerName(c);
  const [deleting, setDeleting] = useState(false);
  const portal = useMutation(CustomerService.method.generatePortalUrl);
  const checkout = useMutation(CustomerService.method.generateCheckoutUrl);
  const del = useMutation(CustomerService.method.deleteCustomer);

  const copy = async (url: string, message: string) => {
    await navigator.clipboard.writeText(url);
    toast(message, { type: "success" });
  };
  const params = { org: org.id, customerId };
  const hasPayment = c.connections.some((x) => x.provider && x.isDefault);
  const items: MenuEntry[] = [
    ...(org.can("customers:update")
      ? [
          {
            label: t("customers.portalLink"),
            icon: "link" as const,
            onClick: async () =>
              copy((await portal.mutateAsync({ customerId })).portalUrl, t("customers.portalLinkCopied")),
          },
        ]
      : []),
    ...(hasPayment
      ? [
          {
            label: t("customers.checkoutLink"),
            icon: "payments" as const,
            onClick: async () =>
              copy((await checkout.mutateAsync({ customerId })).checkoutUrl, t("customers.checkoutLinkCopied")),
          },
        ]
      : []),
    ...(org.can("customers:delete")
      ? ([
          "separator",
          { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(true) },
        ] as MenuEntry[])
      : []),
  ];

  return (
    <InTimeZone timeZone={c.applicableTimezone}>
      <Main>
        <PageHeader
          breadcrumbs={
            <Breadcrumbs
              items={[
                <Link key="list" to="/o/$org/customers" params={{ org: org.id }}>
                  {t("customers.title")}
                </Link>,
                name,
              ]}
            />
          }
          avatar={
            <Avatar
              name={name}
              src={c.logoUrl || undefined}
              size={44}
              square={c.customerType !== CustomerType.INDIVIDUAL}
            />
          }
          title={name}
          badges={c.accountType === AccountType.PARTNER && <Badge tone="violet">{t("customers.partner")}</Badge>}
          description={
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <CopyValue value={c.externalId} />
              {c.createdAt && <span>{t("customers.since", { date: f.date(dateOf(c.createdAt)!) })}</span>}
            </span>
          }
          actions={
            <>
              {org.can("customers:update") && (
                <ButtonLink to="/o/$org/customers/$customerId/edit" params={params} icon="edit">
                  {t("common.edit")}
                </ButtonLink>
              )}
              <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
            </>
          }
        />
        <LinkTabs
          tabs={[
            { to: "/o/$org/customers/$customerId", params, label: t("common.overview"), exact: true },
            {
              to: "/o/$org/customers/$customerId/subscriptions",
              params,
              label: t("customers.tabSubscriptions"),
              hidden: !org.can("subscriptions:read"),
            },
            {
              to: "/o/$org/customers/$customerId/contracts",
              params,
              label: t("customers.tabContracts"),
              hidden: !org.can("contracts:read"),
            },
            {
              to: "/o/$org/customers/$customerId/quotes",
              params,
              label: t("customers.tabQuotes"),
              hidden: !org.can("quotes:read"),
            },
            {
              to: "/o/$org/customers/$customerId/invoices",
              params,
              label: t("customers.tabInvoices"),
              hidden: !org.can("invoices:read"),
            },
            {
              to: "/o/$org/customers/$customerId/payments",
              params,
              label: t("customers.tabPayments"),
              hidden: !org.can("payments:read"),
            },
            {
              to: "/o/$org/customers/$customerId/credit-notes",
              params,
              label: t("customers.tabCreditNotes"),
              hidden: !org.can("credit_notes:read"),
            },
            { to: "/o/$org/customers/$customerId/wallets", params, label: t("customers.tabWallets") },
            {
              to: "/o/$org/customers/$customerId/usage",
              params,
              label: t("customers.tabUsage"),
              hidden: !org.can("subscriptions:read"),
            },
            {
              to: "/o/$org/customers/$customerId/settings",
              params,
              label: t("customers.tabSettings"),
            },
          ]}
        />
        <Outlet />
        <Confirm
          open={deleting}
          onOpenChange={setDeleting}
          danger
          title={t("customers.deleteTitle", { name })}
          description={t("customers.deleteHint")}
          confirmLabel={t("common.delete")}
          onConfirm={async () => {
            await del.mutateAsync({ customerId });
            toast(t("customers.deleted"), { type: "success" });
            await navigate({ to: "/o/$org/customers", params: { org: org.id } });
          }}
        />
      </Main>
    </InTimeZone>
  );
}
