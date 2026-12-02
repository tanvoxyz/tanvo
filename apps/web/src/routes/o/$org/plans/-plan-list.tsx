// The table of plans, shared by the plans page and the plans of a product
// or rate card.
import { useNavigate } from "@tanstack/react-router";
import { type ListPlansResponse, type Plan, PlanService, PlanStatus } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime, Money } from "@tanvo/ui/money";
import { type ReactNode, useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { PlanRowMenu } from "./-actions.tsx";
import { intervalKey } from "./-lib.ts";

const rows = (r: ListPlansResponse) => r.plans;

/** The plans of the filter and search, linking to their pages. */
export function PlanTable({
  filter,
  search,
  filtered,
  empty,
  emptyHint,
}: {
  filter: string;
  search?: string;
  filtered: boolean;
  /** The actions of the empty state. */
  empty?: ReactNode;
  /** The description of the empty state; the plans page's by default. */
  emptyHint?: string;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const list = useList(PlanService.method.listPlans, { search, filter }, rows);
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
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: p } }) => <PlanRowMenu plan={p} />,
      }),
    ],
    [col, t],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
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
            description={emptyHint ?? t("plans.emptyHint")}
            actions={empty}
          />
        )
      }
      {...list.table}
    />
  );
}
