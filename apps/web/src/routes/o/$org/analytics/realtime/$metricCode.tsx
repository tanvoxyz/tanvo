// The real-time usage of one billable metric: its units per period
// stacked by dimension, the dimensions it keeps, and the breakout table of
// every dimension with its units per period.

import { useQuery } from "@connectrpc/connect-query";
import { keepPreviousData } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Checkbox } from "@tanvo/ui/checkbox";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Loader } from "@tanvo/ui/loader";
import { Popover } from "@tanvo/ui/popover";
import { useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { ChartCard, Headline, PeriodTable } from "../-charts.tsx";
import { Filters } from "../-filters.tsx";
import {
  DEFAULT_REFRESH,
  dimensionLabel,
  isUnavailable,
  realtimeSearch,
  scopeOf as scopeAt,
  type scopeOf,
  usePeriodFormat,
  useRealtimeClock,
  useRealtimeSearch,
  useSetRealtimeSearch,
} from "../-realtime.ts";
import {
  addsUp,
  MetricChart,
  RealtimeUnavailable,
  RefreshPicker,
  useDimensionLabels,
  WindowPicker,
} from "../-realtime.tsx";
import { More } from "../-tables.tsx";

export const Route = createFileRoute("/o/$org/analytics/realtime/$metricCode")({
  validateSearch: realtimeSearch,
  component: RealtimeMetric,
});

/** The number of dimensions the breakout table loads at a time. */
const PAGE = 20;

type Scope = ReturnType<typeof scopeOf>;

function RealtimeMetric() {
  const t = useT();
  const org = useOrg();
  const { metricCode } = Route.useParams();
  const s = useRealtimeSearch();
  const now = useRealtimeClock(s.refresh ?? DEFAULT_REFRESH);
  const scope = scopeAt(s, now);
  const dims = s.dims ?? [];
  return (
    <>
      <div className="flex items-center gap-2">
        <Link
          to="/o/$org/analytics/realtime"
          params={{ org: org.id }}
          search={(prev) => ({ ...prev, dims: undefined })}
          className="flex items-center gap-1 text-callout text-fg-muted hover:text-fg"
        >
          <Icon name="arrowLeft" size={14} />
          {t("analytics.allMetrics")}
        </Link>
        <Icon name="chevronRight" size={12} className="text-fg-subtle" />
        <span className="font-mono text-callout text-fg">{metricCode}</span>
      </div>
      <Filters
        period={false}
        entity={false}
        dims={["customer", "subscription"]}
        leading={
          <>
            <WindowPicker now={now} />
            <DimensionPicker code={metricCode} scope={scope} />
          </>
        }
        extra={<RefreshPicker />}
      />
      <Report code={metricCode} scope={scope} dims={dims} />
      <Breakout code={metricCode} scope={scope} dims={dims} />
    </>
  );
}

function Report({ code, scope, dims }: { code: string; scope: Scope; dims: string[] }) {
  const t = useT();
  const f = useFormat();
  const q = useQuery(
    AnalyticsService.method.getRealtimeUsageMetric,
    { billableMetricCode: code, scope, dimensionKeys: dims },
    { placeholderData: keepPreviousData },
  );
  if (q.isError && isUnavailable(q.error)) return <RealtimeUnavailable />;
  if (q.isError) return <QueryError error={q.error} retry={() => void q.refetch()} className="mx-0" />;
  const r = q.data?.report;
  return (
    <ChartCard
      title={r ? r.billableMetricName || r.billableMetricCode : code}
      description={
        <>
          {q.data?.span?.timezone && t("analytics.realtimeTimezone", { zone: q.data.span.timezone })}
          {r && !addsUp(r) && <> {t("analytics.realtimeWholeWindow")}</>}
        </>
      }
      headline={<Headline value={r ? f.number(r.units) : ""} loading={q.isPending} />}
    >
      <MetricChart report={r} span={q.data?.span} loading={q.isPending} height={280} />
    </ChartCard>
  );
}

/** The popover of the dimensions the report keeps, listing the biggest ones. */
function DimensionPicker({ code, scope }: { code: string; scope: Scope }) {
  const t = useT();
  const labels = useDimensionLabels();
  const s = useRealtimeSearch();
  const set = useSetRealtimeSearch();
  const dims = s.dims ?? [];
  // The names read the longest window when the window is a preset, so the
  // list does not move as it does.
  const custom = s.window === "custom";
  const q = useQuery(
    AnalyticsService.method.listRealtimeUsageDimensionNames,
    {
      billableMetricCode: code,
      scope: custom ? scope : { ...scope, from: undefined, to: undefined },
    },
    { placeholderData: keepPreviousData, staleTime: 60_000 },
  );
  const names = q.data?.dimensions ?? [];
  const toggle = (key: string, on: boolean) => {
    const next = on ? [...dims, key] : dims.filter((d) => d !== key);
    set({ dims: next.length > 0 ? next : undefined });
  };
  return (
    <Popover
      title={t("analytics.realtimeDimensions")}
      className="w-80"
      trigger={
        <Button size="sm" icon="filter">
          {t("analytics.realtimeDimensions")}
          {dims.length > 0 && (
            <span className="rounded-full bg-fill px-1.5 text-caption text-fg-muted tabular">{dims.length}</span>
          )}
        </Button>
      }
    >
      <div className="flex max-h-80 flex-col gap-2 overflow-y-auto">
        {q.isPending ? (
          <Loader compact className="min-h-20" />
        ) : names.length === 0 ? (
          <span className="text-callout text-fg-muted">{t("analytics.realtimeNoDimensions")}</span>
        ) : (
          names.map((d) => (
            <Checkbox
              key={d.key}
              label={dimensionLabel(d, labels)}
              checked={dims.includes(d.key)}
              onCheckedChange={(on) => toggle(d.key, on)}
            />
          ))
        )}
        {dims.length > 0 && (
          <Button size="sm" variant="ghost" onClick={() => set({ dims: undefined })}>
            {t("analytics.realtimeAllDimensions")}
          </Button>
        )}
      </div>
    </Popover>
  );
}

function Breakout({ code, scope, dims }: { code: string; scope: Scope; dims: string[] }) {
  const t = useT();
  const f = useFormat();
  const { locale } = useI18n();
  const labels = useDimensionLabels();
  const [pages, setPages] = useState(1);
  const q = useQuery(
    AnalyticsService.method.listRealtimeUsageDimensions,
    { billableMetricCode: code, scope, dimensionKeys: dims, pageSize: Math.min(PAGE * pages, 100) },
    { placeholderData: keepPreviousData },
  );
  const period = usePeriodFormat(q.data?.span, locale);
  if (q.isError) return isUnavailable(q.error) ? null : <QueryError error={q.error} className="mx-0" />;
  const rows = q.data?.dimensions ?? [];
  const cats = (rows[0]?.points ?? []).map((p) => period(p.time));
  return (
    <Card className="flex flex-col gap-4 pb-0">
      <h2 className="text-headline text-fg">{t("analytics.realtimeBreakout")}</h2>
      <PeriodTable
        label={t("analytics.realtimeBreakout")}
        cats={cats}
        loading={q.isPending}
        format={(v) => f.number(v)}
        rows={rows.map((r) => ({
          key: r.dimension?.key ?? "",
          label: r.dimension ? dimensionLabel(r.dimension, labels) : "",
          values: r.points.map((p) => Number(p.units)),
          total: Number(r.dimension?.units ?? 0),
        }))}
      />
      {!q.isPending && rows.length === 0 && (
        <p className="pb-5 text-callout text-fg-muted">{t("analytics.realtimeNoUsage")}</p>
      )}
      <div className="-mx-5">
        <More
          shown={rows.length}
          total={Math.min(q.data?.totalCount ?? 0, 100)}
          onMore={() => setPages((p) => p + 1)}
          loading={q.isFetching}
        />
      </div>
    </Card>
  );
}
