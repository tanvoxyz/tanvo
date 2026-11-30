// The controls and charts of the real-time usage pages: the window and
// auto-refresh pickers, the stacked chart of a metric, and the state of a
// server whose events store keeps no usage buckets.
import type { RealtimeUsageMetricReport, RealtimeUsageSpan } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { AggregationType } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Card } from "@tanvo/ui/card";
import { Chart, type ChartSeries, chartColor } from "@tanvo/ui/chart";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { useState } from "react";
import { NoData } from "./-charts.tsx";
import {
  DEFAULT_REFRESH,
  DEFAULT_WINDOW,
  dimensionLabel,
  MAX_WINDOW_MS,
  REFRESHES,
  type RealtimeWindow,
  type Refresh,
  usePeriodFormat,
  useRealtimeSearch,
  useSetRealtimeSearch,
  WINDOWS,
  windowOf,
} from "./-realtime.ts";

const windowKey = {
  "6h": "analytics.realtimeLast6h",
  "12h": "analytics.realtimeLast12h",
  "24h": "analytics.realtimeLast24h",
  custom: "analytics.realtimeCustom",
} as const;

// A datetime-local value of an instant, in the browser's time zone.
const local = (d: Date) => {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
};

/** The window picker: the last 6, 12 or 24 hours, or a custom range of up to 31 days. */
export function WindowPicker({ now }: { now: number }) {
  const t = useT();
  const s = useRealtimeSearch();
  const set = useSetRealtimeSearch();
  const w = s.window ?? DEFAULT_WINDOW;
  const { from, to } = windowOf(s, now);
  const [error, setError] = useState(false);
  const pick = (start: string | undefined, end: string | undefined) => {
    const a = start ? new Date(start) : from;
    const b = end ? new Date(end) : to;
    if (Number.isNaN(a.getTime()) || Number.isNaN(b.getTime()) || a >= b) return;
    const tooLong = b.getTime() - a.getTime() > MAX_WINDOW_MS;
    setError(tooLong);
    if (!tooLong) set({ start: a.toISOString(), end: b.toISOString() });
  };
  return (
    <>
      <div className="w-40">
        <Select
          size="sm"
          aria-label={t("analytics.realtimeWindow")}
          value={w}
          onValueChange={(v: RealtimeWindow) =>
            set(
              v === "custom"
                ? { window: v, start: from.toISOString(), end: to.toISOString() }
                : { window: v === DEFAULT_WINDOW ? undefined : v, start: undefined, end: undefined },
            )
          }
          options={WINDOWS.map((v) => ({ value: v, label: t(windowKey[v]) }))}
        />
      </div>
      {w === "custom" && (
        <div className="flex flex-wrap items-center gap-1.5">
          <div className="w-48">
            <Input
              size="sm"
              type="datetime-local"
              aria-label={t("analytics.from")}
              value={local(from)}
              max={local(to)}
              onChange={(e) => e.target.value && pick(e.target.value, undefined)}
            />
          </div>
          <Icon name="arrowRight" size={12} className="text-fg-subtle" />
          <div className="w-48">
            <Input
              size="sm"
              type="datetime-local"
              aria-label={t("analytics.to")}
              value={local(to)}
              min={local(from)}
              onChange={(e) => e.target.value && pick(undefined, e.target.value)}
            />
          </div>
          {error && (
            <span role="alert" className="text-caption text-danger-fg">
              {t("analytics.realtimeWindowTooLong")}
            </span>
          )}
        </div>
      )}
    </>
  );
}

/** The auto-refresh picker: off, or every 1, 5 or 10 seconds. */
export function RefreshPicker() {
  const t = useT();
  const s = useRealtimeSearch();
  const set = useSetRealtimeSearch();
  const refresh = s.refresh ?? DEFAULT_REFRESH;
  return (
    <div className="w-40">
      <Select
        size="sm"
        aria-label={t("analytics.realtimeRefresh")}
        value={String(refresh)}
        onValueChange={(v) => {
          const r = Number(v) as Refresh;
          set({ refresh: r === DEFAULT_REFRESH ? undefined : r });
        }}
        options={REFRESHES.map((r) => ({
          value: String(r),
          label: r === 0 ? t("analytics.realtimeRefreshOff") : t("analytics.realtimeRefreshEvery", { seconds: r }),
        }))}
      />
    </div>
  );
}

/** The labels of the default and folded series. */
export function useDimensionLabels() {
  const t = useT();
  return { other: t("analytics.realtimeOther"), default: t("analytics.realtimeDefault") };
}

/** The stacked chart of a metric's report: one series per dimension. */
export function MetricChart({
  report,
  span,
  loading,
  height = 220,
}: {
  report: RealtimeUsageMetricReport | undefined;
  span: RealtimeUsageSpan | undefined;
  loading?: boolean;
  height?: number;
}) {
  const t = useT();
  const f = useFormat();
  const { locale } = useI18n();
  const labels = useDimensionLabels();
  const period = usePeriodFormat(span, locale);
  if (!report) return <Chart kind="bar" data={[]} series={[]} loading={loading} height={height} label="" />;
  const series: ChartSeries[] = report.dimensions.map((d, i) => ({
    key: d.key,
    label: dimensionLabel(d, labels),
    color: d.other ? "var(--color-fg-subtle)" : chartColor(i),
  }));
  const data = report.points.map((p) => {
    const c = period(p.time);
    return {
      label: c.label,
      title: c.title,
      values: Object.fromEntries(p.breakdown.map((b) => [b.dimensionKey, Number(b.units)])),
    };
  });
  if (!loading && Number(report.units) === 0) return <NoData height={height} />;
  return (
    <Chart
      kind="bar"
      stacked
      data={data}
      series={series}
      loading={loading}
      height={height}
      format={(v) => f.number(v)}
      label={t("analytics.realtimeMetricChart", { name: report.billableMetricName || report.billableMetricCode })}
    />
  );
}

/** Whether the periods of a metric add up to its total: not for max and latest metrics. */
export const addsUp = (r: RealtimeUsageMetricReport | undefined) =>
  r?.aggregationType !== AggregationType.MAX && r?.aggregationType !== AggregationType.LATEST;

/** What the pages show when the events store keeps no usage buckets. */
export function RealtimeUnavailable() {
  const t = useT();
  return (
    <Card>
      <EmptyState
        icon="lock"
        title={t("analytics.realtimeUnavailableTitle")}
        description={t("analytics.realtimeUnavailableHint")}
      />
    </Card>
  );
}
