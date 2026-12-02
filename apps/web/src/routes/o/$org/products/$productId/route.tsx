import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { useProductActions } from "../-actions.tsx";
import { productTypeKey } from "../-lib.ts";

export const Route = createFileRoute("/o/$org/products/$productId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, ProductService.method.getProduct, { productId: params.productId }),
  component: ProductLayout,
});

function ProductLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { productId } = Route.useParams();
  const { data } = useSuspenseQuery(ProductService.method.getProduct, { productId });
  const p = data.product!;
  const { startEdit, items, dialogs } = useProductActions(p, {
    onDeleted: () => navigate({ to: "/o/$org/products", params: { org: org.id } }),
  });
  const params = { org: org.id, productId };
  const type = productTypeKey(p.productType);
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/products" params={{ org: org.id }}>
                {t("products.title")}
              </Link>,
              p.name,
            ]}
          />
        }
        avatar={
          <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface-raised text-fg-muted shadow-sm">
            <Icon name="productCatalog" size={22} />
          </span>
        }
        title={p.name}
        badges={<Badge tone={type === "fixed" ? "violet" : "info"}>{t(`products.types.${type}`)}</Badge>}
        description={<CopyValue value={p.code} />}
        actions={
          <>
            {org.can("products:update") && (
              <Button icon="edit" onClick={startEdit}>
                {t("common.edit")}
              </Button>
            )}
            {items.length > 0 && <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/products/$productId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/products/$productId/rate-cards",
            params,
            label: t("products.tabs.rateCards"),
            hidden: !org.can("rate_cards:read"),
          },
          {
            to: "/o/$org/products/$productId/plans",
            params,
            label: t("products.tabs.plans"),
            hidden: !org.can("plans:read"),
          },
          {
            to: "/o/$org/products/$productId/activity",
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
