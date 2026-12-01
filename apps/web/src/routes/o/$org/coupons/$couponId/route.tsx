import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { CouponService, CouponStatus } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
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
  const queryClient = useQueryClient();
  const { couponId } = Route.useParams();
  const { data } = useSuspenseQuery(CouponService.method.getCoupon, { couponId });
  const c = data.coupon!;
  const [action, setAction] = useState<"terminate" | "delete" | null>(null);
  const terminate = useMutation(CouponService.method.terminateCoupon);
  const del = useMutation(CouponService.method.deleteCoupon);
  const params = { org: org.id, couponId };
  const active = c.status !== CouponStatus.TERMINATED;
  const canTerminate = active && org.can("coupons:update");
  const items: MenuEntry[] = [
    ...(canTerminate
      ? [{ label: t("coupons.terminate"), icon: "stop" as const, onClick: () => setAction("terminate") }]
      : []),
    ...(org.can("coupons:delete")
      ? ([
          ...(canTerminate ? ["separator"] : []),
          { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setAction("delete") },
        ] as MenuEntry[])
      : []),
  ];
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
      <Confirm
        open={action === "terminate"}
        onOpenChange={(o) => !o && setAction(null)}
        title={t("coupons.terminateTitle", { name: c.name })}
        description={t("coupons.terminateHint")}
        confirmLabel={t("coupons.terminate")}
        onConfirm={async () => {
          await terminate.mutateAsync({ couponId: c.id });
          await queryClient.invalidateQueries();
          toast(t("coupons.terminated"), { type: "success" });
          setAction(null);
        }}
      />
      <Confirm
        open={action === "delete"}
        onOpenChange={(o) => !o && setAction(null)}
        danger
        title={t("common.deleteTitle", { name: c.name })}
        description={t("coupons.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ couponId: c.id });
          await queryClient.invalidateQueries();
          toast(t("coupons.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/coupons", params: { org: org.id } });
        }}
      />
    </Main>
  );
}
