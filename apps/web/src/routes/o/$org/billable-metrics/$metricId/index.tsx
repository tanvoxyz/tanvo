import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card, Section, Stat } from "@tanvo/ui/card";
import { CopyButton } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { Code, DescriptionList } from "@tanvo/ui/page";
import { dateOf } from "~/lib/proto.ts";
import { aggregationKey, roundingKey } from "../-lib.ts";

export const Route = createFileRoute("/o/$org/billable-metrics/$metricId/")({
  component: MetricOverview,
});

function MetricOverview() {
  const t = useT();
  const { metricId } = Route.useParams();
  const { data } = useSuspenseQuery(BillableMetricService.method.getBillableMetric, { billableMetricId: metricId });
  const m = data.billableMetric!;
  const agg = aggregationKey(m);
  const rounding = roundingKey(m);
  const field = m.fieldName.replace(/^properties\./, "");
  const event = JSON.stringify(
    {
      transaction_id: "tr_2024_0001",
      external_subscription_id: "sub_123",
      code: m.code,
      timestamp: Math.floor(Date.now() / 1000),
      properties: {
        ...(agg !== "count" && field ? { [field]: agg === "uniqueCount" ? "id_1" : 12 } : {}),
        ...Object.fromEntries(m.filters.map((f) => [f.key, f.values[0] ?? ""])),
      },
    },
    null,
    2,
  );

  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section title={t("metrics.sectionAggregation")} description={t("metrics.sectionAggregationHint")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("metrics.type"), value: t(m.recurring ? "metrics.recurring" : "metrics.metered") },
                { label: t("metrics.aggregationType"), value: t(`metrics.aggregation.${agg}`) },
                {
                  label: t("metrics.fieldName"),
                  value: m.fieldName ? <span className="font-mono">{m.fieldName}</span> : undefined,
                },
                {
                  label: t("metrics.roundingFunction"),
                  value: rounding
                    ? t("metrics.roundingSummary", {
                        rule: t(`metrics.rounding.${rounding}`),
                        precision: m.roundingPrecision,
                      })
                    : t("metrics.rounding.none"),
                },
                m.description ? { label: t("common.description"), value: m.description } : null,
              ]}
            />
            {m.expression && (
              <div className="mt-4 flex flex-col gap-1.5 border-t border-divider pt-4">
                <span className="text-caption text-fg-muted">{t("metrics.expression")}</span>
                <pre className="overflow-x-auto rounded-md bg-fill px-3 py-2 font-mono text-callout text-fg">
                  {m.expression}
                </pre>
              </div>
            )}
          </Card>
        </Section>
        <Section title={t("metrics.sectionFilters")} description={t("metrics.sectionFiltersHint")}>
          <Card>
            {m.filters.length === 0 ? (
              <p className="text-callout text-fg-muted">{t("metrics.noFilters")}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-divider">
                {m.filters.map((f) => (
                  <li key={f.key} className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0 sm:flex-row sm:gap-6">
                    <span className="w-40 shrink-0 font-mono text-callout font-medium text-fg">{f.key}</span>
                    <span className="flex flex-wrap gap-1.5">
                      {f.values.map((v) => (
                        <Badge key={v}>{v}</Badge>
                      ))}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </Section>
        <Section title={t("metrics.sendEvents")} description={t("metrics.sendEventsHint")}>
          <Card className="relative">
            <div className="absolute top-3 right-3">
              <CopyButton value={event} />
            </div>
            <pre className="overflow-x-auto font-mono text-caption text-fg">{event}</pre>
          </Card>
        </Section>
      </div>
      <div className="flex flex-col gap-4">
        <Stat label={t("metrics.plansCount")} value={m.plansCount} />
        <Stat label={t("metrics.activeSubscriptions")} value={m.activeSubscriptionsCount} />
        <Card>
          <DescriptionList
            items={[
              { label: t("common.code"), value: <Code>{m.code}</Code> },
              { label: t("common.id"), value: <span className="font-mono text-caption">{m.id}</span> },
              { label: t("common.createdAt"), value: <DateTime value={dateOf(m.createdAt)} time /> },
              { label: t("common.updatedAt"), value: <DateTime value={dateOf(m.updatedAt)} time /> },
            ]}
          />
        </Card>
      </div>
    </div>
  );
}
