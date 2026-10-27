// The revenue streams: gross revenue by kind of fee, the contra revenue
// that reduces it and the net revenue, with the revenue by customer and
// by plan; the core's gross revenue by month without the analytics service.
import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import {
  DataApiService,
  type RevenueByCustomer,
  type RevenueByPlan,
  RevenueOrder,
} from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card } from "@tanvo/ui/card";
import { Chart, chartColor } from "@tanvo/ui/chart";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Segmented } from "@tanvo/ui/tabs";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import {
  Change,
  ChartCard,
  chartData,
  Figure,
  Figures,
  Headline,
  isEmpty,
  NoData,
  PeriodTable,
  ReportSkeleton,
  Share,
  usePeriodLabels,
} from "./-charts.tsx";
import { Filters } from "./-filters.tsx";
import {
  byPeriod,
  changeOf,
  coreMonths,
  type Dimension,
  dataFilter,
  moneyFormat,
  monthKey,
  monthKeys,
  num,
  periodOf,
  total,
  useAnalyticsSearch,
  useDataApi,
  useDataQuery,
  useScope,
} from "./-lib.ts";
import { Amount, IntervalLabel, More, PlanCell } from "./-tables.tsx";

export const Route = createFileRoute("/o/$org/analytics/")({
  component: RevenueStreams,
});

const DIMS: Dimension[] = ["customer", "plan", "subscription", "country", "customerType", "tin"];

function RevenueStreams() {
  const state = useDataApi();
  if (state === "checking") return <ReportSkeleton />;
  return state === "ready" ? <DataRevenue /> : <CoreRevenue />;
}

const FEES = [
  ["subscriptionFees", "analytics.subscriptionFees"],
  ["usageBasedFees", "analytics.usageBasedFees"],
  ["commitmentFees", "analytics.commitmentFees"],
  ["oneOffFees", "analytics.oneOffFees"],
] as const;

const CONTRA = [
  ["coupons", "analytics.coupons"],
  ["creditNotesCredits", "analytics.creditNotesCredits"],
  ["freeCredits", "analytics.freeCredits"],
  ["progressiveBillingCredits", "analytics.progressiveBillingCredits"],
] as const;

function DataRevenue() {
  const t = useT();
  const f = useFormat();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const labels = usePeriodLabels(p.granularity);
  const { money, compact } = moneyFormat(f, scope.currency);
  const opts = { enabled: scope.ready };
  const cur = useDataQuery(
    DataApiService.method.getRevenueStreams,
    { filter: dataFilter(s, p, scope.currency, DIMS) },
    opts,
  );
  const prev = useDataQuery(
    DataApiService.method.getRevenueStreams,
    { filter: dataFilter(s, p, scope.currency, DIMS, true) },
    opts,
  );
  const fields = {
    subscriptionFees: (x) => num(x.subscriptionFees),
    usageBasedFees: (x) => num(x.usageBasedFees),
    commitmentFees: (x) => num(x.commitmentFees),
    oneOffFees: (x) => num(x.oneOffFees),
    gross: (x) => num(x.grossRevenue),
    coupons: (x) => num(x.coupons),
    creditNotesCredits: (x) => num(x.creditNotesCredits),
    freeCredits: (x) => num(x.freeCredits),
    progressiveBillingCredits: (x) => num(x.progressiveBillingCredits),
    contra: (x) => num(x.contraRevenue),
    net: (x) => num(x.netRevenue),
    prepaid: (x) => num(x.prepaidCredits),
  } satisfies Record<string, (x: NonNullable<typeof cur.data>["points"][number]) => number>;
  const { keys, series } = byPeriod(cur.data?.points ?? [], fields);
  const before = byPeriod(prev.data?.points ?? [], fields).series;
  const cats = keys.map(labels);
  const loading = !cur.data;
  const vs = t("analytics.vsPrevious");

  const feeSeries = FEES.map(([k, label], i) => ({ key: k, label: t(label), color: chartColor(i) }));
  const data = chartData(cats, Object.fromEntries(FEES.map(([k]) => [k, series[k]])));
  const row = (k: keyof typeof series, label: string, extra: object = {}) => ({
    key: k,
    label,
    values: cats.map((c) => series[k].get(c.key)),
    total: total(series[k]),
    ...extra,
  });

  if (cur.isError) return <QueryError error={cur.error} retry={() => cur.refetch()} className="mx-0" />;
  return (
    <>
      <Filters dims={DIMS} />
      <Figures>
        <Figure
          label={t("analytics.netRevenue")}
          info={t("analytics.netRevenueInfo")}
          loading={loading}
          value={money(total(series.net))}
          hint={prev.data && <Change value={changeOf(total(series.net), total(before.net))} label={vs} />}
          trend={cats.map((c) => series.net.get(c.key) ?? 0)}
        />
        <Figure
          label={t("analytics.grossRevenue")}
          info={t("analytics.grossRevenueInfo")}
          loading={loading}
          value={money(total(series.gross))}
          hint={prev.data && <Change value={changeOf(total(series.gross), total(before.gross))} label={vs} />}
          trend={cats.map((c) => series.gross.get(c.key) ?? 0)}
          color={chartColor(1)}
        />
        <Figure
          label={t("analytics.contraRevenue")}
          info={t("analytics.contraRevenueInfo")}
          loading={loading}
          value={money(total(series.contra))}
          hint={prev.data && <Change value={changeOf(total(series.contra), total(before.contra))} label={vs} invert />}
          trend={cats.map((c) => series.contra.get(c.key) ?? 0)}
          color={chartColor(3)}
        />
      </Figures>
      <ChartCard
        title={t("analytics.revenueStreams")}
        description={t("analytics.revenueStreamsHint")}
        headline={
          <Headline loading={loading} value={money(total(series.gross))} change={t("analytics.grossInPeriod")} />
        }
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            label={t("analytics.revenueStreams")}
            data={data}
            series={feeSeries}
            stacked
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.revenueStreams")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            row("gross", t("analytics.grossRevenue"), { strong: true }),
            ...FEES.map(([k, label], i) => row(k, t(label), { indent: true, color: chartColor(i) })),
            row("contra", t("analytics.contraRevenue"), { strong: true }),
            ...CONTRA.map(([k, label]) => row(k, t(label), { indent: true })),
            row("net", t("analytics.netRevenue"), { strong: true }),
            row("prepaid", t("analytics.prepaidCreditsApplied")),
          ]}
        />
      </ChartCard>
      <Breakdown />
    </>
  );
}

/** The revenue of the range by customer or by plan. */
function Breakdown() {
  const t = useT();
  const [by, setBy] = useState<"customers" | "plans">("customers");
  const [order, setOrder] = useState<"gross" | "net">("gross");
  return (
    <Card padded={false} className="flex flex-col">
      <div className="flex flex-wrap items-start justify-between gap-3 px-5 pt-4 pb-3">
        <div className="flex flex-col gap-0.5">
          <h2 className="text-headline text-fg">{t("analytics.breakdown")}</h2>
          <p className="text-caption text-fg-muted">{t("analytics.breakdownHint")}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Segmented
            size="sm"
            aria-label={t("analytics.orderBy")}
            value={order}
            onValueChange={setOrder}
            options={[
              { value: "gross", label: t("analytics.byGross") },
              { value: "net", label: t("analytics.byNet") },
            ]}
          />
          <Segmented
            size="sm"
            aria-label={t("analytics.breakdown")}
            value={by}
            onValueChange={setBy}
            options={[
              { value: "customers", label: t("analytics.customers") },
              { value: "plans", label: t("analytics.plans") },
            ]}
          />
        </div>
      </div>
      {by === "customers" ? <ByCustomer order={order} /> : <ByPlan order={order} />}
    </Card>
  );
}

const PAGE = 10;

function ByCustomer({ order }: { order: "gross" | "net" }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const [size, setSize] = useState(PAGE);
  const q = useDataQuery(
    DataApiService.method.listRevenueStreamsByCustomer,
    {
      filter: dataFilter(s, p, scope.currency, DIMS),
      orderBy: order === "net" ? RevenueOrder.NET_REVENUE : RevenueOrder.GROSS_REVENUE,
      pageSize: size,
    },
    { enabled: scope.ready },
  );
  const col = columnsOf<RevenueByCustomer>();
  const columns = useMemo(
    () => [
      col.display({
        id: "customer",
        header: t("analytics.customer"),
        cell: ({ row: { original: r } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="flex items-center gap-2 truncate font-medium text-fg">
              {r.customer?.customerName || r.customer?.externalCustomerId}
              {r.customer?.customerDeleted && <Badge>{t("analytics.deleted")}</Badge>}
            </span>
            <span className="truncate font-mono text-caption text-fg-subtle">{r.customer?.externalCustomerId}</span>
          </span>
        ),
      }),
      col.display({
        id: "gross",
        header: t("analytics.grossRevenue"),
        meta: { align: "end", width: "14rem" },
        cell: ({ row: { original: r } }) => <Amount money={r.grossRevenue} share={r.grossRevenueShare} />,
      }),
      col.display({
        id: "net",
        header: t("analytics.netRevenue"),
        meta: { align: "end", width: "14rem" },
        cell: ({ row: { original: r } }) => <Amount money={r.netRevenue} share={r.netRevenueShare} />,
      }),
    ],
    [col, t],
  );
  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} className="mx-5 mb-5" />;
  const rows = q.data?.customers;
  return (
    <>
      <DataTable
        aria-label={t("analytics.customers")}
        columns={columns}
        data={rows}
        loading={!q.data}
        getRowId={(r) => r.customer?.customerId ?? ""}
        onRowClick={(r) =>
          r.customer &&
          !r.customer.customerDeleted &&
          navigate({ to: "/o/$org/customers/$customerId", params: { org: org.id, customerId: r.customer.customerId } })
        }
        empty={<EmptyState compact icon="customers" title={t("analytics.noCustomerRevenue")} />}
      />
      <More
        shown={rows?.length ?? 0}
        total={Number(q.data?.totalSize ?? 0)}
        onMore={() => setSize(size + PAGE * 2)}
        loading={q.isFetching}
      />
    </>
  );
}

function ByPlan({ order }: { order: "gross" | "net" }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const [size, setSize] = useState(PAGE);
  const q = useDataQuery(
    DataApiService.method.listRevenueStreamsByPlan,
    {
      filter: dataFilter(s, p, scope.currency, DIMS),
      orderBy: order === "net" ? RevenueOrder.NET_REVENUE : RevenueOrder.GROSS_REVENUE,
      pageSize: size,
    },
    { enabled: scope.ready },
  );
  const col = columnsOf<RevenueByPlan>();
  const columns = useMemo(
    () => [
      col.display({
        id: "plan",
        header: t("analytics.plan"),
        cell: ({ row: { original: r } }) => <PlanCell plan={r.plan} />,
      }),
      col.display({
        id: "interval",
        header: t("analytics.interval"),
        meta: { width: "8rem" },
        cell: ({ row: { original: r } }) => <IntervalLabel value={r.plan?.planInterval ?? 0} />,
      }),
      col.display({
        id: "customers",
        header: t("analytics.customers"),
        meta: { align: "end", width: "10rem" },
        cell: ({ row: { original: r } }) => (
          <span className="flex flex-col items-end">
            <span className="text-fg tabular">{String(r.customersCount)}</span>
            <Share value={r.customersShare} />
          </span>
        ),
      }),
      col.display({
        id: "gross",
        header: t("analytics.grossRevenue"),
        meta: { align: "end", width: "13rem" },
        cell: ({ row: { original: r } }) => <Amount money={r.grossRevenue} share={r.grossRevenueShare} />,
      }),
      col.display({
        id: "net",
        header: t("analytics.netRevenue"),
        meta: { align: "end", width: "13rem" },
        cell: ({ row: { original: r } }) => <Amount money={r.netRevenue} share={r.netRevenueShare} />,
      }),
    ],
    [col, t],
  );
  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} className="mx-5 mb-5" />;
  const rows = q.data?.plans;
  return (
    <>
      <DataTable
        aria-label={t("analytics.plans")}
        columns={columns}
        data={rows}
        loading={!q.data}
        getRowId={(r) => r.plan?.planId ?? ""}
        onRowClick={(r) =>
          r.plan &&
          !r.plan.planDeleted &&
          navigate({ to: "/o/$org/plans/$planId", params: { org: org.id, planId: r.plan.planId } })
        }
        empty={<EmptyState compact icon="plans" title={t("analytics.noPlanRevenue")} />}
      />
      <More
        shown={rows?.length ?? 0}
        total={Number(q.data?.totalSize ?? 0)}
        onMore={() => setSize(size + PAGE * 2)}
        loading={q.isFetching}
      />
    </>
  );
}

/** The core's gross revenue by month, with the share of each billing entity. */
function CoreRevenue() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const months = coreMonths(s);
  const labels = usePeriodLabels("month");
  const { money, compact } = moneyFormat(f, scope.currency);
  // Twice the months: the earlier half is the period to compare with.
  const q = useQuery(
    AnalyticsService.method.getGrossRevenue,
    { scope: { currency: scope.currency, months: Math.min(120, months * 2), billingEntityId: scope.entityRef } },
    { enabled: scope.ready && org.can("analytics:read") },
  );
  const all = monthKeys(months * 2);
  const keys = all.slice(months);
  const prevKeys = new Set(all.slice(0, months));
  const amount = new Map<string, number>();
  const invoices = new Map<string, number>();
  const byEntity = new Map<string, { amount: number; invoices: number }>();
  let prevTotal = 0;
  for (const pt of q.data?.points ?? []) {
    const k = monthKey(pt.month);
    if (prevKeys.has(k)) prevTotal += num(pt.amount);
    if (!keys.includes(k)) continue;
    amount.set(k, (amount.get(k) ?? 0) + num(pt.amount));
    invoices.set(k, (invoices.get(k) ?? 0) + Number(pt.invoicesCount));
    const e = byEntity.get(pt.billingEntityId) ?? { amount: 0, invoices: 0 };
    e.amount += num(pt.amount);
    e.invoices += Number(pt.invoicesCount);
    byEntity.set(pt.billingEntityId, e);
  }
  const cats = keys.map(labels);
  const data = chartData(cats, { v: amount });
  const sumAmount = total(amount);
  const sumInvoices = total(invoices);
  const loading = !q.data;
  const entityName = (id: string) => {
    const e = scope.entities.find((x) => x.id === id);
    return e ? e.name || e.code : id;
  };
  const entities = [...byEntity.entries()].sort((a, b) => b[1].amount - a[1].amount);

  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" />;
  return (
    <>
      <Filters core />
      <Figures>
        <Figure
          label={t("analytics.grossRevenue")}
          info={t("analytics.coreGrossRevenueInfo")}
          loading={loading}
          value={money(sumAmount)}
          hint={<Change value={changeOf(sumAmount, prevTotal)} label={t("analytics.vsPrevious")} />}
          trend={keys.map((k) => amount.get(k) ?? 0)}
        />
        <Figure
          label={t("analytics.invoicesCounted")}
          loading={loading}
          value={f.number(sumInvoices)}
          hint={t("analytics.finalizedInvoices")}
          trend={keys.map((k) => invoices.get(k) ?? 0)}
          color={chartColor(1)}
        />
        <Figure
          label={t("analytics.averageInvoice")}
          loading={loading}
          value={money(sumInvoices ? sumAmount / sumInvoices : 0)}
          hint={t("analytics.averageInvoiceHint")}
        />
      </Figures>
      <ChartCard
        title={t("analytics.grossRevenue")}
        description={t("analytics.coreRevenueHint")}
        headline={<Headline loading={loading} value={money(sumAmount)} change={t("analytics.inPeriod")} />}
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            label={t("analytics.grossRevenue")}
            data={data}
            series={[{ key: "v", label: t("analytics.grossRevenue") }]}
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.grossRevenue")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            {
              key: "amount",
              label: t("analytics.grossRevenue"),
              strong: true,
              values: keys.map((k) => amount.get(k)),
              total: sumAmount,
            },
            {
              key: "invoices",
              label: t("analytics.invoicesCounted"),
              values: keys.map((k) => invoices.get(k)),
              total: sumInvoices,
              format: (v) => f.number(v),
            },
          ]}
        />
      </ChartCard>
      {entities.length > 1 && (
        <ChartCard title={t("analytics.byBillingEntity")} description={t("analytics.byBillingEntityHint")}>
          <ul className="flex flex-col divide-y divide-divider">
            {entities.map(([id, e]) => (
              <li key={id} className="flex items-center justify-between gap-4 py-2.5 text-callout">
                <span className="min-w-0 truncate font-medium text-fg">{entityName(id)}</span>
                <span className="flex items-center gap-4">
                  <span className="text-caption text-fg-muted">
                    {t("analytics.invoicesCount", { count: e.invoices })}
                  </span>
                  <span className="w-28 text-right text-fg tabular">{money(e.amount)}</span>
                  <Share value={sumAmount ? e.amount / sumAmount : 0} />
                </span>
              </li>
            ))}
          </ul>
        </ChartCard>
      )}
    </>
  );
}
