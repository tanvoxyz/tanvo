// The real-time usage overview: the events ingested over the window and,
// for every billable metric the usage buckets serve, its units per period
// stacked by dimension, refreshed as the window moves.

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { keepPreviousData } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { AnalyticsService } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { Card } from "@tanvo/ui/card";
import { Chart } from "@tanvo/ui/chart";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Skeleton } from "@tanvo/ui/skeleton";
import { useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { ChartCard, Figure, Figures, Headline, NoData } from "../-charts.tsx";
import { Filters } from "../-filters.tsx";
import {
  DEFAULT_REFRESH,
  isUnavailable,
  realtimeSearch,
  scopeOf,
  usePeriodFormat,
  useRealtimeClock,
  useRealtimeSearch,
} from "../-realtime.ts";
import { addsUp, MetricChart, RealtimeUnavailable, RefreshPicker, WindowPicker } from "../-realtime.tsx";
import { More } from "../-tables.tsx";

export const Route = createFileRoute("/o/$org/analytics/realtime/")({
  validateSearch: realtimeSearch,
  component: RealtimeUsage,
});

/** The number of metric reports a page loads at a time. */
const PAGE = 20;

function RealtimeUsage() {
  const s = useRealtimeSearch();
  const now = useRealtimeClock(s.refresh ?? DEFAULT_REFRESH);
  const scope = scopeOf(s, now);
  return (
    <>
      <Filters
        period={false}
        entity={false}
        dims={["customer", "subscription"]}
        leading={<WindowPicker now={now} />}
        extra={<RefreshPicker />}
      />
      <Events scope={scope} />
      <Metrics scope={scope} />
    </>
  );
}

type Scope = ReturnType<typeof scopeOf>;

function Events({ scope }: { scope: Scope }) {
  const t = useT();
  const f = useFormat();
  const { locale } = useI18n();
  const q = useQuery(AnalyticsService.method.getRealtimeUsageEvents, { scope }, { placeholderData: keepPreviousData });
  const period = usePeriodFormat(q.data?.span, locale);
  if (q.isError && isUnavailable(q.error)) return <RealtimeUnavailable />;
  if (q.isError) return <QueryError error={q.error} retry={() => void q.refetch()} className="mx-0" />;
  const loading = q.isPending;
  const last = q.data?.lastIngestedAt ? timestampDate(q.data.lastIngestedAt) : undefined;
  const data = (q.data?.points ?? []).map((p) => {
    const c = period(p.time);
    return { label: c.label, title: c.title, values: { events: Number(p.eventsCount) } };
  });
  return (
    <>
      <Figures count={2}>
        <Figure
          label={t("analytics.realtimeEvents")}
          info={t("analytics.realtimeEventsHint")}
          value={f.number(Number(q.data?.eventsCount ?? 0))}
          loading={loading}
        />
        <Figure
          label={t("analytics.realtimeLastIngested")}
          value={last ? f.relative(last) : "—"}
          hint={last ? f.dateTime(last) : t("analytics.realtimeNoEvents")}
          loading={loading}
        />
      </Figures>
      <ChartCard
        title={t("analytics.realtimeEventsChart")}
        description={q.data?.span?.timezone && t("analytics.realtimeTimezone", { zone: q.data.span.timezone })}
      >
        {!loading && Number(q.data?.eventsCount ?? 0) === 0 ? (
          <NoData />
        ) : (
          <Chart
            kind="area"
            data={data}
            series={[{ key: "events", label: t("analytics.realtimeEvents") }]}
            loading={loading}
            format={(v) => f.number(v)}
            label={t("analytics.realtimeEventsChart")}
          />
        )}
      </ChartCard>
    </>
  );
}

function Metrics({ scope }: { scope: Scope }) {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const [pages, setPages] = useState(1);
  const q = useQuery(
    AnalyticsService.method.listRealtimeUsageMetrics,
    { scope, pageSize: PAGE * pages },
    { placeholderData: keepPreviousData },
  );
  if (q.isError) return isUnavailable(q.error) ? null : <QueryError error={q.error} className="mx-0" />;
  if (q.isPending)
    return (
      <div className="grid gap-4 lg:grid-cols-2">
        <Skeleton className="h-80" />
        <Skeleton className="h-80" />
      </div>
    );
  const reports = q.data.reports;
  if (reports.length === 0)
    return (
      <Card>
        <EmptyState
          icon="analytics"
          title={t("analytics.realtimeNoMetrics")}
          description={t("analytics.realtimeNoMetricsHint")}
        />
      </Card>
    );
  return (
    <section aria-label={t("analytics.realtimeMetrics")} className="flex flex-col gap-4">
      <h2 className="text-headline text-fg">{t("analytics.realtimeMetrics")}</h2>
      <div className="grid gap-4 lg:grid-cols-2">
        {reports.map((r) => (
          <ChartCard
            key={r.billableMetricId}
            title={r.billableMetricName || r.billableMetricCode}
            description={addsUp(r) ? undefined : t("analytics.realtimeWholeWindow")}
            headline={<Headline value={f.number(r.units)} />}
            actions={
              <Link
                to="/o/$org/analytics/realtime/$metricCode"
                params={{ org: org.id, metricCode: r.billableMetricCode }}
                search={(prev) => ({ ...prev, dims: undefined })}
                className="flex items-center gap-1 text-callout text-accent-fg hover:underline"
              >
                {t("analytics.realtimeDetails")}
                <Icon name="chevronRight" size={12} />
              </Link>
            }
          >
            <MetricChart report={r} span={q.data.span} />
          </ChartCard>
        ))}
      </div>
      {q.data.totalCount > reports.length && (
        <Card className="p-0">
          <More
            shown={reports.length}
            total={q.data.totalCount}
            onMore={() => setPages((p) => p + 1)}
            loading={q.isFetching}
          />
        </Card>
      )}
    </section>
  );
}
