// The analytics area: its header, the tabs of the reports and, when the
// analytics service does not answer, why the reports are the core ones.
import { createFileRoute, Outlet } from "@tanstack/react-router";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { LinkTabs } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { analyticsSearch, useDataApi } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/analytics")({
  validateSearch: analyticsSearch,
  component: AnalyticsLayout,
});

function AnalyticsLayout() {
  const t = useT();
  const org = useOrg();
  const state = useDataApi();
  const params = { org: org.id };
  if (!org.can("analytics:read") && !org.can("data_api:read"))
    return (
      <Main>
        <PageHeader title={t("analytics.title")} />
        <EmptyState icon="lock" title={t("common.forbidden")} description={t("common.forbiddenHint")} />
      </Main>
    );
  return (
    <Main>
      <PageHeader title={t("analytics.title")} description={t("analytics.description")} />
      <LinkTabs
        tabs={[
          { to: "/o/$org/analytics", params, search: true, exact: true, label: t("analytics.tabRevenue") },
          { to: "/o/$org/analytics/mrr", params, search: true, label: t("analytics.tabMrr") },
          { to: "/o/$org/analytics/usage", params, search: true, label: t("analytics.tabUsage") },
          { to: "/o/$org/analytics/realtime", params, search: true, label: t("analytics.tabRealtime") },
          { to: "/o/$org/analytics/prepaid-credits", params, search: true, label: t("analytics.tabPrepaidCredits") },
          { to: "/o/$org/analytics/invoices", params, search: true, label: t("analytics.tabInvoices") },
          {
            to: "/o/$org/analytics/revenue-recognition",
            params,
            search: true,
            label: t("analytics.tabRevenueRecognition"),
          },
        ]}
      />
      <div className="flex flex-col gap-5 px-6 pt-5 pb-10">
        {(state === "unavailable" || state === "forbidden") && (
          <Callout
            tone="info"
            title={t(state === "forbidden" ? "analytics.forbiddenTitle" : "analytics.unavailableTitle")}
          >
            {t(state === "forbidden" ? "analytics.forbiddenHint" : "analytics.unavailableHint")}
          </Callout>
        )}
        <Outlet />
      </div>
    </Main>
  );
}
