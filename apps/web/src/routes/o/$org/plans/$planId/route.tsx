import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { PlanService, PlanStatus } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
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
  const queryClient = useQueryClient();
  const { planId } = Route.useParams();
  const { data } = useSuspenseQuery(PlanService.method.getPlan, { planId });
  const p = data.plan!;
  const parent = useQuery(PlanService.method.getPlan, { planId: p.parentId }, { enabled: !!p.parentId }).data?.plan;
  const [deleting, setDeleting] = useState(false);
  const del = useMutation(PlanService.method.deletePlan);
  const params = { org: org.id, planId };
  const deletable = p.status === PlanStatus.ACTIVE;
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
    ...(org.can("plans:delete") && deletable
      ? ([
          "separator",
          { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(true) },
        ] as MenuEntry[])
      : []),
  ];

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
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        danger
        title={t("common.deleteTitle", { name: p.name })}
        description={t("plans.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ planId: p.id });
          await queryClient.invalidateQueries();
          toast(t("plans.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/plans", params: { org: org.id } });
        }}
      >
        {p.activeSubscriptionsCount > 0 && (
          <Callout tone="warning">{t("plans.deleteSubscriptions", { count: p.activeSubscriptionsCount })}</Callout>
        )}
      </Confirm>
    </Main>
  );
}
