// The header of the product catalog pages: products, rate cards and
// categories as tabs, with the pricing units kept in the settings.
import { useT } from "@tanvo/ui/i18n";
import { PageHeader } from "@tanvo/ui/page";
import type { ReactNode } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";

/** The title and tabs of the product catalog, with the page's own actions. */
export function CatalogHeader({ actions }: { actions?: ReactNode }) {
  const t = useT();
  const org = useOrg();
  const params = { org: org.id };
  return (
    <>
      <PageHeader
        title={t("products.title")}
        description={t("products.description")}
        actions={
          <>
            {org.can("pricing_units:read") && (
              <ButtonLink to="/o/$org/settings/invoices/pricing-units" params={params} variant="ghost" icon="coins">
                {t("products.pricingUnits")}
              </ButtonLink>
            )}
            {actions}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/products", params, label: t("products.tabs.products"), exact: true },
          {
            to: "/o/$org/products/rate-cards",
            params,
            label: t("products.tabs.rateCards"),
            hidden: !org.can("rate_cards:read"),
          },
          {
            to: "/o/$org/products/categories",
            params,
            label: t("products.tabs.categories"),
            hidden: !org.can("product_categories:read"),
          },
        ]}
      />
    </>
  );
}
