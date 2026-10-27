// The monthly recurring revenue: its level, its movements (new,
// expansion, contraction, churn) and its split by plan; the core's MRR by
// month without the analytics service.
import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { DataApiService, type MrrByPlan } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { Card } from "@tanvo/ui/card";
import { Chart, chartColor } from "@tanvo/ui/chart";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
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

export const Route = createFileRoute("/o/$org/analytics/mrr")({
  component: Mrr,
});

const DIMS: Dimension[] = ["customer", "country", "customerType", "tin"];

function Mrr() {
  const state = useDataApi();
  if (state === "checking") return <ReportSkeleton />;
  return state === "ready" ? <DataMrr /> : <CoreMrr />;
}

const SUCCESS = "var(--tanvo-color-success)";
const DANGER = "var(--tanvo-color-danger)";

function DataMrr() {
  const t = useT();
  const f = useFormat();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const labels = usePeriodLabels(p.granularity);
  const { money, compact } = moneyFormat(f, scope.currency);
  const q = useDataQuery(
    DataApiService.method.getMrr,
    { filter: dataFilter(s, p, scope.currency, DIMS) },
    { enabled: scope.ready },
  );
  const { keys, series } = byPeriod(q.data?.points ?? [], {
    starting: (x) => num(x.startingMrr),
    ending: (x) => num(x.endingMrr),
    new: (x) => num(x.newMrr),
    expansion: (x) => num(x.expansionMrr),
    contraction: (x) => -Math.abs(num(x.contractionMrr)),
    churn: (x) => -Math.abs(num(x.churnedMrr)),
    change: (x) => num(x.mrrChange),
  });
  const cats = keys.map(labels);
  const loading = !q.data;
  const first = keys[0];
  const last = keys[keys.length - 1];
  const start = series.starting.get(first) ?? 0;
  const end = series.ending.get(last) ?? 0;
  const inPeriod = t("analytics.inPeriod");

  const movements = [
    { key: "new", label: t("analytics.newMrr"), color: chartColor(0) },
    { key: "expansion", label: t("analytics.expansionMrr"), color: SUCCESS },
    { key: "contraction", label: t("analytics.contractionMrr"), color: "var(--tanvo-color-warning)" },
    { key: "churn", label: t("analytics.churnedMrr"), color: DANGER },
  ];
  const movementData = chartData(
    cats,
    Object.fromEntries(movements.map((m) => [m.key, series[m.key as keyof typeof series]])),
  );
  const mrrData = chartData(cats, { v: series.ending });
  const row = (k: keyof typeof series, label: string, extra: object = {}) => ({
    key: k,
    label,
    values: cats.map((c) => series[k].get(c.key)),
    ...extra,
  });

  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" />;
  return (
    <>
      <Filters dims={DIMS} />
      <Figures count={5}>
        <Figure
          label={t("analytics.mrr")}
          info={t("analytics.mrrInfo")}
          loading={loading}
          value={money(end)}
          hint={<Change value={changeOf(end, start)} label={inPeriod} />}
          trend={cats.map((c) => series.ending.get(c.key) ?? 0)}
        />
        <Figure label={t("analytics.newMrr")} loading={loading} value={money(total(series.new))} hint={inPeriod} />
        <Figure
          label={t("analytics.expansionMrr")}
          loading={loading}
          value={money(total(series.expansion))}
          hint={inPeriod}
        />
        <Figure
          label={t("analytics.contractionMrr")}
          loading={loading}
          value={money(total(series.contraction))}
          hint={inPeriod}
        />
        <Figure
          label={t("analytics.churnedMrr")}
          loading={loading}
          value={money(total(series.churn))}
          tone={total(series.churn) < 0 ? "danger" : undefined}
          hint={inPeriod}
        />
      </Figures>
      <ChartCard
        title={t("analytics.mrr")}
        description={t("analytics.mrrHint")}
        headline={
          <Headline
            loading={loading}
            value={money(end)}
            change={<Change value={changeOf(end, start)} label={inPeriod} />}
          />
        }
      >
        {!loading && isEmpty(mrrData) ? (
          <NoData />
        ) : (
          <Chart
            kind="area"
            label={t("analytics.mrr")}
            data={mrrData}
            series={[{ key: "v", label: t("analytics.endingMrr") }]}
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.mrr")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            row("starting", t("analytics.startingMrr")),
            row("new", t("analytics.newMrr"), { indent: true, color: movements[0].color, total: total(series.new) }),
            row("expansion", t("analytics.expansionMrr"), {
              indent: true,
              color: movements[1].color,
              total: total(series.expansion),
            }),
            row("contraction", t("analytics.contractionMrr"), {
              indent: true,
              color: movements[2].color,
              total: total(series.contraction),
            }),
            row("churn", t("analytics.churnedMrr"), {
              indent: true,
              color: movements[3].color,
              total: total(series.churn),
            }),
            row("change", t("analytics.mrrChange"), { total: total(series.change) }),
            row("ending", t("analytics.endingMrr"), { strong: true }),
          ]}
        />
      </ChartCard>
      <ChartCard title={t("analytics.mrrMovements")} description={t("analytics.mrrMovementsHint")}>
        {!loading && isEmpty(movementData) ? (
          <NoData />
        ) : (
          <Chart
            label={t("analytics.mrrMovements")}
            data={movementData}
            series={movements}
            stacked
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
      </ChartCard>
      <ByPlan />
    </>
  );
}

const PAGE = 10;

/** The MRR on the range's last day by plan. */
function ByPlan() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const p = periodOf(s);
  const [size, setSize] = useState(PAGE);
  const q = useDataQuery(
    DataApiService.method.listMrrByPlan,
    { filter: dataFilter(s, p, scope.currency, ["customer"]), pageSize: size },
    { enabled: scope.ready },
  );
  const col = columnsOf<MrrByPlan>();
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
        header: t("analytics.activeCustomers"),
        meta: { align: "end", width: "11rem" },
        cell: ({ row: { original: r } }) => (
          <span className="flex flex-col items-end">
            <span className="text-fg tabular">{f.number(String(r.activeCustomersCount))}</span>
            <Share value={r.activeCustomersShare} />
          </span>
        ),
      }),
      col.display({
        id: "mrr",
        header: t("analytics.mrr"),
        meta: { align: "end", width: "13rem" },
        cell: ({ row: { original: r } }) => <Amount money={r.mrr} share={r.mrrShare} />,
      }),
    ],
    [col, t, f],
  );
  const rows = q.data?.plans;
  return (
    <Card padded={false} className="flex flex-col">
      <div className="flex flex-col gap-0.5 px-5 pt-4 pb-3">
        <h2 className="text-headline text-fg">{t("analytics.mrrByPlan")}</h2>
        <p className="text-caption text-fg-muted">{t("analytics.mrrByPlanHint", { date: f.date(p.to) })}</p>
      </div>
      {q.isError ? (
        <QueryError error={q.error} retry={() => q.refetch()} className="mx-5 mb-5" />
      ) : (
        <>
          <DataTable
            aria-label={t("analytics.mrrByPlan")}
            columns={columns}
            data={rows}
            loading={!q.data}
            getRowId={(r) => r.plan?.planId ?? ""}
            onRowClick={(r) =>
              r.plan &&
              !r.plan.planDeleted &&
              navigate({ to: "/o/$org/plans/$planId", params: { org: org.id, planId: r.plan.planId } })
            }
            empty={<EmptyState compact icon="plans" title={t("analytics.noPlanMrr")} />}
          />
          <More
            shown={rows?.length ?? 0}
            total={Number(q.data?.totalSize ?? 0)}
            onMore={() => setSize(size + PAGE * 2)}
            loading={q.isFetching}
          />
        </>
      )}
    </Card>
  );
}

/** The core's MRR by month. */
function CoreMrr() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const s = useAnalyticsSearch();
  const scope = useScope();
  const months = coreMonths(s);
  const labels = usePeriodLabels("month");
  const { money, compact } = moneyFormat(f, scope.currency);
  const q = useQuery(
    AnalyticsService.method.getMrr,
    { scope: { currency: scope.currency, months, billingEntityId: scope.entityRef } },
    { enabled: scope.ready && org.can("analytics:read") },
  );
  const keys = monthKeys(months);
  const mrr = new Map<string, number>();
  for (const pt of q.data?.points ?? []) {
    const k = monthKey(pt.month);
    mrr.set(k, (mrr.get(k) ?? 0) + num(pt.amount));
  }
  const cats = keys.map(labels);
  const data = chartData(cats, { v: mrr });
  const now = mrr.get(keys[keys.length - 1]) ?? 0;
  const lastMonth = mrr.get(keys[keys.length - 2]) ?? 0;
  const first = mrr.get(keys[0]) ?? 0;
  const values = keys.map((k) => mrr.get(k) ?? 0);
  const peak = Math.max(0, ...values);
  const loading = !q.data;
  const change = keys.map((k, i) => (i === 0 ? undefined : (mrr.get(k) ?? 0) - (mrr.get(keys[i - 1]) ?? 0)));

  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" />;
  return (
    <>
      <Filters core />
      <Figures>
        <Figure
          label={t("analytics.mrr")}
          info={t("analytics.coreMrrInfo")}
          loading={loading}
          value={money(now)}
          hint={<Change value={changeOf(now, lastMonth)} label={t("analytics.vsLastMonth")} />}
          trend={values}
        />
        <Figure
          label={t("analytics.arr")}
          info={t("analytics.arrInfo")}
          loading={loading}
          value={money(now * 12)}
          hint={t("analytics.arrHint")}
          color={chartColor(1)}
        />
        <Figure
          label={t("analytics.peakMrr")}
          loading={loading}
          value={money(peak)}
          hint={<Change value={changeOf(now, first)} label={t("analytics.inPeriod")} />}
        />
      </Figures>
      <ChartCard
        title={t("analytics.mrr")}
        description={t("analytics.coreMrrHint")}
        headline={
          <Headline
            loading={loading}
            value={money(now)}
            change={<Change value={changeOf(now, first)} label={t("analytics.inPeriod")} />}
          />
        }
      >
        {!loading && isEmpty(data) ? (
          <NoData />
        ) : (
          <Chart
            kind="area"
            label={t("analytics.mrr")}
            data={data}
            series={[{ key: "v", label: t("analytics.mrr") }]}
            format={money}
            formatTick={compact}
            loading={loading}
          />
        )}
        <PeriodTable
          label={t("analytics.mrr")}
          cats={cats}
          loading={loading}
          format={money}
          rows={[
            { key: "mrr", label: t("analytics.mrr"), strong: true, values: keys.map((k) => mrr.get(k)) },
            { key: "change", label: t("analytics.mrrChange"), values: change },
          ]}
        />
      </ChartCard>
    </>
  );
}
