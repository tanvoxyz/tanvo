import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type ListPlansResponse, type Plan, PlanService, PlanStatus } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Interval } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime, Money } from "@tanvo/ui/money";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FilterSelect, filterSearch, useFilter } from "./-kit.tsx";
import { intervalKey, intervalKeys } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/plans/")({
  validateSearch: filterSearch(["interval"]),
  component: Plans,
});

const rows = (r: ListPlansResponse) => r.plans;

const intervalName: Record<string, string> = {
  weekly: Interval[Interval.WEEKLY],
  monthly: Interval[Interval.MONTHLY],
  quarterly: Interval[Interval.QUARTERLY],
  semiannual: Interval[Interval.SEMIANNUAL],
  yearly: Interval[Interval.YEARLY],
};

function Plans() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const interval = useFilter("interval");
  const filter = interval && intervalName[interval] ? `interval = "${intervalName[interval]}"` : "";
  const list = useList(PlanService.method.listPlans, { search: q, filter }, rows);
  const col = columnsOf<Plan>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: p } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-fill text-fg-muted">
              <Icon name="plans" size={16} />
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="flex items-center gap-1.5">
                <span className="truncate font-medium text-fg">{p.name}</span>
                {p.status === PlanStatus.PENDING_DELETION && <Badge tone="warning">{t("plans.pendingDeletion")}</Badge>}
              </span>
              <span className="truncate font-mono text-caption text-fg-subtle">{p.code}</span>
            </span>
          </span>
        ),
      }),
      col.display({
        id: "interval",
        header: t("plans.interval"),
        meta: { width: "9rem" },
        cell: ({ row: { original: p } }) => t(`plans.intervals.${intervalKey(p.interval)}`),
      }),
      col.display({
        id: "amount",
        header: t("plans.feeAmount"),
        meta: { width: "10rem", align: "end" },
        cell: ({ row: { original: p } }) => <Money amount={p.amount?.amount} currency={p.amount?.currency ?? ""} />,
      }),
      col.accessor("activeSubscriptionsCount", {
        header: t("plans.activeSubscriptions"),
        meta: { width: "9rem", align: "end" },
      }),
      col.accessor((p) => dateOf(p.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
    ],
    [col, t],
  );

  const create = org.can("plans:create") && (
    <ButtonLink to="/o/$org/plans/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("plans.new")}
    </ButtonLink>
  );
  const filtered = !!(q || interval);

  return (
    <Main>
      <PageHeader title={t("plans.title")} description={t("plans.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("plans.searchPlaceholder")} />
        <FilterSelect
          name="interval"
          label={t("plans.interval")}
          allLabel={t("plans.allIntervals")}
          options={intervalKeys.map((k) => ({ value: k, label: t(`plans.intervals.${k}`) }))}
        />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("plans.title")}
          columns={columns}
          getRowId={(p) => p.id}
          onRowClick={(p) => navigate({ to: "/o/$org/plans/$planId", params: { org: org.id, planId: p.id } })}
          empty={
            filtered ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="plans"
                title={t("plans.emptyTitle")}
                description={t("plans.emptyHint")}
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
