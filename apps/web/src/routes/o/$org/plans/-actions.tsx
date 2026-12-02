// The actions on a plan, shared by its page and the menu of its row in
// the plan tables.
import { useMutation } from "@connectrpc/connect-query";
import { Link } from "@tanstack/react-router";
import { type Plan, PlanService, PlanStatus } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import type { ReactNode } from "react";
import { useDeleteEntry } from "~/components/actions.tsx";
import { useOrg } from "~/lib/org.tsx";

/**
 * The actions on a plan: edit, the entry its row menu leads with (its page
 * shows a button); items, the rest; and dialogs, what they open. onDeleted
 * runs after the plan was deleted.
 */
export function usePlanActions(
  p: Plan,
  { onDeleted }: { onDeleted?: () => unknown } = {},
): { edit: MenuEntry[]; items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const del = useMutation(PlanService.method.deletePlan);
  const live = p.status === PlanStatus.ACTIVE;
  const remove = useDeleteEntry({
    allowed: org.can("plans:delete") && live,
    title: t("common.deleteTitle", { name: p.name }),
    description: t("plans.deleteHint"),
    warning: p.activeSubscriptionsCount > 0 && (
      <Callout tone="warning">{t("plans.deleteSubscriptions", { count: p.activeSubscriptionsCount })}</Callout>
    ),
    run: () => del.mutateAsync({ planId: p.id }),
    deleted: t("plans.deleted"),
    onDeleted,
  });
  const edit: MenuEntry[] =
    org.can("plans:update") && live
      ? [
          {
            label: t("common.edit"),
            icon: "edit",
            render: <Link to="/o/$org/plans/$planId/edit" params={{ org: org.id, planId: p.id }} />,
          },
        ]
      : [];
  const items: MenuEntry[] = [
    ...(org.can("plans:create") && !p.parentId
      ? [
          {
            label: t("common.duplicate"),
            icon: "duplicate" as const,
            render: <Link to="/o/$org/plans/new" params={{ org: org.id }} search={{ from: p.id }} />,
          },
        ]
      : []),
    ...remove.entries,
  ];
  return { edit, items, dialogs: remove.dialog };
}

/** The menu of a plan's row: edit, duplicate and delete. */
export function PlanRowMenu({ plan }: { plan: Plan }) {
  const a = usePlanActions(plan);
  return <RowMenu items={[...a.edit, "separator", ...a.items]}>{a.dialogs}</RowMenu>;
}
