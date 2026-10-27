// The usage: its amount over the periods and, by billable metric, the
// units and amounts of the metered and recurring metrics; the core's
// invoiced usage by metric without the analytics service.
import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { DataApiService } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card } from "@tanvo/ui/card";
import { Chart, type ChartSeries, chartColor, Sparkline } from "@tanvo/ui/chart";
import { Switch } from "@tanvo/ui/checkbox";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Skeleton } from "@tanvo/ui/skeleton";
import { Segmented } from "@tanvo/ui/tabs";
import { type ReactNode, useState } from "react";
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
  usePeriodLabels,
} from "../-charts.tsx";
import { Filters } from "../-filters.tsx";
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
  periodKey,
  periodOf,
  total,
  useAnalyticsSearch,
  useDataApi,
  useDataQuery,
  useScope,
} from "../-lib.ts";

export const Route = createFileRoute("/o/$org/analytics/usage/")({
  component: Usage,
});

const DIMS: Dimension[] = ["customer", "plan", "subscription", "country", "customerType", "tin"];

function Usage() {
  const state = useDataApi();
  if (state === "checking") return <ReportSkeleton />;
  return state === "ready" ? <DataUsage /> : <CoreUsage />;
}

function DataUsage() {
  const t = useT();
  const f = useFormat();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const labels = usePeriodLabels(p.granularity);
  const { money, compact } = moneyFormat(f, scope.currency);
  const opts = { enabled: scope.ready };
  const cur = useDataQuery(
    DataApiService.method.getUsageAmounts,
    { filter: dataFilter(s, p, scope.currency, DIMS) },
    opts,
  );
  const prev = useDataQuery(
    DataApiService.method.getUsageAmounts,
    { filter: dataFilter(s, p, scope.currency, DIMS, true) },
    opts,
  );
  const invoiced = useDataQuery(
    DataApiService.method.getInvoicedUsage,
    { filter: dataFilter(s, p, scope.currency, DIMS) },
    opts,
  );
  const { keys, series } = byPeriod(cur.data?.points ?? [], { amount: (x) => num(x.amount) });
  const before = byPeriod(prev.data?.points ?? [], { amount: (x) => num(x.amount) }).series;
  const inv = byPeriod(invoiced.data?.points ?? [], { amount: (x) => num(x.amount) }).series;
  const cats = keys.map(labels);
  const data = chartData(cats, { v: series.amount });
  const loading = !cur.data;
  const metrics = new Set((invoiced.data?.points ?? []).map((x) => x.billableMetricCode)).size;

  if (cur.isError) return <QueryError error={cur.error} retry={() => cur.refetch()} className="mx-0" />;
  return (
    <>
      <Filters dims={DIMS} />
      <Figures>
        <Figure
          label={t("analytics.usageSpend")}
          info={t("analytics.usageSpendInfo")}
          loading={loading}
          value={money(total(series.amount))}
          hint={
            prev.data && (
              <Change value={changeOf(total(series.amount), total(before.amount))} label={t("analytics.vsPrevious")} />
            )
          }
          trend={cats.map((c) => series.amount.get(c.key) ?? 0)}
        />
        <Figure
          label={t("analytics.invoicedUsage")}
          info={t("analytics.invoicedUsageInfo")}
          loading={!invoiced.data}
          value={money(total(inv.amount))}
          hint={t("analytics.invoicedUsageHint")}
          trend={cats.map((c) => inv.amount.get(c.key) ?? 0)}
          color={chartColor(1)}
        />
        <Figure
          label={t("analytics.metricsInvoiced")}
          loading={!invoiced.data}
          value={f.number(metrics)}
          hint={t("analytics.metricsInvoicedHint")}
        />
      </Figures>
      <ChartCard
        title={t("analytics.usageSpend")}
        description={t("analytics.usageSpendHint")}
        headline={<Headline loading={loading} value={money(total(series.amount))} change={t("analytics.inPeriod")} />}
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            kind="area"
            label={t("analytics.usageSpend")}
            data={data}
            series={[{ key: "v", label: t("analytics.usageSpend") }]}
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.usageSpend")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            {
              key: "usage",
              label: t("analytics.usageSpend"),
              strong: true,
              values: cats.map((c) => series.amount.get(c.key)),
              total: total(series.amount),
            },
            {
              key: "invoiced",
              label: t("analytics.invoicedUsage"),
              values: cats.map((c) => inv.amount.get(c.key)),
              total: total(inv.amount),
            },
          ]}
        />
      </ChartCard>
      <DataMetrics />
    </>
  );
}

/** The billable metrics' usage over the range, as cards. */
function DataMetrics() {
  const t = useT();
  const f = useFormat();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const { money } = moneyFormat(f, scope.currency);
  const [kind, setKind] = useState<"metered" | "recurring">("metered");
  const [value, setValue] = useState<"amount" | "units">("amount");
  const [deleted, setDeleted] = useState(false);
  const q = useDataQuery(
    DataApiService.method.getUsage,
    {
      filter: dataFilter(s, p, scope.currency, DIMS),
      usageFilter: { isBillableMetricRecurring: kind === "recurring" },
    },
    { enabled: scope.ready },
  );
  const points = q.data?.points ?? [];
  const periods = byPeriod(points, {}).keys;
  const metrics = new Map<string, { deleted: boolean; values: Map<string, number> }>();
  for (const x of points) {
    const m = metrics.get(x.billableMetricCode) ?? { deleted: x.billableMetricDeleted, values: new Map() };
    const k = periodKey(x.period?.startDate);
    m.values.set(k, (m.values.get(k) ?? 0) + (value === "amount" ? num(x.amount) : Number(x.units || 0)));
    metrics.set(x.billableMetricCode, m);
  }
  const hasDeleted = [...metrics.values()].some((m) => m.deleted);
  const shown = [...metrics.entries()]
    .filter(([, m]) => deleted || !m.deleted)
    .map(([code, m]) => ({
      code,
      deleted: m.deleted,
      total: total(m.values),
      trend: periods.map((k) => m.values.get(k) ?? 0),
    }))
    .sort((a, b) => b.total - a.total || a.code.localeCompare(b.code));
  const fmt = value === "amount" ? money : (v: number) => f.number(v.toFixed(4));
  return (
    <MetricGrid
      title={t("analytics.byMetric")}
      description={t("analytics.byMetricHint")}
      actions={
        <>
          <Segmented
            size="sm"
            aria-label={t("analytics.measure")}
            value={value}
            onValueChange={setValue}
            options={[
              { value: "amount", label: t("analytics.amount") },
              { value: "units", label: t("analytics.units") },
            ]}
          />
          <Segmented
            size="sm"
            aria-label={t("analytics.metricKind")}
            value={kind}
            onValueChange={setKind}
            options={[
              { value: "metered", label: t("analytics.metered") },
              { value: "recurring", label: t("analytics.recurring") },
            ]}
          />
        </>
      }
      footer={
        hasDeleted && (
          <Switch checked={deleted} onCheckedChange={setDeleted} label={t("analytics.showDeletedMetrics")} />
        )
      }
      error={q.isError ? <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" /> : undefined}
      loading={!q.data}
      metrics={shown}
      format={fmt}
    />
  );
}

/** A grid of billable metric cards, each linking to its own report. */
function MetricGrid({
  title,
  description,
  actions,
  footer,
  error,
  loading,
  metrics,
  format,
}: {
  title: string;
  description: string;
  actions?: ReactNode;
  footer?: ReactNode;
  error?: ReactNode;
  loading: boolean;
  metrics: { code: string; deleted: boolean; total: number; trend: number[] }[];
  format: (v: number) => string;
}) {
  const t = useT();
  const org = useOrg();
  return (
    <Card className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h2 className="text-headline text-fg">{title}</h2>
          <p className="text-caption text-fg-muted">{description}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">{actions}</div>
      </div>
      {error ??
        (loading ? (
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            <Skeleton className="h-28" />
            <Skeleton className="h-28" />
            <Skeleton className="h-28" />
          </div>
        ) : metrics.length === 0 ? (
          <EmptyState
            compact
            icon="billableMetrics"
            title={t("analytics.noMetricUsage")}
            description={t("analytics.noMetricUsageHint")}
          />
        ) : (
          <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {metrics.map((m, i) => (
              <li key={m.code}>
                <Link
                  to="/o/$org/analytics/usage/$metricCode"
                  params={{ org: org.id, metricCode: m.code }}
                  search={true}
                  className="flex h-full flex-col gap-2 rounded-md border border-border p-4 transition-colors hover:border-border-strong hover:bg-fill/40"
                >
                  <span className="flex items-center justify-between gap-2">
                    <span className="truncate font-mono text-callout text-fg-muted">{m.code}</span>
                    {m.deleted && <Badge>{t("analytics.deleted")}</Badge>}
                  </span>
                  <span className="text-title-3 text-fg tabular">{format(m.total)}</span>
                  {m.trend.some((v) => v !== 0) ? (
                    <Sparkline values={m.trend} color={chartColor(i)} />
                  ) : (
                    <span className="h-8 text-caption text-fg-subtle">{t("analytics.noUsageInPeriod")}</span>
                  )}
                </Link>
              </li>
            ))}
          </ul>
        ))}
      {footer && <div>{footer}</div>}
    </Card>
  );
}

const TOP = 5;

/** The core's invoiced usage by metric and month. */
function CoreUsage() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const months = coreMonths(s);
  const labels = usePeriodLabels("month");
  const { money, compact } = moneyFormat(f, scope.currency);
  const [kind, setKind] = useState<"all" | "metered" | "recurring">("all");
  const q = useQuery(
    AnalyticsService.method.getInvoicedUsage,
    { scope: { currency: scope.currency, months: Math.min(120, months * 2), billingEntityId: scope.entityRef } },
    { enabled: scope.ready && org.can("analytics:read") },
  );
  const defs = useQuery(BillableMetricService.method.listBillableMetrics, { pageSize: 1000 }, { retry: false });
  const recurring = new Set(defs.data?.billableMetrics.filter((m) => m.recurring).map((m) => m.code));
  const all = monthKeys(months * 2);
  const keys = all.slice(months);
  const prevKeys = new Set(all.slice(0, months));
  const byMetric = new Map<string, Map<string, number>>();
  const monthly = new Map<string, number>();
  let prevTotal = 0;
  for (const pt of q.data?.points ?? []) {
    const k = monthKey(pt.month);
    if (prevKeys.has(k)) prevTotal += num(pt.amount);
    if (!keys.includes(k)) continue;
    const m = byMetric.get(pt.metricCode) ?? new Map<string, number>();
    m.set(k, (m.get(k) ?? 0) + num(pt.amount));
    byMetric.set(pt.metricCode, m);
    monthly.set(k, (monthly.get(k) ?? 0) + num(pt.amount));
  }
  const ranked = [...byMetric.entries()]
    .map(([code, m]) => ({ code, total: total(m), values: m }))
    .sort((a, b) => b.total - a.total || a.code.localeCompare(b.code));
  const top = ranked.slice(0, TOP);
  const rest = ranked.slice(TOP);
  const cats = keys.map(labels);
  const series: ChartSeries[] = [
    ...top.map((m, i) => ({ key: m.code, label: m.code, color: chartColor(i) })),
    ...(rest.length ? [{ key: "_other", label: t("analytics.otherMetrics"), color: chartColor(5) }] : []),
  ];
  const other = new Map<string, number>();
  for (const m of rest) for (const [k, v] of m.values) other.set(k, (other.get(k) ?? 0) + v);
  const data = chartData(cats, {
    ...Object.fromEntries(top.map((m) => [m.code, m.values])),
    ...(rest.length ? { _other: other } : {}),
  });
  const sumAll = total(monthly);
  const loading = !q.data;
  const cards = ranked
    .filter((m) => kind === "all" || (kind === "recurring") === recurring.has(m.code))
    .map((m) => ({ code: m.code, deleted: false, total: m.total, trend: keys.map((k) => m.values.get(k) ?? 0) }));

  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" />;
  return (
    <>
      <Filters core />
      <Figures>
        <Figure
          label={t("analytics.invoicedUsage")}
          info={t("analytics.coreUsageInfo")}
          loading={loading}
          value={money(sumAll)}
          hint={<Change value={changeOf(sumAll, prevTotal)} label={t("analytics.vsPrevious")} />}
          trend={keys.map((k) => monthly.get(k) ?? 0)}
        />
        <Figure
          label={t("analytics.metricsInvoiced")}
          loading={loading}
          value={f.number(ranked.length)}
          hint={t("analytics.metricsInvoicedHint")}
        />
        <Figure
          label={t("analytics.topMetric")}
          loading={loading}
          value={<span className="font-mono">{top[0]?.code ?? "—"}</span>}
          hint={top[0] && t("analytics.shareOfUsage", { share: f.percent(sumAll ? top[0].total / sumAll : 0, 1) })}
        />
      </Figures>
      <ChartCard
        title={t("analytics.invoicedUsage")}
        description={t("analytics.coreUsageHint")}
        headline={<Headline loading={loading} value={money(sumAll)} change={t("analytics.inPeriod")} />}
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            label={t("analytics.invoicedUsage")}
            data={data}
            series={series}
            stacked
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.invoicedUsage")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            {
              key: "_total",
              label: t("analytics.total"),
              strong: true,
              values: keys.map((k) => monthly.get(k)),
              total: sumAll,
            },
            ...ranked.map((m, i) => ({
              key: m.code,
              label: <span className="font-mono">{m.code}</span>,
              indent: true,
              color: i < TOP ? chartColor(i) : chartColor(5),
              values: keys.map((k) => m.values.get(k)),
              total: m.total,
            })),
          ]}
        />
      </ChartCard>
      <MetricGrid
        title={t("analytics.byMetric")}
        description={t("analytics.coreByMetricHint")}
        actions={
          defs.data && (
            <Segmented
              size="sm"
              aria-label={t("analytics.metricKind")}
              value={kind}
              onValueChange={setKind}
              options={[
                { value: "all", label: t("analytics.allMetrics") },
                { value: "metered", label: t("analytics.metered") },
                { value: "recurring", label: t("analytics.recurring") },
              ]}
            />
          )
        }
        loading={loading}
        metrics={cards}
        format={money}
      />
    </>
  );
}
