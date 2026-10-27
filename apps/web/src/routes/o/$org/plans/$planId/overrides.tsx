import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type ListPlansResponse, type Plan, PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { DateTime, Money } from "@tanvo/ui/money";
import { useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";

export const Route = createFileRoute("/o/$org/plans/$planId/overrides")({
  component: PlanOverrides,
});

const rows = (r: ListPlansResponse) => r.plans;

// The child plans that override this plan for one subscription each.
function PlanOverrides() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { planId } = Route.useParams();
  const list = useList(PlanService.method.listPlans, { filter: `parent_id = "${planId}"` }, rows);
  const col = columnsOf<Plan>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: p } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{p.name}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{p.code}</span>
          </span>
        ),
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
  return (
    <div className="flex flex-col gap-4 py-4">
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("plans.tabs.overrides")}
          columns={columns}
          getRowId={(p) => p.id}
          onRowClick={(p) => navigate({ to: "/o/$org/plans/$planId", params: { org: org.id, planId: p.id } })}
          empty={
            <EmptyState
              compact
              icon="plans"
              title={t("plans.overrides.emptyTitle")}
              description={t("plans.overrides.emptyHint")}
            />
          }
          {...list.table}
        />
      )}
    </div>
  );
}
