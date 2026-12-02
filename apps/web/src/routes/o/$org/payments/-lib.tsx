// Helpers of the payment pages, shared with the invoice and customer tabs
// that list payments.
import { useQuery } from "@connectrpc/connect-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import {
  type ListPaymentsResponse,
  type Payment,
  PaymentKind,
  type PaymentMethodDetails,
  PaymentService,
} from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { InTimeZone, type MessageKey, useT } from "@tanvo/ui/i18n";
import { LoadingValue } from "@tanvo/ui/loader";
import { RowMenu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, enumKey } from "~/lib/proto.ts";
import { CustomerName, MoneyOf } from "../invoices/-lib.tsx";

const tones: Record<PaymentStatus, Tone> = {
  [PaymentStatus.UNSPECIFIED]: "neutral",
  [PaymentStatus.PENDING]: "warning",
  [PaymentStatus.PROCESSING]: "info",
  [PaymentStatus.SUCCEEDED]: "success",
  [PaymentStatus.FAILED]: "danger",
};

/** The badge of a payment's status. */
export function PaymentStatusBadge({ status }: { status: PaymentStatus }) {
  const t = useT();
  return (
    <Badge tone={tones[status]} dot>
      {t(`payments.status.${enumKey(PaymentStatus, status)}` as MessageKey)}
    </Badge>
  );
}

/** The label of a payment's kind. */
export const paymentKindKey = (k: PaymentKind) => `payments.kind.${enumKey(PaymentKind, k)}` as MessageKey;

/**
 * When p was paid. A manual payment's date is entered as a day in UTC, so
 * it shows as that day; a provider's payment shows its instant, with the
 * time when asked.
 */
export function PaidAt({ payment: p, time }: { payment: Payment; time?: boolean }) {
  const at = dateOf(p.paidAt ?? p.createdAt);
  if (p.kind === PaymentKind.MANUAL) {
    return (
      <InTimeZone timeZone="UTC">
        <DateTime value={at} />
      </InTimeZone>
    );
  }
  return <DateTime value={at} time={time} />;
}

/** A payment method as "Visa •••• 4242". */
export function methodLabel(d: PaymentMethodDetails | undefined): string | undefined {
  if (!d || !(d.brand || d.last4 || d.type)) return undefined;
  const name = d.brand || d.type.replace(/_/g, " ");
  return d.last4 ? `${name} •••• ${d.last4}` : name;
}

/** The number of an invoice, fetched by its ID. */
export function InvoiceNumber({ id }: { id: string }) {
  const q = useQuery(InvoiceService.method.getInvoice, { invoiceId: id }, { enabled: !!id });
  if (!id) return <span className="text-fg-subtle">—</span>;
  if (q.isPending) return <LoadingValue />;
  return <span className="font-mono">{q.data?.invoice?.number || id.slice(0, 8)}</span>;
}

const rows = (r: ListPaymentsResponse) => r.payments;

/** A table of payments, opening a payment on click. */
export function PaymentTable({
  customerId,
  filter,
  search,
  hideCustomer,
  hideInvoice,
  empty,
  label,
}: {
  customerId?: string;
  filter?: string;
  search?: string;
  hideCustomer?: boolean;
  hideInvoice?: boolean;
  empty: ReactNode;
  label: string;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const list = useList(
    PaymentService.method.listPayments,
    { customerId: customerId || undefined, filter: filter || undefined, search: search || undefined },
    rows,
  );
  const col = columnsOf<Payment>();
  const columns = useMemo(
    () => [
      ...(hideInvoice
        ? []
        : [
            col.display({
              id: "invoice",
              header: t("payments.invoice"),
              cell: ({ row: { original: p } }) =>
                p.invoiceId ? (
                  <InvoiceNumber id={p.invoiceId} />
                ) : (
                  <span className="text-fg-muted">{t("payments.invoiceCount", { count: p.invoiceIds.length })}</span>
                ),
            }),
          ]),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("payments.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: p } }) => <CustomerName id={p.customerId} />,
            }),
          ]),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "9rem" },
        cell: ({ row: { original: p } }) => <PaymentStatusBadge status={p.status} />,
      }),
      col.display({
        id: "kind",
        header: t("payments.kindLabel"),
        meta: { width: "10rem", truncate: true },
        cell: ({ row: { original: p } }) => (
          <span className="text-fg-muted">{methodLabel(p.paymentMethodDetails) ?? t(paymentKindKey(p.kind))}</span>
        ),
      }),
      col.display({
        id: "paidAt",
        header: t("payments.paidAt"),
        meta: { width: "9rem" },
        cell: ({ row: { original: p } }) => <PaidAt payment={p} />,
      }),
      col.display({
        id: "amount",
        header: t("common.amount"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: p } }) => <MoneyOf m={p.amount} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: p } }) => <PaymentRowMenu payment={p} />,
      }),
    ],
    [col, t, hideCustomer, hideInvoice],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={label}
      columns={columns}
      getRowId={(p) => p.id}
      onRowClick={(p) => navigate({ to: "/o/$org/payments/$paymentId", params: { org: org.id, paymentId: p.id } })}
      empty={empty}
      {...list.table}
    />
  );
}

/** The menu of a payment's row: its invoice, its customer, and copying its ID. */
function PaymentRowMenu({ payment: p }: { payment: Payment }) {
  const t = useT();
  const org = useOrg();
  return (
    <RowMenu
      items={[
        !!p.invoiceId && {
          label: t("invoices.viewInvoice"),
          icon: "invoices",
          render: <Link to="/o/$org/invoices/$invoiceId" params={{ org: org.id, invoiceId: p.invoiceId }} />,
        },
        {
          label: t("contracts.viewCustomer"),
          icon: "customer",
          render: <Link to="/o/$org/customers/$customerId" params={{ org: org.id, customerId: p.customerId }} />,
        },
        "separator",
        {
          label: t("invoices.copyId"),
          icon: "copy",
          onClick: async () => {
            await navigator.clipboard.writeText(p.id);
            toast(t("common.copied"), { type: "success" });
          },
        },
      ]}
    />
  );
}
