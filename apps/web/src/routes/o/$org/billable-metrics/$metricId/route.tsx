import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { useMetricActions } from "../-actions.tsx";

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
  const { metricId } = Route.useParams();
  const { data } = useSuspenseQuery(BillableMetricService.method.getBillableMetric, { billableMetricId: metricId });
  const m = data.billableMetric!;
  const { items, dialogs } = useMetricActions(m, {
    onDeleted: () => navigate({ to: "/o/$org/billable-metrics", params: { org: org.id } }),
  });
  const params = { org: org.id, metricId };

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
      {dialogs}
    </Main>
  );
}
