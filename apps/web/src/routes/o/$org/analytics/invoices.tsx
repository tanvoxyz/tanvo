// The invoices: their amounts by payment status, the outstanding and
// overdue balances, and how both moved by month. These reports are the
// core analytics', with or without the analytics service.
import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { Chart } from "@tanvo/ui/chart";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Skeleton } from "@tanvo/ui/skeleton";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { ChartCard, chartData, Figure, Figures, isEmpty, NoData, PeriodTable, usePeriodLabels } from "./-charts.tsx";
import { Filters } from "./-filters.tsx";
import {
  coreMonths,
  moneyFormat,
  monthKey,
  monthKeys,
  num,
  tinEmpty,
  total,
  useAnalyticsSearch,
  useScope,
} from "./-lib.ts";

export const Route = createFileRoute("/o/$org/analytics/invoices")({
  component: Invoices,
});

const STATUSES = [
  { key: "paid", label: "analytics.paid", color: "var(--tanvo-color-success)", view: "paid" },
  { key: "pending", label: "analytics.pending", color: "var(--tanvo-color-warning)", view: "outstanding" },
  { key: "failed", label: "analytics.failed", color: "var(--tanvo-color-danger)", view: "outstanding" },
] as const;

type StatusKey = (typeof STATUSES)[number]["key"];

const statusOf = (s: PaymentStatus): StatusKey | undefined =>
  s === PaymentStatus.SUCCEEDED
    ? "paid"
    : s === PaymentStatus.PENDING || s === PaymentStatus.PROCESSING
      ? "pending"
      : s === PaymentStatus.FAILED
        ? "failed"
        : undefined;

function Invoices() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const months = coreMonths(s);
  const labels = usePeriodLabels("month");
  const { money, compact } = moneyFormat(f, scope.currency);
  const opts = { enabled: scope.ready && org.can("analytics:read") };
  const range = { currency: scope.currency, months, billingEntityId: scope.entityRef };
  const collection = useQuery(
    AnalyticsService.method.getInvoiceCollection,
    { scope: range, isCustomerTinEmpty: tinEmpty(s) },
    opts,
  );
  const overdue = useQuery(
    AnalyticsService.method.getOverdueBalance,
    { scope: range, isCustomerTinEmpty: tinEmpty(s) },
    opts,
  );
  const keys = monthKeys(months);
  const cats = keys.map(labels);

  const amounts: Record<StatusKey, Map<string, number>> = { paid: new Map(), pending: new Map(), failed: new Map() };
  const counts: Record<StatusKey, Map<string, number>> = { paid: new Map(), pending: new Map(), failed: new Map() };
  for (const pt of collection.data?.points ?? []) {
    const st = statusOf(pt.paymentStatus);
    const k = monthKey(pt.month);
    if (!st || !keys.includes(k)) continue;
    amounts[st].set(k, (amounts[st].get(k) ?? 0) + num(pt.amount));
    counts[st].set(k, (counts[st].get(k) ?? 0) + Number(pt.invoicesCount));
  }
  const totals = Object.fromEntries(
    STATUSES.map((x) => [x.key, { amount: total(amounts[x.key]), count: total(counts[x.key]) }]),
  ) as Record<StatusKey, { amount: number; count: number }>;
  const all = STATUSES.reduce((a, x) => a + totals[x.key].amount, 0);
  const allCount = STATUSES.reduce((a, x) => a + totals[x.key].count, 0);
  const outstanding = totals.pending.amount + totals.failed.amount;
  const outstandingCount = totals.pending.count + totals.failed.count;

  // The overdue balance is a balance: the latest month's, not a sum.
  const overdueBy = new Map<string, number>();
  const overdueInvoices = new Map<string, Set<string>>();
  for (const pt of overdue.data?.points ?? []) {
    const k = monthKey(pt.month);
    overdueBy.set(k, (overdueBy.get(k) ?? 0) + num(pt.amount));
    const ids = overdueInvoices.get(k) ?? new Set<string>();
    for (const id of pt.invoiceIds) ids.add(id);
    overdueInvoices.set(k, ids);
  }
  const lastKey = keys[keys.length - 1];
  const overdueNow = overdueBy.get(lastKey) ?? 0;
  const overdueCount = overdueInvoices.get(lastKey)?.size ?? 0;

  const collectionData = chartData(cats, amounts);
  const overdueData = chartData(cats, { v: overdueBy });
  const loading = !collection.data;
  const params = { org: org.id };

  return (
    <>
      <Filters core dims={["tin"]} />
      {collection.isError && (
        <QueryError error={collection.error} retry={() => collection.refetch()} className="mx-0" />
      )}
      <Figures>
        <Figure
          label={t("analytics.totalInvoiced")}
          info={t("analytics.totalInvoicedInfo")}
          loading={loading}
          value={money(all)}
          hint={t("analytics.invoicesCount", { count: allCount })}
          trend={keys.map((k) => STATUSES.reduce((a, x) => a + (amounts[x.key].get(k) ?? 0), 0))}
        />
        <Figure
          label={t("analytics.outstanding")}
          info={t("analytics.outstandingInfo")}
          loading={loading}
          value={money(outstanding)}
          hint={t("analytics.invoicesCount", { count: outstandingCount })}
        />
        <Figure
          label={t("analytics.overdue")}
          info={t("analytics.overdueInfo")}
          loading={!overdue.data}
          value={money(overdueNow)}
          tone={overdueNow > 0 ? "danger" : undefined}
          hint={t("analytics.overdueInvoices", { count: overdueCount })}
          trend={keys.map((k) => overdueBy.get(k) ?? 0)}
          color="var(--tanvo-color-danger)"
        />
      </Figures>
      <div className="grid gap-5 xl:grid-cols-[2fr_3fr]">
        <ChartCard title={t("analytics.byPaymentStatus")} description={t("analytics.byPaymentStatusHint")}>
          {loading ? (
            <div className="flex flex-col gap-3">
              <Skeleton className="h-6 w-full" />
              <Skeleton className="h-24 w-full" />
            </div>
          ) : (
            <>
              <div
                className="flex h-6 w-full gap-0.5 overflow-hidden rounded-md bg-fill"
                role="img"
                aria-label={t("analytics.byPaymentStatus")}
              >
                {all > 0 &&
                  STATUSES.map((x) =>
                    totals[x.key].amount > 0 ? (
                      <span
                        key={x.key}
                        className="h-full"
                        style={{ width: `${(totals[x.key].amount / all) * 100}%`, background: x.color }}
                      />
                    ) : null,
                  )}
              </div>
              <ul className="flex flex-col divide-y divide-divider border-y border-divider">
                {STATUSES.map((x) => (
                  <li key={x.key}>
                    <Link
                      to="/o/$org/invoices"
                      params={params}
                      search={{ view: x.view }}
                      className="group flex items-center justify-between gap-3 py-2.5 text-callout hover:bg-fill/40"
                    >
                      <span className="flex min-w-0 items-center gap-2 whitespace-nowrap">
                        <span className="size-2 shrink-0 rounded-full" style={{ background: x.color }} />
                        <span className="font-medium text-fg">{t(x.label)}</span>
                        <span className="truncate text-caption text-fg-muted">
                          {t("analytics.invoicesCount", { count: totals[x.key].count })}
                        </span>
                      </span>
                      <span className="flex shrink-0 items-center gap-3">
                        <span className="text-caption text-fg-muted tabular">
                          {f.percent(all ? totals[x.key].amount / all : 0, 1)}
                        </span>
                        <span className="w-28 text-right text-fg tabular">{money(totals[x.key].amount)}</span>
                        <Icon
                          name="chevronRight"
                          size={12}
                          className="text-fg-subtle opacity-0 transition-opacity group-hover:opacity-100"
                        />
                      </span>
                    </Link>
                  </li>
                ))}
                <li className="flex items-center justify-between gap-3 py-2.5 text-callout">
                  <span className="font-medium text-fg">{t("analytics.total")}</span>
                  <span className="mr-6 w-28 text-right font-medium text-fg tabular">{money(all)}</span>
                </li>
              </ul>
            </>
          )}
        </ChartCard>
        <ChartCard title={t("analytics.collection")} description={t("analytics.collectionHint")}>
          {!loading && isEmpty(collectionData) ? (
            <NoData />
          ) : (
            <Chart
              label={t("analytics.collection")}
              data={collectionData}
              series={STATUSES.map((x) => ({ key: x.key, label: t(x.label), color: x.color }))}
              stacked
              format={money}
              formatTick={compact}
              loading={loading}
            />
          )}
        </ChartCard>
      </div>
      <ChartCard title={t("analytics.invoicesByMonth")} description={t("analytics.invoicesByMonthHint")}>
        <PeriodTable
          label={t("analytics.invoicesByMonth")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            ...STATUSES.map((x) => ({
              key: x.key,
              label: t(x.label),
              color: x.color,
              values: keys.map((k) => amounts[x.key].get(k)),
              total: totals[x.key].amount,
            })),
            {
              key: "count",
              label: t("analytics.invoicesIssued"),
              values: keys.map((k) => STATUSES.reduce((a, x) => a + (counts[x.key].get(k) ?? 0), 0)),
              total: allCount,
              format: (v: number) => f.number(v),
            },
          ]}
        />
      </ChartCard>
      <ChartCard title={t("analytics.overdue")} description={t("analytics.overdueHint")}>
        {overdue.isError ? (
          <QueryError error={overdue.error} retry={() => overdue.refetch()} className="mx-0" />
        ) : overdue.data && isEmpty(overdueData) ? (
          <NoData>{t("analytics.noOverdue")}</NoData>
        ) : (
          <Chart
            kind="area"
            label={t("analytics.overdue")}
            data={overdueData}
            series={[{ key: "v", label: t("analytics.overdue"), color: "var(--tanvo-color-danger)" }]}
            format={money}
            formatTick={compact}
            loading={!overdue.data}
          />
        )}
        <PeriodTable
          label={t("analytics.overdue")}
          cats={cats}
          loading={!overdue.data}
          format={money}
          rows={[
            { key: "overdue", label: t("analytics.overdue"), strong: true, values: keys.map((k) => overdueBy.get(k)) },
            {
              key: "invoices",
              label: t("analytics.overdueInvoicesLabel"),
              values: keys.map((k) => overdueInvoices.get(k)?.size ?? 0),
              format: (v: number) => f.number(v),
            },
          ]}
        />
      </ChartCard>
    </>
  );
}
