// Helpers of the invoice pages, shared with the customer and subscription
// tabs that list invoices: status badges, the invoice table and the
// downloads of documents.
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useNavigate } from "@tanstack/react-router";
import { FeeType, PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import type { Money as MoneyMsg } from "@tanvo/proto/tanvo/common/v1/types_pb";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import {
  type Invoice,
  InvoiceService,
  InvoiceStatus,
  InvoiceType,
  type ListInvoicesResponse,
} from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { LoadingValue } from "@tanvo/ui/loader";
import { DateTime, Money } from "@tanvo/ui/money";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dayOf, enumKey } from "~/lib/proto.ts";
import { customerName } from "../customers/-lib.ts";
import { InvoiceRowMenu } from "./-actions.tsx";

/** The amount of a Money, or undefined. */
export const amountOf = (m: MoneyMsg | undefined) => m?.amount;

/** A Money shown in its currency, or the fallback currency when it has none. */
export function MoneyOf({
  m,
  currency,
  className,
}: {
  m: MoneyMsg | undefined;
  currency?: string;
  className?: string;
}) {
  return <Money amount={m?.amount} currency={m?.currency || currency || ""} className={className} />;
}

/** Whether a decimal string is zero or empty. */
export const isZero = (v: string | undefined) => !v || Number(v) === 0;

/** The name of a customer, read from the cache or fetched. */
export function CustomerName({ id, fallback }: { id: string; fallback?: ReactNode }) {
  const q = useQuery(CustomerService.method.getCustomer, { customerId: id }, { enabled: !!id });
  if (!id) return <span className="text-fg-subtle">—</span>;
  if (q.isPending) return <LoadingValue />;
  const c = q.data?.customer;
  return <>{c ? customerName(c) : (fallback ?? id)}</>;
}

/** The badge of an invoice's state: its payment for finalized invoices. */
export function InvoiceStatusBadge({ invoice }: { invoice: Invoice }) {
  const t = useT();
  const [key, tone] = invoiceState(invoice);
  return (
    <span className="inline-flex items-center gap-1.5">
      <Badge tone={tone} dot>
        {t(key)}
      </Badge>
      {invoice.paymentDisputeLostAt && <Badge tone="danger">{t("invoices.disputeLost")}</Badge>}
    </span>
  );
}

/** The label and tone of an invoice's state. */
export function invoiceState(i: Invoice): [MessageKey, Tone] {
  switch (i.status) {
    case InvoiceStatus.DRAFT:
      return ["invoices.status.draft", "neutral"];
    case InvoiceStatus.GENERATING:
      return ["invoices.status.generating", "info"];
    case InvoiceStatus.PENDING:
      return ["invoices.status.pending", "info"];
    case InvoiceStatus.FAILED:
      return ["invoices.status.failed", "danger"];
    case InvoiceStatus.VOIDED:
      return ["invoices.status.voided", "neutral"];
    case InvoiceStatus.OPEN:
      return ["invoices.status.open", "info"];
    case InvoiceStatus.CLOSED:
      return ["invoices.status.closed", "neutral"];
  }
  if (i.paymentStatus === PaymentStatus.SUCCEEDED) return ["invoices.payment.succeeded", "success"];
  if (i.paymentOverdue) return ["invoices.payment.overdue", "danger"];
  if (i.paymentStatus === PaymentStatus.FAILED) return ["invoices.payment.failed", "danger"];
  if (i.paymentStatus === PaymentStatus.PROCESSING) return ["invoices.payment.processing", "info"];
  return ["invoices.payment.pending", "warning"];
}

/** The label of an invoice type. */
export const invoiceTypeKey = (v: InvoiceType) => `invoices.type.${enumKey(InvoiceType, v)}` as MessageKey;

/** The label of a payment status. */
export const paymentStatusKey = (v: PaymentStatus) => `invoices.payment.${enumKey(PaymentStatus, v)}` as MessageKey;

/** The label of a fee type. */
export const feeTypeKey = (v: FeeType) => `invoices.feeType.${enumKey(FeeType, v)}` as MessageKey;

/** The number of an invoice, or a placeholder for drafts without one. */
export function invoiceNumber(i: Pick<Invoice, "number" | "id">): string {
  return i.number || i.id.slice(0, 8);
}

/** Opens a signed document URL in a new tab. */
export function openUrl(url: string | undefined) {
  if (url) window.open(url, "_blank", "noopener");
}

/** Downloads an invoice's PDF (or XML). */
export function useInvoiceDownload() {
  const t = useT();
  const download = useMutation(InvoiceService.method.downloadInvoice);
  return {
    pending: download.isPending,
    run: async (invoiceId: string, kind: "pdf" | "xml" = "pdf") => {
      const res = await download.mutateAsync({ invoiceId });
      const doc = kind === "pdf" ? res.pdf : res.xml;
      if (doc?.url) openUrl(doc.url);
      else toast(t("invoices.fileNotReady"), { type: "info" });
    },
  };
}

const rows = (r: ListInvoicesResponse) => r.invoices;

/** A table of invoices, opening an invoice on click. */
export function InvoiceTable({
  customerId,
  subscriptionId,
  filter,
  search,
  hideCustomer,
  empty,
  label,
}: {
  customerId?: string;
  /** Keeps the invoices billing one subscription. */
  subscriptionId?: string;
  filter?: string;
  search?: string;
  hideCustomer?: boolean;
  empty: ReactNode;
  label: string;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const bySubscription = subscriptionId ? `subscription_id = "${subscriptionId}"` : "";
  const list = useList(
    InvoiceService.method.listInvoices,
    {
      customerId: customerId || undefined,
      filter: bySubscription && filter ? `${bySubscription} AND (${filter})` : bySubscription || filter || undefined,
      search: search || undefined,
    },
    rows,
  );
  const data = list.rows;
  const col = columnsOf<Invoice>();
  const columns = useMemo(
    () => [
      col.display({
        id: "number",
        header: t("invoices.number"),
        cell: ({ row: { original: i } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-mono font-medium text-fg">{i.number || "—"}</span>
            <span className="truncate text-caption text-fg-subtle">{t(invoiceTypeKey(i.invoiceType))}</span>
          </span>
        ),
      }),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("invoices.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: i } }) => <CustomerName id={i.customerId} />,
            }),
          ]),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "11rem" },
        cell: ({ row: { original: i } }) => <InvoiceStatusBadge invoice={i} />,
      }),
      col.display({
        id: "issuingDate",
        header: t("invoices.issuingDate"),
        meta: { width: "9rem" },
        cell: ({ row: { original: i } }) => <DateTime value={dayOf(i.issuingDate)} />,
      }),
      col.display({
        id: "total",
        header: t("invoices.total"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: i } }) => <MoneyOf m={i.totalAmount} currency={i.currency} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: i } }) => <InvoiceRowMenu invoice={i} />,
      }),
    ],
    [col, t, hideCustomer],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={label}
      columns={columns}
      getRowId={(i) => i.id}
      onRowClick={(i) => navigate({ to: "/o/$org/invoices/$invoiceId", params: { org: org.id, invoiceId: i.id } })}
      empty={empty}
      {...list.table}
      data={data}
    />
  );
}

/** The empty state of a list narrowed by a search or filter. */
export function FilteredEmpty() {
  const t = useT();
  return <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />;
}
