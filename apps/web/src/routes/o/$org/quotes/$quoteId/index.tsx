import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import {
  type ListQuoteVersionsResponse,
  OrderType,
  type Quote,
  QuoteService,
  type QuoteVersion,
  QuoteVersionStatus,
} from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Card, Section } from "@tanvo/ui/card";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { CustomerName } from "../../invoices/-lib.tsx";
import { RowMenu } from "../../plans/-kit.tsx";
import { useVersionActions } from "../-dialogs.tsx";
import { Owners, orderTypeKey, SubscriptionRef, VersionStatusBadge, versionVoidReasonKey } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/$quoteId/")({
  component: QuoteOverview,
});

const versionRows = (r: ListQuoteVersionsResponse) => r.versions;

function QuoteOverview() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { quoteId } = Route.useParams();
  const quote = useSuspenseQuery(QuoteService.method.getQuote, { quoteId }).data.quote!;
  const current = quote.currentVersion;
  const list = useList(QuoteService.method.listQuoteVersions, { quoteId }, versionRows);
  const latest = list.rows.reduce((m, v) => Math.max(m, v.version), 0);
  const col = columnsOf<QuoteVersion>();
  const columns = useMemo(
    () => [
      col.accessor("version", {
        header: t("quotes.version"),
        meta: { width: "6rem" },
        cell: (c) => <span className="font-mono font-medium text-fg">v{c.getValue()}</span>,
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        cell: ({ row: { original: v } }) => (
          <span className="flex flex-wrap items-center gap-2">
            <VersionStatusBadge status={v.status} />
            {v.voidReason ? (
              <span className="text-caption text-fg-muted">{t(versionVoidReasonKey(v.voidReason))}</span>
            ) : null}
          </span>
        ),
      }),
      col.accessor("currency", {
        header: t("common.currency"),
        meta: { width: "7rem" },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((v) => dateOf(v.approvedAt ?? v.voidedAt), {
        id: "settledAt",
        header: t("quotes.approvedOrVoidedAt"),
        meta: { width: "10rem" },
        cell: (c) => (c.getValue() ? <DateTime value={c.getValue()} /> : <span className="text-fg-subtle">—</span>),
      }),
      col.accessor((v) => dateOf(v.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        header: "",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: v } }) => <VersionMenu quote={quote} version={v} latest={v.version === latest} />,
      }),
    ],
    [col, t, quote, latest],
  );

  return (
    <div className="flex flex-col gap-6 px-6 py-6">
      <Section title={t("common.details")}>
        <Card>
          <DescriptionList
            columns={2}
            items={[
              { label: t("quotes.number"), value: <span className="font-mono">{quote.number}</span> },
              {
                label: t("quotes.customer"),
                value: (
                  <Link
                    to="/o/$org/customers/$customerId"
                    params={{ org: org.id, customerId: quote.customerId }}
                    className="hover:underline"
                  >
                    <CustomerName id={quote.customerId} />
                  </Link>
                ),
              },
              { label: t("quotes.orderType"), value: t(orderTypeKey(quote.orderType)) },
              quote.orderType === OrderType.SUBSCRIPTION_AMENDMENT && {
                label: t("quotes.subscription"),
                value: <SubscriptionRef id={quote.subscriptionId} />,
              },
              { label: t("quotes.owners"), value: <Owners ids={quote.ownerIds} /> },
              { label: t("common.currency"), value: current?.currency || "—" },
              { label: t("quotes.billingEntity"), value: current?.billingEntityCode || t("quotes.customerDefault") },
              { label: t("common.createdAt"), value: <DateTime value={dateOf(quote.createdAt)} time /> },
            ]}
          />
        </Card>
      </Section>
      <Section title={t("quotes.versions")} description={t("quotes.versionsHint")}>
        {list.isError ? (
          <QueryError error={list.error} retry={() => list.refetch()} />
        ) : (
          <Card padded={false}>
            <DataTable
              aria-label={t("quotes.versions")}
              columns={columns}
              getRowId={(v) => v.id}
              onRowClick={(v) =>
                v.status === QuoteVersionStatus.DRAFT && org.can("quotes:update")
                  ? navigate({
                      to: "/o/$org/quotes/$quoteId/versions/$versionId/edit",
                      params: { org: org.id, quoteId, versionId: v.id },
                    })
                  : navigate({
                      to: "/o/$org/quotes/$quoteId/versions/$versionId",
                      params: { org: org.id, quoteId, versionId: v.id },
                    })
              }
              {...list.table}
            />
          </Card>
        )}
      </Section>
    </div>
  );
}

function VersionMenu({ quote, version, latest }: { quote: Quote; version: QuoteVersion; latest: boolean }) {
  const actions = useVersionActions(quote, version, { latest });
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: clicks in the dialogs do not reach the row.
    <span onClick={(e) => e.stopPropagation()} className="inline-flex">
      <RowMenu items={actions.items} />
      {actions.dialogs}
    </span>
  );
}
