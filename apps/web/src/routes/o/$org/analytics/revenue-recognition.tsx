// The revenue recognition: the net revenue invoiced and recognized in
// each period, and the deferred revenue at its end. The report exists only
// in the analytics service.
import { createFileRoute } from "@tanstack/react-router";
import { DataApiService } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { Chart, chartColor } from "@tanvo/ui/chart";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { QueryError } from "~/components/page.tsx";
import {
  Change,
  ChartCard,
  chartData,
  Figure,
  Figures,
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

export const Route = createFileRoute("/o/$org/analytics/revenue-recognition")({
  component: RevenueRecognition,
});

const DIMS: Dimension[] = ["customer", "plan", "subscription", "country", "customerType", "tin"];

function RevenueRecognition() {
  const t = useT();
  const state = useDataApi();
  if (state === "checking") return <ReportSkeleton />;
  if (state !== "ready")
    return (
      <NeedsService title={t("analytics.revenueRecognition")} description={t("analytics.revenueRecognitionNeeds")} />
    );
  return <DataRecognition />;
}

function DataRecognition() {
  const t = useT();
  const f = useFormat();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const labels = usePeriodLabels(p.granularity);
  const { money, compact } = moneyFormat(f, scope.currency);
  const opts = { enabled: scope.ready };
  const cur = useDataQuery(
    DataApiService.method.getRevenueRecognition,
    { filter: dataFilter(s, p, scope.currency, DIMS) },
    opts,
  );
  const prev = useDataQuery(
    DataApiService.method.getRevenueRecognition,
    { filter: dataFilter(s, p, scope.currency, DIMS, true) },
    opts,
  );
  type Point = NonNullable<typeof cur.data>["points"][number];
  const fields = {
    invoiced: (x: Point) => num(x.invoiced),
    recognized: (x: Point) => num(x.recognized),
    deferred: (x: Point) => num(x.deferred),
  };
  const { keys, series } = byPeriod(cur.data?.points ?? [], fields);
  const before = byPeriod(prev.data?.points ?? [], fields);
  const cats = keys.map(labels);
  const loading = !cur.data;
  const deferredNow = series.deferred.get(keys[keys.length - 1]) ?? 0;
  const deferredBefore = before.series.deferred.get(before.keys[before.keys.length - 1]) ?? 0;
  const vs = t("analytics.vsPrevious");
  const flows = [
    { key: "invoiced", label: t("analytics.invoiced"), color: chartColor(0) },
    { key: "recognized", label: t("analytics.recognized"), color: chartColor(1) },
  ];
  const flowData = chartData(cats, { invoiced: series.invoiced, recognized: series.recognized });
  const deferredData = chartData(cats, { v: series.deferred });

  if (cur.isError) return <QueryError error={cur.error} retry={() => cur.refetch()} className="mx-0" />;
  return (
    <>
      <Filters dims={DIMS} />
      <Figures>
        <Figure
          label={t("analytics.recognized")}
          info={t("analytics.recognizedInfo")}
          loading={loading}
          value={money(total(series.recognized))}
          hint={
            prev.data && (
              <Change value={changeOf(total(series.recognized), total(before.series.recognized))} label={vs} />
            )
          }
          trend={cats.map((c) => series.recognized.get(c.key) ?? 0)}
          color={chartColor(1)}
        />
        <Figure
          label={t("analytics.invoiced")}
          info={t("analytics.invoicedInfo")}
          loading={loading}
          value={money(total(series.invoiced))}
          hint={
            prev.data && <Change value={changeOf(total(series.invoiced), total(before.series.invoiced))} label={vs} />
          }
          trend={cats.map((c) => series.invoiced.get(c.key) ?? 0)}
        />
        <Figure
          label={t("analytics.deferred")}
          info={t("analytics.deferredInfo")}
          loading={loading}
          value={money(deferredNow)}
          hint={
            prev.data ? (
              <Change value={changeOf(deferredNow, deferredBefore)} label={vs} />
            ) : (
              t("analytics.deferredHint")
            )
          }
          trend={cats.map((c) => series.deferred.get(c.key) ?? 0)}
          color={chartColor(2)}
        />
      </Figures>
      <ChartCard title={t("analytics.invoicedVsRecognized")} description={t("analytics.invoicedVsRecognizedHint")}>
        {!loading && isEmpty(flowData) ? (
          <NoData />
        ) : (
          <Chart
            label={t("analytics.invoicedVsRecognized")}
            data={flowData}
            series={flows}
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.revenueRecognition")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            {
              key: "invoiced",
              label: t("analytics.invoiced"),
              color: flows[0].color,
              values: cats.map((c) => series.invoiced.get(c.key)),
              total: total(series.invoiced),
            },
            {
              key: "recognized",
              label: t("analytics.recognized"),
              color: flows[1].color,
              values: cats.map((c) => series.recognized.get(c.key)),
              total: total(series.recognized),
            },
            {
              key: "deferred",
              label: t("analytics.deferredAtEnd"),
              strong: true,
              values: cats.map((c) => series.deferred.get(c.key)),
            },
          ]}
        />
      </ChartCard>
      <ChartCard title={t("analytics.deferred")} description={t("analytics.deferredChartHint")}>
        {!loading && isEmpty(deferredData) ? (
          <NoData />
        ) : (
          <Chart
            kind="area"
            label={t("analytics.deferred")}
            data={deferredData}
            series={[{ key: "v", label: t("analytics.deferred"), color: chartColor(2) }]}
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
      </ChartCard>
    </>
  );
}
