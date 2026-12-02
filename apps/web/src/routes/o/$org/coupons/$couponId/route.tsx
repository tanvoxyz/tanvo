import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { CouponService, CouponStatus } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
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
import { useCouponActions } from "../-actions.tsx";
import { StatusBadge } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/coupons/$couponId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, CouponService.method.getCoupon, { couponId: params.couponId }),
  component: CouponLayout,
});

function CouponLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { couponId } = Route.useParams();
  const { data } = useSuspenseQuery(CouponService.method.getCoupon, { couponId });
  const c = data.coupon!;
  const { items, dialogs } = useCouponActions(c, {
    onDeleted: () => navigate({ to: "/o/$org/coupons", params: { org: org.id } }),
  });
  const params = { org: org.id, couponId };
  const active = c.status !== CouponStatus.TERMINATED;
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/coupons" params={{ org: org.id }}>
                {t("coupons.title")}
              </Link>,
              c.name,
            ]}
          />
        }
        avatar={
          <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface-raised text-fg-muted shadow-sm">
            <Icon name="coupons" size={22} />
          </span>
        }
        title={c.name}
        badges={<StatusBadge status={c.status} />}
        description={<CopyValue value={c.code} />}
        actions={
          <>
            {active && org.can("coupons:update") && (
              <ButtonLink to="/o/$org/coupons/$couponId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            {items.some((i) => i !== "separator") && (
              <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
            )}
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/coupons/$couponId", params, label: t("common.overview"), exact: true },
          { to: "/o/$org/coupons/$couponId/customers", params, label: t("coupons.tabs.customers") },
          {
            to: "/o/$org/coupons/$couponId/activity",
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
