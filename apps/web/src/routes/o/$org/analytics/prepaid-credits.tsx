// The prepaid credits: those purchased and offered, and those consumed by
// invoices or voided, in amounts or in credits. The report exists only in
// the analytics service.
import { createFileRoute } from "@tanstack/react-router";
import { DataApiService } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { Chart } from "@tanvo/ui/chart";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Segmented } from "@tanvo/ui/tabs";
import { useState } from "react";
import { QueryError } from "~/components/page.tsx";
import {
  Change,
  ChartCard,
  chartData,
  Figure,
  Figures,
  Headline,
  isEmpty,
  NeedsService,
  NoData,
  PeriodTable,
  ReportSkeleton,
  usePeriodLabels,
} from "./-charts.tsx";
import { Filters } from "./-filters.tsx";
import {
  byPeriod,
  changeOf,
  type Dimension,
  dataFilter,
  moneyFormat,
  num,
  periodOf,
  total,
  useAnalyticsSearch,
  useDataApi,
  useDataQuery,
  useScope,
} from "./-lib.ts";

export const Route = createFileRoute("/o/$org/analytics/prepaid-credits")({
  component: PrepaidCredits,
});

const DIMS: Dimension[] = ["customer", "country", "customerType", "tin"];

function PrepaidCredits() {
  const t = useT();
  const state = useDataApi();
  if (state === "checking") return <ReportSkeleton />;
  if (state !== "ready")
    return <NeedsService title={t("analytics.prepaidCredits")} description={t("analytics.prepaidCreditsNeeds")} />;
  return <DataCredits />;
}

const KINDS = [
  { key: "purchased", label: "analytics.purchased", color: "var(--tanvo-color-chart-1)", sign: 1 },
  { key: "offered", label: "analytics.offered", color: "var(--tanvo-color-chart-2)", sign: 1 },
  { key: "consumed", label: "analytics.consumed", color: "var(--tanvo-color-chart-4)", sign: -1 },
  { key: "voided", label: "analytics.voided", color: "var(--tanvo-color-danger)", sign: -1 },
] as const;

function DataCredits() {
  const t = useT();
  const f = useFormat();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const labels = usePeriodLabels(p.granularity);
  const { money, compact } = moneyFormat(f, scope.currency);
  const [measure, setMeasure] = useState<"amount" | "credits">("amount");
  const opts = { enabled: scope.ready };
  const cur = useDataQuery(
    DataApiService.method.getPrepaidCredits,
    { filter: dataFilter(s, p, scope.currency, DIMS) },
    opts,
  );
  const prev = useDataQuery(
    DataApiService.method.getPrepaidCredits,
    { filter: dataFilter(s, p, scope.currency, DIMS, true) },
    opts,
  );
  type Point = NonNullable<typeof cur.data>["points"][number];
  const fields = {
    purchased: (x: Point) => num(x.purchasedAmount),
    offered: (x: Point) => num(x.offeredAmount),
    consumed: (x: Point) => num(x.consumedAmount),
    voided: (x: Point) => num(x.voidedAmount),
    purchasedCredits: (x: Point) => Number(x.purchasedCredits || 0),
    offeredCredits: (x: Point) => Number(x.offeredCredits || 0),
    consumedCredits: (x: Point) => Number(x.consumedCredits || 0),
    voidedCredits: (x: Point) => Number(x.voidedCredits || 0),
  };
  const { keys, series } = byPeriod(cur.data?.points ?? [], fields);
  const before = byPeriod(prev.data?.points ?? [], fields).series;
  const cats = keys.map(labels);
  const loading = !cur.data;
  const credits = (v: number) => f.number(v.toFixed(4));
  const fmt = measure === "amount" ? money : credits;
  const pick = (k: (typeof KINDS)[number]["key"]) => series[measure === "amount" ? k : (`${k}Credits` as const)];
  // Credits going out (consumed, voided) are drawn below the axis.
  const signed = Object.fromEntries(
    KINDS.map((k) => [k.key, new Map([...pick(k.key)].map(([d, v]) => [d, v * k.sign]))]),
  );
  const data = chartData(cats, signed);
  const net = total(series.purchased) + total(series.offered) - total(series.consumed) - total(series.voided);
  const vs = t("analytics.vsPrevious");

  if (cur.isError) return <QueryError error={cur.error} retry={() => cur.refetch()} className="mx-0" />;
  return (
    <>
      <Filters dims={DIMS} />
      <Figures count={4}>
        {KINDS.map((k) => (
          <Figure
            key={k.key}
            label={t(k.label)}
            loading={loading}
            value={money(total(series[k.key]))}
            hint={
              prev.data ? (
                <Change
                  value={changeOf(total(series[k.key]), total(before[k.key]))}
                  label={vs}
                  invert={k.key === "voided"}
                />
              ) : undefined
            }
            trend={cats.map((c) => series[k.key].get(c.key) ?? 0)}
            color={k.color}
          />
        ))}
      </Figures>
      <ChartCard
        title={t("analytics.prepaidCredits")}
        description={t("analytics.prepaidCreditsHint")}
        headline={<Headline loading={loading} value={money(net)} change={t("analytics.netCreditsChange")} />}
        actions={
          <Segmented
            size="sm"
            aria-label={t("analytics.measure")}
            value={measure}
            onValueChange={setMeasure}
            options={[
              { value: "amount", label: t("analytics.amount") },
              { value: "credits", label: t("analytics.credits") },
            ]}
          />
        }
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            label={t("analytics.prepaidCredits")}
            data={data}
            series={KINDS.map((k) => ({ key: k.key, label: t(k.label), color: k.color }))}
            stacked
            format={fmt}
            formatTick={measure === "amount" ? compact : undefined}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.prepaidCredits")}
          cats={cats}
          loading={loading}
          format={fmt}
          rows={KINDS.map((k) => ({
            key: k.key,
            label: t(k.label),
            color: k.color,
            values: cats.map((c) => pick(k.key).get(c.key)),
            total: total(pick(k.key)),
          }))}
        />
      </ChartCard>
    </>
  );
}
