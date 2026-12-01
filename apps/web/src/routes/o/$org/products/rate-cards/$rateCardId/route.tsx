import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { RateCardService } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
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
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { inAdvance } from "../../-lib.ts";

export const Route = createFileRoute("/o/$org/products/rate-cards/$rateCardId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, RateCardService.method.getRateCard, { rateCardId: params.rateCardId }),
  component: RateCardLayout,
});

function RateCardLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { rateCardId } = Route.useParams();
  const { data } = useSuspenseQuery(RateCardService.method.getRateCard, { rateCardId });
  const c = data.rateCard!;
  const product = useQuery(ProductService.method.getProduct, { productId: c.productId }).data?.product;
  const [deleting, setDeleting] = useState(false);
  const del = useMutation(RateCardService.method.deleteRateCard);
  const params = { org: org.id, rateCardId };
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/products/rate-cards" params={{ org: org.id }}>
                {t("products.tabs.rateCards")}
              </Link>,
              c.name,
            ]}
          />
        }
        avatar={
          <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface-raised text-fg-muted shadow-sm">
            <Icon name="rateCards" size={22} />
          </span>
        }
        title={c.name}
        badges={
          <>
            <Badge>{c.currency}</Badge>
            <Badge tone="info">
              {inAdvance(c.billingTiming) ? t("plans.charges.inAdvance") : t("plans.charges.inArrears")}
            </Badge>
          </>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <CopyValue value={c.code} />
            {product && (
              <Link
                to="/o/$org/products/$productId"
                params={{ org: org.id, productId: product.id }}
                className="hover:underline"
              >
                {product.name}
              </Link>
            )}
          </span>
        }
        actions={
          <>
            {org.can("rate_cards:update") && (
              <ButtonLink to="/o/$org/products/rate-cards/$rateCardId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            {org.can("rate_cards:delete") && (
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
          { to: "/o/$org/products/rate-cards/$rateCardId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/products/rate-cards/$rateCardId/plans",
            params,
            label: t("products.tabs.plans"),
            hidden: !org.can("plans:read"),
          },
          {
            to: "/o/$org/products/rate-cards/$rateCardId/activity",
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
        title={t("common.deleteTitle", { name: c.name })}
        description={t("products.rateCards.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ rateCardId: c.id });
          await queryClient.invalidateQueries();
          toast(t("products.rateCards.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/products/rate-cards", params: { org: org.id } });
        }}
      />
    </Main>
  );
}
