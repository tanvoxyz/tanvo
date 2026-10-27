import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet } from "@tanstack/react-router";
import { QuoteService, QuoteVersionStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { CustomerName } from "../../invoices/-lib.tsx";
import { OwnersDialog, useVersionActions } from "../-dialogs.tsx";
import { orderTypeKey, VersionStatusBadge } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/$quoteId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, QuoteService.method.getQuote, { quoteId: params.quoteId }),
  component: QuoteLayout,
});

function QuoteLayout() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const { quoteId } = Route.useParams();
  const { data } = useSuspenseQuery(QuoteService.method.getQuote, { quoteId });
  const quote = data.quote!;
  const current = quote.currentVersion;
  const [owners, setOwners] = useState(false);
  const actions = useVersionActions(quote, current, { withEdit: false });
  const params = { org: org.id, quoteId };
  const items: MenuEntry[] = [
    ...(org.can("quotes:update")
      ? [{ label: t("quotes.editOwners"), icon: "team" as const, onClick: () => setOwners(true) }]
      : []),
    ...(current
      ? [
          {
            label: t("quotes.preview"),
            icon: "show" as const,
            render: (
              <Link to="/o/$org/quotes/$quoteId/versions/$versionId" params={{ ...params, versionId: current.id }} />
            ),
          },
        ]
      : []),
    ...actions.items,
  ];
  const editable = current && current.status === QuoteVersionStatus.DRAFT && org.can("quotes:update");

  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/quotes" params={{ org: org.id }}>
                {t("quotes.title")}
              </Link>,
              quote.number,
            ]}
          />
        }
        title={<span className="font-mono">{quote.number}</span>}
        badges={
          <>
            <VersionStatusBadge status={current?.status} />
            <Badge>{t(orderTypeKey(quote.orderType))}</Badge>
            {current && <Badge tone="neutral">v{current.version}</Badge>}
          </>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link
              to="/o/$org/customers/$customerId"
              params={{ org: org.id, customerId: quote.customerId }}
              className="text-fg hover:underline"
            >
              <CustomerName id={quote.customerId} />
            </Link>
            {quote.createdAt && <span>{t("quotes.createdOn", { date: f.date(dateOf(quote.createdAt)!) })}</span>}
          </span>
        }
        actions={
          <>
            {editable && (
              <ButtonLink
                to="/o/$org/quotes/$quoteId/versions/$versionId/edit"
                params={{ ...params, versionId: current.id }}
                icon="edit"
              >
                {t("quotes.editVersion")}
              </ButtonLink>
            )}
            {items.length > 0 && <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/quotes/$quoteId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/quotes/$quoteId/order-forms",
            params,
            label: t("quotes.tabOrderForms"),
            hidden: !org.can("order_forms:read"),
          },
          {
            to: "/o/$org/quotes/$quoteId/orders",
            params,
            label: t("quotes.tabOrders"),
            hidden: !org.can("orders:read"),
          },
          {
            to: "/o/$org/quotes/$quoteId/activity",
            params,
            label: t("quotes.tabActivity"),
            hidden: !org.can("audit_logs:read"),
          },
        ]}
      />
      <Outlet />
      {actions.dialogs}
      {owners && <OwnersDialog quote={quote} open onOpenChange={setOwners} />}
    </Main>
  );
}
