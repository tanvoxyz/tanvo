// The usage of one billable metric: its units and amount over the periods
// and what of it was invoiced; the core's invoiced usage of the metric
// without the analytics service.
import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { DataApiService } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { Chart, chartColor } from "@tanvo/ui/chart";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Segmented } from "@tanvo/ui/tabs";
import { useState } from "react";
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
  periodOf,
  total,
  useAnalyticsSearch,
  useDataApi,
  useDataQuery,
  useScope,
} from "../-lib.ts";

export const Route = createFileRoute("/o/$org/analytics/usage/$metricCode")({
  component: MetricUsage,
});

const DIMS: Dimension[] = ["customer", "plan", "subscription", "country", "customerType", "tin"];

function MetricUsage() {
  const t = useT();
  const org = useOrg();
  const { metricCode } = Route.useParams();
  const state = useDataApi();
  return (
    <>
      <div className="flex items-center gap-2">
        <Link
          to="/o/$org/analytics/usage"
          params={{ org: org.id }}
          search={true}
          className="flex items-center gap-1 text-callout text-fg-muted hover:text-fg"
        >
          <Icon name="arrowLeft" size={14} />
          {t("analytics.allMetrics")}
        </Link>
        <Icon name="chevronRight" size={12} className="text-fg-subtle" />
        <span className="font-mono text-callout text-fg">{metricCode}</span>
      </div>
      {state === "checking" ? (
        <ReportSkeleton />
      ) : state === "ready" ? (
        <DataMetric code={metricCode} />
      ) : (
        <CoreMetric code={metricCode} />
      )}
    </>
  );
}

function DataMetric({ code }: { code: string }) {
  const t = useT();
  const f = useFormat();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const labels = usePeriodLabels(p.granularity);
  const { money, compact } = moneyFormat(f, scope.currency);
  const [measure, setMeasure] = useState<"units" | "amount">("units");
  const opts = { enabled: scope.ready };
  const usageFilter = { billableMetricCode: code };
  const cur = useDataQuery(
    DataApiService.method.getUsage,
    { filter: dataFilter(s, p, scope.currency, DIMS), usageFilter },
    opts,
  );
  const prev = useDataQuery(
    DataApiService.method.getUsage,
    { filter: dataFilter(s, p, scope.currency, DIMS, true), usageFilter },
    opts,
  );
  const invoiced = useDataQuery(
    DataApiService.method.getInvoicedUsage,
    { filter: dataFilter(s, p, scope.currency, DIMS), billableMetricCode: code },
    opts,
  );
  const fields = {
    units: (x: { units: string }) => Number(x.units || 0),
    amount: (x: { amount?: { amount: string } }) => num(x.amount),
  };
  const { keys, series } = byPeriod(
    (cur.data?.points ?? []).filter((x) => x.billableMetricCode === code),
    fields,
  );
  const before = byPeriod(
    (prev.data?.points ?? []).filter((x) => x.billableMetricCode === code),
    fields,
  ).series;
  const inv = byPeriod(
    (invoiced.data?.points ?? []).filter((x) => x.billableMetricCode === code),
    { amount: (x) => num(x.amount) },
  ).series;
  const cats = keys.map(labels);
  const loading = !cur.data;
  const units = (v: number) => f.number(v.toFixed(4));
  const fmt = measure === "amount" ? money : units;
  const data = chartData(cats, { v: series[measure] });
  const vs = t("analytics.vsPrevious");

  if (cur.isError) return <QueryError error={cur.error} retry={() => cur.refetch()} className="mx-0" />;
  return (
    <>
      <Filters dims={DIMS} />
      <Figures>
        <Figure
          label={t("analytics.units")}
          loading={loading}
          value={units(total(series.units))}
          hint={prev.data && <Change value={changeOf(total(series.units), total(before.units))} label={vs} />}
          trend={cats.map((c) => series.units.get(c.key) ?? 0)}
        />
        <Figure
          label={t("analytics.usageSpend")}
          loading={loading}
          value={money(total(series.amount))}
          hint={prev.data && <Change value={changeOf(total(series.amount), total(before.amount))} label={vs} />}
          trend={cats.map((c) => series.amount.get(c.key) ?? 0)}
          color={chartColor(1)}
        />
        <Figure
          label={t("analytics.invoicedUsage")}
          loading={!invoiced.data}
          value={money(total(inv.amount))}
          hint={t("analytics.invoicedUsageHint")}
          trend={cats.map((c) => inv.amount.get(c.key) ?? 0)}
          color={chartColor(2)}
        />
      </Figures>
      <ChartCard
        title={code}
        description={t("analytics.metricHint")}
        headline={<Headline loading={loading} value={fmt(total(series[measure]))} change={t("analytics.inPeriod")} />}
        actions={
          <Segmented
            size="sm"
            aria-label={t("analytics.measure")}
            value={measure}
            onValueChange={setMeasure}
            options={[
              { value: "units", label: t("analytics.units") },
              { value: "amount", label: t("analytics.amount") },
            ]}
          />
        }
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            label={code}
            data={data}
            series={[{ key: "v", label: t(measure === "amount" ? "analytics.amount" : "analytics.units") }]}
            format={fmt}
            formatTick={measure === "amount" ? compact : undefined}
            loading={loading}
          />
        )}
        <PeriodTable
          label={code}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            {
              key: "units",
              label: t("analytics.units"),
              values: cats.map((c) => series.units.get(c.key)),
              total: total(series.units),
              format: units,
            },
            {
              key: "amount",
              label: t("analytics.amount"),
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
    </>
  );
}

function CoreMetric({ code }: { code: string }) {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const months = coreMonths(s);
  const labels = usePeriodLabels("month");
  const { money, compact } = moneyFormat(f, scope.currency);
  const q = useQuery(
    AnalyticsService.method.getInvoicedUsage,
    { scope: { currency: scope.currency, months: Math.min(120, months * 2), billingEntityId: scope.entityRef } },
    { enabled: scope.ready && org.can("analytics:read") },
  );
  const all = monthKeys(months * 2);
  const keys = all.slice(months);
  const prevKeys = new Set(all.slice(0, months));
  const amount = new Map<string, number>();
  let prevTotal = 0;
  let everything = 0;
  for (const pt of q.data?.points ?? []) {
    const k = monthKey(pt.month);
    if (!keys.includes(k)) {
      if (prevKeys.has(k) && pt.metricCode === code) prevTotal += num(pt.amount);
      continue;
    }
    everything += num(pt.amount);
    if (pt.metricCode === code) amount.set(k, (amount.get(k) ?? 0) + num(pt.amount));
  }
  const cats = keys.map(labels);
  const data = chartData(cats, { v: amount });
  const sumAmount = total(amount);
  const loading = !q.data;
  const nonZero = keys.filter((k) => amount.get(k));

  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" />;
  return (
    <>
      <Filters core />
      <Figures>
        <Figure
          label={t("analytics.invoicedUsage")}
          loading={loading}
          value={money(sumAmount)}
          hint={<Change value={changeOf(sumAmount, prevTotal)} label={t("analytics.vsPrevious")} />}
          trend={keys.map((k) => amount.get(k) ?? 0)}
        />
        <Figure
          label={t("analytics.shareOfAllUsage")}
          loading={loading}
          value={f.percent(everything ? sumAmount / everything : 0, 1)}
          hint={t("analytics.shareOfAllUsageHint")}
        />
        <Figure
          label={t("analytics.monthlyAverage")}
          loading={loading}
          value={money(nonZero.length ? sumAmount / nonZero.length : 0)}
          hint={t("analytics.monthlyAverageHint")}
        />
      </Figures>
      <ChartCard
        title={code}
        description={t("analytics.coreMetricHint")}
        headline={<Headline loading={loading} value={money(sumAmount)} change={t("analytics.inPeriod")} />}
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            label={code}
            data={data}
            series={[{ key: "v", label: t("analytics.invoicedUsage") }]}
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={code}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            {
              key: "amount",
              label: t("analytics.invoicedUsage"),
              strong: true,
              values: keys.map((k) => amount.get(k)),
              total: sumAmount,
            },
          ]}
        />
      </ChartCard>
    </>
  );
}
