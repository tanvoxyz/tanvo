import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  type ListSubscriptionsResponse,
  type Subscription,
  SubscriptionService,
  SubscriptionStatus,
} from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { Toolbar } from "@tanvo/ui/page";
import { useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumKey } from "~/lib/proto.ts";
import { SubscriptionRowMenu } from "../../subscriptions/-actions.tsx";
import { FilterSelect, filterSearch, useFilter } from "../-kit.tsx";

export const Route = createFileRoute("/o/$org/plans/$planId/subscriptions")({
  validateSearch: filterSearch(["status"]),
  component: PlanSubscriptions,
});

const rows = (r: ListSubscriptionsResponse) => r.subscriptions;

const statusKeys = ["active", "pending", "incomplete", "terminated", "canceled"] as const;
const statusTone: Record<string, Tone> = {
  active: "success",
  pending: "info",
  incomplete: "warning",
  terminated: "neutral",
  canceled: "neutral",
};

function PlanSubscriptions() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { planId } = Route.useParams();
  const status = useFilter("status");
  const filter = [
    `plan_id = "${planId}"`,
    (statusKeys as readonly string[]).includes(status) && `status = "${status.toUpperCase()}"`,
  ]
    .filter(Boolean)
    .join(" AND ");
  const list = useList(SubscriptionService.method.listSubscriptions, { filter }, rows);
  const col = columnsOf<Subscription>();
  const columns = useMemo(
    () => [
      col.display({
        id: "subscription",
        header: t("plans.subscriptions.subscription"),
        cell: ({ row: { original: s } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{s.name || s.externalId}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{s.externalId}</span>
          </span>
        ),
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "9rem" },
        cell: ({ row: { original: s } }) => {
          const k = enumKey(SubscriptionStatus, s.status);
          return (
            <Badge tone={statusTone[k] ?? "neutral"} dot>
              {t(`plans.subscriptions.status.${k as (typeof statusKeys)[number]}`)}
            </Badge>
          );
        },
      }),
      col.display({
        id: "override",
        header: t("plans.override"),
        meta: { width: "8rem" },
        cell: ({ row: { original: s } }) =>
          s.parentPlanId ? <Badge tone="violet">{t("plans.override")}</Badge> : null,
      }),
      col.accessor((s) => dateOf(s.startedAt ?? s.subscriptionAt), {
        id: "startedAt",
        header: t("plans.subscriptions.startedAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: s } }) => <SubscriptionRowMenu subscription={s} />,
      }),
    ],
    [col, t],
  );
  return (
    <div className="flex flex-col gap-4 py-4">
      <Toolbar>
        <FilterSelect
          name="status"
          label={t("common.status")}
          allLabel={t("plans.subscriptions.allStatuses")}
          options={statusKeys.map((k) => ({ value: k, label: t(`plans.subscriptions.status.${k}`) }))}
        />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("plans.tabs.subscriptions")}
          columns={columns}
          getRowId={(s) => s.id}
          onRowClick={(s) =>
            navigate({ to: "/o/$org/customers/$customerId", params: { org: org.id, customerId: s.customerId } })
          }
          empty={
            <EmptyState
              compact
              icon="subscriptions"
              title={t("plans.subscriptions.emptyTitle")}
              description={t("plans.subscriptions.emptyHint")}
            />
          }
          {...list.table}
        />
      )}
    </div>
  );
}
