import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Menu } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { productTypeKey } from "../-lib.ts";
import { ProductSheet } from "../-product-form.tsx";

export const Route = createFileRoute("/o/$org/products/$productId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, ProductService.method.getProduct, { productId: params.productId }),
  component: ProductLayout,
});

function ProductLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { productId } = Route.useParams();
  const { data } = useSuspenseQuery(ProductService.method.getProduct, { productId });
  const p = data.product!;
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const del = useMutation(ProductService.method.deleteProduct);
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
              <Button icon="edit" onClick={() => setEditing(true)}>
                {t("common.edit")}
              </Button>
            )}
            {org.can("products:delete") && (
              <Menu
                trigger={<Button icon="more" aria-label={t("common.more")} />}
                items={[{ label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(true) }]}
              />
            )}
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
      {editing && <ProductSheet product={p} onClose={() => setEditing(false)} />}
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        danger
        title={t("common.deleteTitle", { name: p.name })}
        description={t("products.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ productId: p.id });
          await queryClient.invalidateQueries();
          toast(t("products.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/products", params: { org: org.id } });
        }}
      />
    </Main>
  );
}
