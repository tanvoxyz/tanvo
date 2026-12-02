import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  AggregationType,
  type BillableMetric,
  BillableMetricService,
  type ListBillableMetricsResponse,
} from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FilterSelect, filterSearch, useFilter } from "../plans/-kit.tsx";
import { MetricRowMenu } from "./-actions.tsx";
import { aggregationKey, aggregationKeys } from "./-lib.ts";

/** The search of the page: its filters. */
const search = filterSearch(["aggregation", "type"]);

export const Route = createFileRoute("/o/$org/billable-metrics/")({
  validateSearch: search,
  loaderDeps: ({ search: s }) => search(s),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, BillableMetricService.method.listBillableMetrics, {
      search: deps.q,
      filter: metricFilter(deps),
    }),
  component: BillableMetrics,
});

const rows = (r: ListBillableMetricsResponse) => r.billableMetrics;

const enumName: Record<string, string> = {
  count: AggregationType[AggregationType.COUNT],
  uniqueCount: AggregationType[AggregationType.UNIQUE_COUNT],
  sum: AggregationType[AggregationType.SUM],
  max: AggregationType[AggregationType.MAX],
  latest: AggregationType[AggregationType.LATEST],
  weightedSum: AggregationType[AggregationType.WEIGHTED_SUM],
};

/** The filter of the metrics list for the page's filters. */
function metricFilter({ aggregation, type }: { aggregation?: string; type?: string }): string {
  return [
    aggregation && enumName[aggregation] && `aggregation_type = "${enumName[aggregation]}"`,
    type && `recurring = ${type === "recurring"}`,
  ]
    .filter(Boolean)
    .join(" AND ");
}

function BillableMetrics() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const aggregation = useFilter("aggregation");
  const type = useFilter("type");
  const filter = metricFilter({ aggregation, type });
  const list = useList(BillableMetricService.method.listBillableMetrics, { search: q, filter }, rows);
  const col = columnsOf<BillableMetric>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: m } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-fill text-fg-muted">
              <Icon name="billableMetrics" size={16} />
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="truncate font-medium text-fg">{m.name}</span>
              <span className="truncate font-mono text-caption text-fg-subtle">{m.code}</span>
            </span>
          </span>
        ),
      }),
      col.display({
        id: "aggregation",
        header: t("metrics.aggregationType"),
        meta: { width: "13rem" },
        cell: ({ row: { original: m } }) => (
          <span className="flex items-center gap-1.5">
            <span className="text-fg">{t(`metrics.aggregation.${aggregationKey(m)}`)}</span>
            {m.recurring && <Badge tone="violet">{t("metrics.recurring")}</Badge>}
          </span>
        ),
      }),
      col.accessor("plansCount", {
        header: t("metrics.plansCount"),
        meta: { width: "7rem", align: "end" },
      }),
      col.accessor((m) => dateOf(m.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: m } }) => <MetricRowMenu metric={m} />,
      }),
    ],
    [col, t],
  );

  const create = org.can("billable_metrics:create") && (
    <ButtonLink to="/o/$org/billable-metrics/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("metrics.new")}
    </ButtonLink>
  );
  const filtered = !!(q || aggregation || type);

  return (
    <Main>
      <PageHeader title={t("metrics.title")} description={t("metrics.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("metrics.searchPlaceholder")} />
        <FilterSelect
          name="aggregation"
          label={t("metrics.aggregationType")}
          allLabel={t("metrics.allAggregations")}
          options={aggregationKeys.map((k) => ({ value: k, label: t(`metrics.aggregation.${k}`) }))}
        />
        <FilterSelect
          name="type"
          label={t("metrics.type")}
          allLabel={t("metrics.allTypes")}
          options={[
            { value: "metered", label: t("metrics.metered") },
            { value: "recurring", label: t("metrics.recurring") },
          ]}
        />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("metrics.title")}
          columns={columns}
          getRowId={(m) => m.id}
          onRowClick={(m) =>
            navigate({ to: "/o/$org/billable-metrics/$metricId", params: { org: org.id, metricId: m.id } })
          }
          empty={
            filtered ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="billableMetrics"
                title={t("metrics.emptyTitle")}
                description={t("metrics.emptyHint")}
                actions={create}
              />
            )
          }
          {...list.table}
        />
      )}
    </Main>
  );
}
