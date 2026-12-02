import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { PlanService, PlanStatus } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { usePlanActions } from "../-actions.tsx";
import { intervalKey } from "../-lib.ts";

export const Route = createFileRoute("/o/$org/plans/$planId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, PlanService.method.getPlan, { planId: params.planId }),
  component: PlanLayout,
});

function PlanLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { planId } = Route.useParams();
  const { data } = useSuspenseQuery(PlanService.method.getPlan, { planId });
  const p = data.plan!;
  const parent = useQuery(PlanService.method.getPlan, { planId: p.parentId }, { enabled: !!p.parentId }).data?.plan;
  const { items, dialogs } = usePlanActions(p, {
    onDeleted: () => navigate({ to: "/o/$org/plans", params: { org: org.id } }),
  });
  const params = { org: org.id, planId };
  const deletable = p.status === PlanStatus.ACTIVE;

  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/plans" params={{ org: org.id }}>
                {t("plans.title")}
              </Link>,
              ...(parent
                ? [
                    <Link key="parent" to="/o/$org/plans/$planId" params={{ org: org.id, planId: parent.id }}>
                      {parent.name}
                    </Link>,
                  ]
                : []),
              p.name,
            ]}
          />
        }
        avatar={
          <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface-raised text-fg-muted shadow-sm">
            <Icon name="plans" size={22} />
          </span>
        }
        title={p.name}
        badges={
          <>
            <Badge>{t(`plans.intervals.${intervalKey(p.interval)}`)}</Badge>
            {p.parentId && <Badge tone="violet">{t("plans.override")}</Badge>}
            {p.status === PlanStatus.PENDING_DELETION && <Badge tone="warning">{t("plans.pendingDeletion")}</Badge>}
          </>
        }
        description={<CopyValue value={p.code} />}
        actions={
          <>
            {org.can("plans:update") && deletable && (
              <ButtonLink to="/o/$org/plans/$planId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            {items.length > 0 && <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/plans/$planId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/plans/$planId/subscriptions",
            params,
            label: t("plans.tabs.subscriptions"),
            count: p.activeSubscriptionsCount,
          },
          { to: "/o/$org/plans/$planId/overrides", params, label: t("plans.tabs.overrides"), hidden: !!p.parentId },
          { to: "/o/$org/plans/$planId/rate-cards", params, label: t("plans.tabs.rateCards") },
          {
            to: "/o/$org/plans/$planId/activity",
            params,
            label: t("plans.activity.title"),
            hidden: !org.can("audit_logs:read"),
          },
        ]}
      />
      <Outlet />
      {dialogs}
    </Main>
  );
}
