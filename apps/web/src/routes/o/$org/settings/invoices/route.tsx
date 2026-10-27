import { createFileRoute, Outlet } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { LinkTabs } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";

export const Route = createFileRoute("/o/$org/settings/invoices")({
  component: InvoiceSettings,
});

function InvoiceSettings() {
  const t = useT();
  const org = useOrg();
  const params = { org: org.id };
  return (
    <Main>
      <PageHeader title={t("settings.invoices")} description={t("settings.invoicesHint")} />
      <LinkTabs
        tabs={[
          { to: "/o/$org/settings/invoices", params, label: t("settings.customSections"), exact: true },
          {
            to: "/o/$org/settings/invoices/pricing-units",
            params,
            label: t("settings.pricingUnits"),
            hidden: !org.can("pricing_units:read"),
          },
        ]}
      />
      <Outlet />
    </Main>
  );
}
