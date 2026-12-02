// Helpers of the subscription pages, shared with the customer tabs that
// list subscriptions.
import { useQuery } from "@connectrpc/connect-query";
import { useNavigate } from "@tanstack/react-router";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Interval } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import {
  type ListSubscriptionsResponse,
  type Subscription,
  SubscriptionService,
  SubscriptionStatus,
} from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { LoadingValue } from "@tanvo/ui/loader";
import { DateTime } from "@tanvo/ui/money";
import { type ReactNode, useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumKey } from "~/lib/proto.ts";
import { nextBilling } from "~/lib/subscription.ts";
import { CustomerName } from "../invoices/-lib.tsx";
import { SubscriptionRowMenu } from "./-actions.tsx";

const tones: Record<SubscriptionStatus, Tone> = {
  [SubscriptionStatus.UNSPECIFIED]: "neutral",
  [SubscriptionStatus.PENDING]: "info",
  [SubscriptionStatus.INCOMPLETE]: "warning",
  [SubscriptionStatus.ACTIVE]: "success",
  [SubscriptionStatus.TERMINATED]: "neutral",
  [SubscriptionStatus.CANCELED]: "neutral",
};

/** The label of a subscription status. */
export const statusKey = (s: SubscriptionStatus) =>
  `subscriptions.status.${enumKey(SubscriptionStatus, s)}` as MessageKey;

/** The label of a billing interval. */
export const intervalKey = (i: Interval) => `subscriptions.interval.${enumKey(Interval, i)}` as MessageKey;

/** The badge of a subscription's status. */
export function SubscriptionStatusBadge({ s }: { s: Pick<Subscription, "status" | "downgradePlanId"> }) {
  const t = useT();
  return (
    <span className="inline-flex items-center gap-1.5">
      <Badge tone={tones[s.status]} dot>
        {t(statusKey(s.status))}
      </Badge>
      {s.downgradePlanId && <Badge tone="warning">{t("subscriptions.downgradeScheduled")}</Badge>}
    </span>
  );
}

/** The name of a plan, fetched by its ID. */
export function PlanName({ id, code }: { id: string; code?: boolean }) {
  const q = useQuery(PlanService.method.getPlan, { planId: id }, { enabled: !!id });
  if (!id) return <span className="text-fg-subtle">—</span>;
  if (q.isPending) return <LoadingValue />;
  const p = q.data?.plan;
  if (!p) return <>{id.slice(0, 8)}</>;
  return code ? (
    <span className="flex min-w-0 flex-col">
      <span className="truncate">{p.name}</span>
      <span className="truncate font-mono text-caption text-fg-subtle">{p.code}</span>
    </span>
  ) : (
    p.name
  );
}

/** The display name of a subscription: its name, else its external ID. */
export const subscriptionName = (s: Pick<Subscription, "name" | "externalId">) => s.name || s.externalId;

const rows = (r: ListSubscriptionsResponse) => r.subscriptions;

/** A table of subscriptions, opening a subscription on click. */
export function SubscriptionTable({
  customerId,
  filter,
  search,
  hideCustomer,
  empty,
  label,
}: {
  customerId?: string;
  filter?: string;
  search?: string;
  hideCustomer?: boolean;
  empty: ReactNode;
  label: string;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const list = useList(
    SubscriptionService.method.listSubscriptions,
    { customerId: customerId || undefined, filter: filter || undefined, search: search || undefined },
    rows,
  );
  const col = columnsOf<Subscription>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("subscriptions.subscription"),
        meta: { truncate: true },
        cell: ({ row: { original: s } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{subscriptionName(s)}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{s.externalId}</span>
          </span>
        ),
      }),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("subscriptions.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: s } }) => <CustomerName id={s.customerId} />,
            }),
          ]),
      col.display({
        id: "plan",
        header: t("subscriptions.plan"),
        meta: { truncate: true },
        cell: ({ row: { original: s } }) => <PlanName id={s.planId} />,
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "10rem" },
        cell: ({ row: { original: s } }) => <SubscriptionStatusBadge s={s} />,
      }),
      col.display({
        id: "start",
        header: t("subscriptions.startedAt"),
        meta: { width: "9rem" },
        cell: ({ row: { original: s } }) => <DateTime value={dateOf(s.startedAt ?? s.subscriptionAt)} />,
      }),
      col.display({
        id: "next",
        header: t("subscriptions.nextBilling"),
        meta: { width: "9rem" },
        cell: ({ row: { original: s } }) => <DateTime value={nextBilling(s)} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: s } }) => <SubscriptionRowMenu subscription={s} />,
      }),
    ],
    [col, t, hideCustomer],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={label}
      columns={columns}
      getRowId={(s) => s.id}
      onRowClick={(s) =>
        navigate({ to: "/o/$org/subscriptions/$subscriptionId", params: { org: org.id, subscriptionId: s.id } })
      }
      empty={empty}
      {...list.table}
    />
  );
}
