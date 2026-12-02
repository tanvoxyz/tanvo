import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  type AppliedCoupon,
  CouponFrequency,
  CouponService,
  CouponStatus,
  type ListAppliedCouponsResponse,
} from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { RowMenu } from "@tanvo/ui/menu";
import { DateTime, Money } from "@tanvo/ui/money";
import { Toolbar } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FilterSelect, filterSearch, useFilter } from "../../plans/-kit.tsx";
import { StatusBadge, useFrequency } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/coupons/$couponId/customers")({
  validateSearch: filterSearch(["status"]),
  component: CouponCustomers,
});

const rows = (r: ListAppliedCouponsResponse) => r.appliedCoupons;
const statuses = ["active", "terminated"] as const;

function CouponCustomers() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const frequency = useFrequency();
  const { couponId } = Route.useParams();
  const status = useFilter("status");
  const [terminating, setTerminating] = useState<AppliedCoupon | null>(null);
  const terminate = useMutation(CouponService.method.terminateAppliedCoupon);
  const filter = [
    `coupon_id = "${couponId}"`,
    (statuses as readonly string[]).includes(status) && `status = "${status.toUpperCase()}"`,
  ]
    .filter(Boolean)
    .join(" AND ");
  const list = useList(CouponService.method.listAppliedCoupons, { filter }, rows);
  const canDetach = org.can("coupons:detach");
  const col = columnsOf<AppliedCoupon>();
  const columns = useMemo(
    () => [
      col.accessor("externalCustomerId", {
        header: t("coupons.customer"),
        meta: { truncate: true },
        cell: (c) => <span className="font-mono text-fg">{c.getValue()}</span>,
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "8rem" },
        cell: ({ row: { original: a } }) => <StatusBadge status={a.status} />,
      }),
      col.display({
        id: "remaining",
        header: t("coupons.remaining"),
        meta: { width: "11rem" },
        cell: ({ row: { original: a } }) =>
          a.frequency === CouponFrequency.RECURRING ? (
            t("coupons.invoicesLeft", { count: a.frequencyDurationRemaining })
          ) : a.remainingAmount ? (
            <Money amount={a.remainingAmount.amount} currency={a.remainingAmount.currency} />
          ) : (
            frequency(a)
          ),
      }),
      col.accessor((a) => dateOf(a.createdAt), {
        id: "createdAt",
        header: t("coupons.appliedAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: a } }) => (
          <RowMenu
            items={[
              canDetach &&
                a.status !== CouponStatus.TERMINATED && {
                  label: t("coupons.removeFromCustomer"),
                  icon: "close",
                  danger: true,
                  onClick: () => setTerminating(a),
                },
            ]}
          />
        ),
      }),
    ],
    [col, t, frequency, canDetach],
  );
  return (
    <div className="flex flex-col">
      <Toolbar>
        <FilterSelect
          name="status"
          label={t("common.status")}
          allLabel={t("coupons.allStatuses")}
          options={statuses.map((s) => ({ value: s, label: t(`coupons.status.${s}`) }))}
        />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("coupons.tabs.customers")}
          columns={columns}
          getRowId={(a) => a.id}
          onRowClick={(a) =>
            navigate({ to: "/o/$org/customers/$customerId", params: { org: org.id, customerId: a.customerId } })
          }
          empty={
            <EmptyState
              compact
              icon="customers"
              title={t("coupons.customersEmptyTitle")}
              description={t("coupons.customersEmptyHint")}
            />
          }
          {...list.table}
        />
      )}
      <Confirm
        open={!!terminating}
        onOpenChange={(o) => !o && setTerminating(null)}
        danger
        title={t("coupons.removeTitle")}
        description={t("coupons.removeHint", { customer: terminating?.externalCustomerId ?? "" })}
        confirmLabel={t("common.remove")}
        onConfirm={async () => {
          if (!terminating) return;
          await terminate.mutateAsync({ appliedCouponId: terminating.id });
          await queryClient.invalidateQueries();
          toast(t("coupons.removed"), { type: "success" });
          setTerminating(null);
        }}
      />
    </div>
  );
}
