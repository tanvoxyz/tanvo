import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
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
import { dateOf } from "~/lib/proto.ts";

export const Route = createFileRoute("/o/$org/billable-metrics/$metricId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, BillableMetricService.method.getBillableMetric, {
      billableMetricId: params.metricId,
    }),
  component: MetricLayout,
});

function MetricLayout() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { metricId } = Route.useParams();
  const { data } = useSuspenseQuery(BillableMetricService.method.getBillableMetric, { billableMetricId: metricId });
  const m = data.billableMetric!;
  const [deleting, setDeleting] = useState(false);
  const del = useMutation(BillableMetricService.method.deleteBillableMetric);
  const params = { org: org.id, metricId };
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
    ...(org.can("billable_metrics:delete")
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
              <Link key="list" to="/o/$org/billable-metrics" params={{ org: org.id }}>
                {t("metrics.title")}
              </Link>,
              m.name,
            ]}
          />
        }
        avatar={
          <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface-raised text-fg-muted shadow-sm">
            <Icon name="billableMetrics" size={22} />
          </span>
        }
        title={m.name}
        badges={
          m.recurring ? <Badge tone="violet">{t("metrics.recurring")}</Badge> : <Badge>{t("metrics.metered")}</Badge>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <CopyValue value={m.code} />
            {m.createdAt && <span>{t("metrics.createdOn", { date: f.date(dateOf(m.createdAt)!) })}</span>}
          </span>
        }
        actions={
          <>
            {org.can("billable_metrics:update") && (
              <ButtonLink to="/o/$org/billable-metrics/$metricId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            {items.length > 0 && <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/billable-metrics/$metricId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/billable-metrics/$metricId/activity",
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
        title={t("common.deleteTitle", { name: m.name })}
        description={t("metrics.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ billableMetricId: m.id });
          await queryClient.invalidateQueries();
          toast(t("metrics.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/billable-metrics", params: { org: org.id } });
        }}
      >
        {(m.plansCount > 0 || m.activeSubscriptionsCount > 0) && (
          <Callout tone="warning">
            {t("metrics.deleteUsed", { plans: m.plansCount, subscriptions: m.activeSubscriptionsCount })}
          </Callout>
        )}
      </Confirm>
    </Main>
  );
}
