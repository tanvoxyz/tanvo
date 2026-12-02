// The actions on a coupon, shared by its page and the menu of its row in the
// coupon list.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { type Coupon, CouponService, CouponStatus } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { useDeleteEntry } from "~/components/actions.tsx";
import { useOrg } from "~/lib/org.tsx";

/**
 * The actions on a coupon: edit, the entry its row menu leads with (its page
 * shows a button); items, the rest; and dialogs, what they open. onDeleted
 * runs after the coupon was deleted.
 */
export function useCouponActions(
  c: Coupon,
  { onDeleted }: { onDeleted?: () => unknown } = {},
): { edit: MenuEntry[]; items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const [terminating, setTerminating] = useState(false);
  const terminate = useMutation(CouponService.method.terminateCoupon);
  const del = useMutation(CouponService.method.deleteCoupon);
  const active = c.status !== CouponStatus.TERMINATED;
  const canUpdate = active && org.can("coupons:update");
  const remove = useDeleteEntry({
    allowed: org.can("coupons:delete"),
    title: t("common.deleteTitle", { name: c.name }),
    description: t("coupons.deleteHint"),
    run: () => del.mutateAsync({ couponId: c.id }),
    deleted: t("coupons.deleted"),
    onDeleted,
  });
  const edit: MenuEntry[] = canUpdate
    ? [
        {
          label: t("common.edit"),
          icon: "edit",
          render: <Link to="/o/$org/coupons/$couponId/edit" params={{ org: org.id, couponId: c.id }} />,
        },
      ]
    : [];
  const items: MenuEntry[] = [
    ...(canUpdate
      ? [{ label: t("coupons.terminate"), icon: "stop" as const, onClick: () => setTerminating(true) }]
      : []),
    ...remove.entries,
  ];
  const dialogs = (
    <>
      {terminating && (
        <Confirm
          open
          onOpenChange={setTerminating}
          title={t("coupons.terminateTitle", { name: c.name })}
          description={t("coupons.terminateHint")}
          confirmLabel={t("coupons.terminate")}
          onConfirm={async () => {
            await terminate.mutateAsync({ couponId: c.id });
            await queryClient.invalidateQueries();
            toast(t("coupons.terminated"), { type: "success" });
            setTerminating(false);
          }}
        />
      )}
      {remove.dialog}
    </>
  );
  return { edit, items, dialogs };
}

/** The menu of a coupon's row: edit, terminate and delete. */
export function CouponRowMenu({ coupon }: { coupon: Coupon }) {
  const a = useCouponActions(coupon);
  return <RowMenu items={[...a.edit, "separator", ...a.items]}>{a.dialogs}</RowMenu>;
}
