// Helpers of the contract pages, shared with the customer tab that lists
// contracts.
import { useSuspenseQuery } from "@connectrpc/connect-query";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import {
  type Contract,
  ContractService,
  type ListContractsResponse,
} from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { type ReactNode, useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { CustomerName } from "../invoices/-lib.tsx";
import { PlanName, statusKey } from "../subscriptions/-lib.tsx";
import { ContractRowMenu } from "./-actions.tsx";

const tones: Record<SubscriptionStatus, Tone> = {
  [SubscriptionStatus.UNSPECIFIED]: "neutral",
  [SubscriptionStatus.PENDING]: "info",
  [SubscriptionStatus.INCOMPLETE]: "warning",
  [SubscriptionStatus.ACTIVE]: "success",
  [SubscriptionStatus.TERMINATED]: "neutral",
  [SubscriptionStatus.CANCELED]: "neutral",
};

/** The status views of the contract lists; the API lists active contracts by default. */
export const contractViews = {
  active: "",
  pending: 'status = "pending"',
  terminated: 'status = "terminated"',
  canceled: 'status = "canceled"',
} as const;

/** A status view of the contract lists. */
export type ContractView = keyof typeof contractViews;

/** The search parameter of a contract list view; active is the default. */
export function contractView(v: unknown): ContractView | undefined {
  return typeof v === "string" && v in contractViews && v !== "active" ? (v as ContractView) : undefined;
}

/** The status a closed contract is fetched in; the live one otherwise. */
export function statusOf(view: string | undefined): SubscriptionStatus | undefined {
  if (view === "terminated") return SubscriptionStatus.TERMINATED;
  if (view === "canceled") return SubscriptionStatus.CANCELED;
  return undefined;
}

/** The search parameter that addresses a closed contract. */
export type ClosedView = "terminated" | "canceled";

/** The search parameter that addresses a closed contract; a live one needs none. */
export function closedView(s: SubscriptionStatus): ClosedView | undefined {
  if (s === SubscriptionStatus.TERMINATED) return "terminated";
  if (s === SubscriptionStatus.CANCELED) return "canceled";
  return undefined;
}

/** The badge of a contract's status. */
export function ContractStatusBadge({ status }: { status: SubscriptionStatus }) {
  const t = useT();
  return (
    <Badge tone={tones[status]} dot>
      {t(statusKey(status))}
    </Badge>
  );
}

/** The display name of a contract: its name, else its external ID. */
export const contractName = (c: Pick<Contract, "name" | "externalId">) => c.name || c.externalId;

const rows = (r: ListContractsResponse) => r.contracts;

/** A table of contracts, opening a contract on click. */
export function ContractTable({
  filter,
  search,
  hideCustomer,
  empty,
  label,
}: {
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
    ContractService.method.listContracts,
    { filter: filter || undefined, search: search || undefined },
    rows,
  );
  const col = columnsOf<Contract>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("contracts.contract"),
        meta: { truncate: true },
        cell: ({ row: { original: c } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{contractName(c)}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{c.externalId}</span>
          </span>
        ),
      }),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("contracts.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: c } }) => <CustomerName id={c.customerId} />,
            }),
          ]),
      col.display({
        id: "plan",
        header: t("contracts.plan"),
        meta: { truncate: true },
        cell: ({ row: { original: c } }) =>
          c.planId ? <PlanName id={c.planId} /> : <span className="text-fg-subtle">{t("contracts.noPlan")}</span>,
      }),
      col.display({
        id: "rateCards",
        header: t("contracts.rateCards"),
        meta: { width: "7rem", align: "end" },
        cell: ({ row: { original: c } }) => c.rateCardsCount,
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "9rem" },
        cell: ({ row: { original: c } }) => <ContractStatusBadge status={c.status} />,
      }),
      col.display({
        id: "start",
        header: t("contracts.startedAt"),
        meta: { width: "9rem" },
        cell: ({ row: { original: c } }) => <DateTime value={dateOf(c.startedAt)} />,
      }),
      col.display({
        id: "end",
        header: t("contracts.endedAt"),
        meta: { width: "9rem" },
        cell: ({ row: { original: c } }) =>
          c.endedAt ? <DateTime value={dateOf(c.endedAt)} /> : <span className="text-fg-subtle">—</span>,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: c } }) => <ContractRowMenu contract={c} />,
      }),
    ],
    [col, t, hideCustomer],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={label}
      columns={columns}
      getRowId={(c) => c.id}
      onRowClick={(c) =>
        navigate({
          to: "/o/$org/contracts/$externalId",
          params: { org: org.id, externalId: c.externalId },
          search: { status: closedView(c.status) },
        })
      }
      empty={empty}
      {...list.table}
    />
  );
}

const contractRoute = getRouteApi("/o/$org/contracts/$externalId");

/** The contract of the contract page a tab is in, as its layout loaded it. */
export function useContract(): Contract {
  const { externalId } = contractRoute.useParams();
  const { status } = contractRoute.useSearch();
  return useSuspenseQuery(ContractService.method.getContract, { externalId, status: statusOf(status) }).data.contract!;
}
