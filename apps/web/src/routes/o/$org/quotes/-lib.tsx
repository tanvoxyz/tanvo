// Helpers of the quote pages: statuses, the tables of quotes, order forms
// and orders, shared with the customer tabs, and the names of the objects
// a row points to, and the downloads of the quotes' and order forms' PDFs.
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { MemberService } from "@tanvo/proto/tanvo/access/v1/member_pb";
import {
  ExecutionMode,
  type ListOrderFormsResponse,
  type ListOrdersResponse,
  type ListQuotesResponse,
  type Order,
  type OrderForm,
  OrderFormService,
  OrderFormStatus,
  OrderFormVoidReason,
  OrderService,
  OrderStatus,
  OrderType,
  type Quote,
  QuoteService,
  QuoteVersionStatus,
  QuoteVersionVoidReason,
} from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import type { ComboboxItem } from "@tanvo/ui/combobox";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { LoadingValue } from "@tanvo/ui/loader";
import { DateTime } from "@tanvo/ui/money";
import { type ReactNode, useMemo } from "react";
import { LinkTabs, QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumKey } from "~/lib/proto.ts";
import { CustomerName } from "../invoices/-lib.tsx";
import { subscriptionName } from "../subscriptions/-lib.tsx";
import { QuoteRowMenu } from "./-dialogs.tsx";

/** The label of an order type. */
export const orderTypeKey = (v: OrderType) => `quotes.orderType.${enumKey(OrderType, v)}` as MessageKey;

/** The description of an order type. */
export const orderTypeHintKey = (v: OrderType) => `quotes.orderTypeHint.${enumKey(OrderType, v)}` as MessageKey;

/** The label of an execution mode. */
export const executionModeKey = (v: ExecutionMode) => `quotes.executionMode.${enumKey(ExecutionMode, v)}` as MessageKey;

/** The label of the reason a version was voided. */
export const versionVoidReasonKey = (v: QuoteVersionVoidReason) =>
  `quotes.versionVoidReason.${enumKey(QuoteVersionVoidReason, v)}` as MessageKey;

/** The label of the reason an order form was voided. */
export const orderFormVoidReasonKey = (v: OrderFormVoidReason) =>
  `quotes.orderFormVoidReason.${enumKey(OrderFormVoidReason, v)}` as MessageKey;

const versionTones: Record<QuoteVersionStatus, Tone> = {
  [QuoteVersionStatus.UNSPECIFIED]: "neutral",
  [QuoteVersionStatus.DRAFT]: "info",
  [QuoteVersionStatus.APPROVED]: "success",
  [QuoteVersionStatus.VOIDED]: "neutral",
};

/** The badge of a quote version's status. */
export function VersionStatusBadge({ status }: { status: QuoteVersionStatus | undefined }) {
  const t = useT();
  const s = status ?? QuoteVersionStatus.UNSPECIFIED;
  return (
    <Badge tone={versionTones[s]} dot>
      {t(`quotes.status.${enumKey(QuoteVersionStatus, s)}` as MessageKey)}
    </Badge>
  );
}

const orderFormTones: Record<OrderFormStatus, Tone> = {
  [OrderFormStatus.UNSPECIFIED]: "neutral",
  [OrderFormStatus.GENERATED]: "info",
  [OrderFormStatus.SIGNED]: "success",
  [OrderFormStatus.EXPIRED]: "warning",
  [OrderFormStatus.VOIDED]: "neutral",
};

/** The badge of an order form's status. */
export function OrderFormStatusBadge({ status }: { status: OrderFormStatus }) {
  const t = useT();
  return (
    <Badge tone={orderFormTones[status]} dot>
      {t(`quotes.orderFormStatus.${enumKey(OrderFormStatus, status)}` as MessageKey)}
    </Badge>
  );
}

const orderTones: Record<OrderStatus, Tone> = {
  [OrderStatus.UNSPECIFIED]: "neutral",
  [OrderStatus.CREATED]: "info",
  [OrderStatus.EXECUTED]: "success",
  [OrderStatus.FAILED]: "danger",
};

/** The badge of an order's status. */
export function OrderStatusBadge({ status }: { status: OrderStatus }) {
  const t = useT();
  return (
    <Badge tone={orderTones[status]} dot>
      {t(`quotes.orderStatus.${enumKey(OrderStatus, status)}` as MessageKey)}
    </Badge>
  );
}

/** The tabs of the quotes area: quotes, order forms and orders. */
export function QuotesTabs() {
  const t = useT();
  const org = useOrg();
  const params = { org: org.id };
  return (
    <LinkTabs
      tabs={[
        { to: "/o/$org/quotes", params, label: t("quotes.tabQuotes"), exact: true },
        {
          to: "/o/$org/quotes/order-forms",
          params,
          label: t("quotes.tabOrderForms"),
          exact: true,
          hidden: !org.can("order_forms:read"),
        },
        {
          to: "/o/$org/quotes/orders",
          params,
          label: t("quotes.tabOrders"),
          exact: true,
          hidden: !org.can("orders:read"),
        },
      ]}
    />
  );
}

/** A quote's number with a version: Q-0001 · v2. */
export const versionLabel = (number: string, version: number) => (version ? `${number} · v${version}` : number);

/** The number of a quote and version: the quote number when given (order forms and orders carry it), else fetched. */
export function QuoteRef({ quoteId, versionId, number }: { quoteId: string; versionId?: string; number?: string }) {
  const q = useQuery(QuoteService.method.getQuote, { quoteId }, { enabled: !!quoteId && !number });
  const v = useQuery(
    QuoteService.method.getQuoteVersion,
    { quoteId, versionId: versionId ?? "" },
    { enabled: !!quoteId && !!versionId },
  );
  if (!quoteId) return <span className="text-fg-subtle">—</span>;
  const n = number || q.data?.quote?.number;
  if (!n && q.isPending) return <LoadingValue />;
  return <span className="font-mono">{versionLabel(n ?? quoteId.slice(0, 8), v.data?.version?.version ?? 0)}</span>;
}

/** The number of an order form, fetched by its ID. */
export function OrderFormRef({ id }: { id: string }) {
  const q = useQuery(OrderFormService.method.getOrderForm, { orderFormId: id }, { enabled: !!id });
  if (!id) return <span className="text-fg-subtle">—</span>;
  if (q.isPending) return <LoadingValue />;
  return <span className="font-mono">{q.data?.orderForm?.number ?? id.slice(0, 8)}</span>;
}

/** The organization's members, as items of a picker, when the member may list them. */
export function useMembers(): { items: ComboboxItem[]; loading: boolean; allowed: boolean } {
  const org = useOrg();
  const allowed = org.can("organization:members:read");
  const q = useQuery(MemberService.method.listMemberships, { pageSize: 1000 }, { enabled: allowed });
  const items = useMemo(
    () =>
      (q.data?.memberships ?? []).map((m) => ({
        value: m.id,
        label: m.user?.name || m.user?.email || m.id,
        hint: m.user?.name ? m.user.email : undefined,
      })),
    [q.data],
  );
  return { items, loading: allowed && q.isPending, allowed };
}

/** The owners of a quote, as chips. */
export function Owners({ ids }: { ids: readonly string[] }) {
  const t = useT();
  const members = useMembers();
  if (ids.length === 0) return <span className="text-fg-subtle">—</span>;
  if (!members.allowed) return <>{t("quotes.ownersCount", { count: ids.length })}</>;
  if (members.loading) return <LoadingValue />;
  return (
    <span className="flex flex-wrap gap-1.5">
      {ids.map((id) => (
        <Badge key={id}>{members.items.find((m) => m.value === id)?.label ?? id.slice(0, 8)}</Badge>
      ))}
    </span>
  );
}

const quoteRows = (r: ListQuotesResponse) => r.quotes;

/** The quotes matching a filter, newest first; a click opens one. */
export function QuoteTable({
  filter,
  search,
  hideCustomer,
  empty,
  label,
}: {
  filter?: string;
  /** Keeps the quotes whose number or customer contains it. */
  search?: string;
  hideCustomer?: boolean;
  empty: ReactNode;
  label: string;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const list = useList(
    QuoteService.method.listQuotes,
    { filter: filter || undefined, search: search || undefined },
    quoteRows,
  );
  const col = columnsOf<Quote>();
  const columns = useMemo(
    () => [
      col.accessor("number", {
        header: t("quotes.number"),
        meta: { width: "10rem" },
        cell: (c) => <span className="font-mono font-medium text-fg">{c.getValue()}</span>,
      }),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("quotes.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: q } }) => <CustomerName id={q.customerId} />,
            }),
          ]),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "8rem" },
        cell: ({ row: { original: q } }) => <VersionStatusBadge status={q.currentVersion?.status} />,
      }),
      col.display({
        id: "version",
        header: t("quotes.version"),
        meta: { width: "6rem" },
        cell: ({ row: { original: q } }) => (
          <span className="font-mono text-fg-muted">v{q.currentVersion?.version ?? 1}</span>
        ),
      }),
      col.display({
        id: "type",
        header: t("quotes.orderType"),
        meta: { width: "12rem", truncate: true },
        cell: ({ row: { original: q } }) => t(orderTypeKey(q.orderType)),
      }),
      col.accessor((q) => dateOf(q.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: q } }) => <QuoteRowMenu quote={q} />,
      }),
    ],
    [col, t, hideCustomer],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={label}
      columns={columns}
      getRowId={(q) => q.id}
      onRowClick={(q) => navigate({ to: "/o/$org/quotes/$quoteId", params: { org: org.id, quoteId: q.id } })}
      empty={empty}
      {...list.table}
    />
  );
}

const orderFormRows = (r: ListOrderFormsResponse) => r.orderForms;

/** The order forms matching a filter and search; a click opens one. */
export function OrderFormTable({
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
    OrderFormService.method.listOrderForms,
    { filter: filter || undefined, search: search || undefined },
    orderFormRows,
  );
  const col = columnsOf<OrderForm>();
  const columns = useMemo(
    () => [
      col.accessor("number", {
        header: t("quotes.number"),
        meta: { width: "10rem" },
        cell: (c) => <span className="font-mono font-medium text-fg">{c.getValue()}</span>,
      }),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("quotes.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: f } }) => <CustomerName id={f.customerId} />,
            }),
          ]),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "8rem" },
        cell: ({ row: { original: f } }) => <OrderFormStatusBadge status={f.status} />,
      }),
      col.display({
        id: "quote",
        header: t("quotes.sourceQuote"),
        meta: { width: "11rem" },
        cell: ({ row: { original: f } }) => (
          <QuoteRef quoteId={f.quoteId} versionId={f.quoteVersionId} number={f.quoteNumber} />
        ),
      }),
      col.accessor((f) => dateOf(f.expiresAt), {
        id: "expiresAt",
        header: t("quotes.expiresAt"),
        meta: { width: "9rem" },
        cell: (c) => (c.getValue() ? <DateTime value={c.getValue()} /> : <span className="text-fg-subtle">—</span>),
      }),
      col.accessor((f) => dateOf(f.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
    ],
    [col, t, hideCustomer],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={label}
      columns={columns}
      getRowId={(f) => f.id}
      onRowClick={(f) =>
        navigate({ to: "/o/$org/quotes/order-forms/$orderFormId", params: { org: org.id, orderFormId: f.id } })
      }
      empty={empty}
      {...list.table}
    />
  );
}

const orderRows = (r: ListOrdersResponse) => r.orders;

/** The orders matching a filter and search; a click opens one. */
export function OrderTable({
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
    OrderService.method.listOrders,
    { filter: filter || undefined, search: search || undefined },
    orderRows,
  );
  const col = columnsOf<Order>();
  const columns = useMemo(
    () => [
      col.accessor("number", {
        header: t("quotes.number"),
        meta: { width: "10rem" },
        cell: (c) => <span className="font-mono font-medium text-fg">{c.getValue()}</span>,
      }),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("quotes.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: o } }) => <CustomerName id={o.customerId} />,
            }),
          ]),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "8rem" },
        cell: ({ row: { original: o } }) => <OrderStatusBadge status={o.status} />,
      }),
      col.display({
        id: "orderForm",
        header: t("quotes.orderForm"),
        meta: { width: "10rem" },
        cell: ({ row: { original: o } }) => <OrderFormRef id={o.orderFormId} />,
      }),
      col.display({
        id: "mode",
        header: t("quotes.executionModeLabel"),
        meta: { width: "10rem", truncate: true },
        cell: ({ row: { original: o } }) =>
          o.executionMode ? t(executionModeKey(o.executionMode)) : <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((o) => dateOf(o.executedAt ?? o.executeAt), {
        id: "executeAt",
        header: t("quotes.executeAt"),
        meta: { width: "10rem", align: "end" },
        cell: (c) =>
          c.getValue() ? <DateTime value={c.getValue()} time /> : <span className="text-fg-subtle">—</span>,
      }),
    ],
    [col, t, hideCustomer],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={label}
      columns={columns}
      getRowId={(o) => o.id}
      onRowClick={(o) => navigate({ to: "/o/$org/quotes/orders/$orderId", params: { org: org.id, orderId: o.id } })}
      empty={empty}
      {...list.table}
    />
  );
}

/** A filter of equalities joined by AND, the blank ones left out. */
export function filterOf(terms: Record<string, string | undefined>): string | undefined {
  const parts = Object.entries(terms)
    .filter(([, v]) => v)
    .map(([k, v]) => `${k} = "${v}"`);
  return parts.length ? parts.join(" AND ") : undefined;
}

/** A subscription's name, fetched by its ID, linking to it. */
export function SubscriptionRef({ id }: { id: string }) {
  const org = useOrg();
  const q = useQuery(SubscriptionService.method.getSubscription, { subscriptionId: id }, { enabled: !!id });
  if (!id) return <span className="text-fg-subtle">—</span>;
  if (q.isPending) return <LoadingValue />;
  const s = q.data?.subscription;
  return (
    <Link
      to="/o/$org/subscriptions/$subscriptionId"
      params={{ org: org.id, subscriptionId: id }}
      className="hover:underline"
    >
      {s ? subscriptionName(s) : id.slice(0, 8)}
    </Link>
  );
}

/** Saves a rendered PDF under its file name. */
export function savePdf(pdf: Uint8Array, fileName: string) {
  const url = URL.createObjectURL(new Blob([pdf as Uint8Array<ArrayBuffer>], { type: "application/pdf" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = fileName;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}

/** Renders and saves the PDF of a quote version. */
export function useVersionPdf(quoteId: string, versionId: string) {
  const m = useMutation(QuoteService.method.downloadQuoteVersion);
  return {
    pending: m.isPending,
    run: async () => {
      const res = await m.mutateAsync({ quoteId, versionId });
      savePdf(res.pdf, res.fileName);
    },
  };
}

/** Renders and saves the PDF of an order form. */
export function useOrderFormPdf(orderFormId: string) {
  const m = useMutation(OrderFormService.method.downloadOrderForm);
  return {
    pending: m.isPending,
    run: async () => {
      const res = await m.mutateAsync({ orderFormId });
      savePdf(res.pdf, res.fileName);
    },
  };
}
