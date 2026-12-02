// The actions on a billable metric, shared by its page and the menu of its row in
// the metric list.
import { useMutation } from "@connectrpc/connect-query";
import { Link } from "@tanstack/react-router";
import { type BillableMetric, BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import type { ReactNode } from "react";
import { useDeleteEntry } from "~/components/actions.tsx";
import { useOrg } from "~/lib/org.tsx";

/**
 * The actions on a billable metric: edit, the entry its row menu leads with
 * (its page shows a button); items, the rest; and dialogs, what they open.
 * onDeleted runs after the metric was deleted.
 */
export function useMetricActions(
  m: BillableMetric,
  { onDeleted }: { onDeleted?: () => unknown } = {},
): { edit: MenuEntry[]; items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const del = useMutation(BillableMetricService.method.deleteBillableMetric);
  const remove = useDeleteEntry({
    allowed: org.can("billable_metrics:delete"),
    title: t("common.deleteTitle", { name: m.name }),
    description: t("metrics.deleteHint"),
    warning: (m.plansCount > 0 || m.activeSubscriptionsCount > 0) && (
      <Callout tone="warning">
        {t("metrics.deleteUsed", { plans: m.plansCount, subscriptions: m.activeSubscriptionsCount })}
      </Callout>
    ),
    run: () => del.mutateAsync({ billableMetricId: m.id }),
    deleted: t("metrics.deleted"),
    onDeleted,
  });
  const edit: MenuEntry[] = org.can("billable_metrics:update")
    ? [
        {
          label: t("common.edit"),
          icon: "edit",
          render: <Link to="/o/$org/billable-metrics/$metricId/edit" params={{ org: org.id, metricId: m.id }} />,
        },
      ]
    : [];
  const items: MenuEntry[] = [
    ...(org.can("billable_metrics:create")
      ? [
          {
            label: t("common.duplicate"),
            icon: "duplicate" as const,
            render: <Link to="/o/$org/billable-metrics/new" params={{ org: org.id }} search={{ from: m.id }} />,
          },
        ]
      : []),
    ...remove.entries,
  ];
  return { edit, items, dialogs: remove.dialog };
}

/** The menu of a metric's row: edit, duplicate and delete. */
export function MetricRowMenu({ metric }: { metric: BillableMetric }) {
  const a = useMetricActions(metric);
  return <RowMenu items={[...a.edit, "separator", ...a.items]}>{a.dialogs}</RowMenu>;
}
