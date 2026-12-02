// Helpers of the credit note pages, shared with the invoice and customer
// tabs that list credit notes.
import { useMutation } from "@connectrpc/connect-query";
import { useNavigate } from "@tanstack/react-router";
import { RefundStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import {
  type CreditNote,
  CreditNoteReason,
  CreditNoteService,
  CreditNoteStatus,
  CreditStatus,
  type ListCreditNotesResponse,
} from "@tanvo/proto/tanvo/creditnote/v1/credit_note_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dayOf, enumKey } from "~/lib/proto.ts";
import { CustomerName, isZero, MoneyOf, openUrl } from "../invoices/-lib.tsx";
import { CreditNoteRowMenu } from "./-actions.tsx";

/** The label of a credit note reason. */
export const reasonKey = (r: CreditNoteReason) => `creditNotes.reason.${enumKey(CreditNoteReason, r)}` as MessageKey;

const creditTones: Record<CreditStatus, Tone> = {
  [CreditStatus.UNSPECIFIED]: "neutral",
  [CreditStatus.AVAILABLE]: "success",
  [CreditStatus.CONSUMED]: "neutral",
  [CreditStatus.VOIDED]: "neutral",
};

const refundTones: Record<RefundStatus, Tone> = {
  [RefundStatus.UNSPECIFIED]: "neutral",
  [RefundStatus.PENDING]: "warning",
  [RefundStatus.SUCCEEDED]: "success",
  [RefundStatus.FAILED]: "danger",
};

/** The badges of a credit note: draft, its credit and its refund. */
export function CreditNoteBadges({ cn }: { cn: CreditNote }) {
  const t = useT();
  if (cn.status === CreditNoteStatus.DRAFT) return <Badge dot>{t("creditNotes.status.draft")}</Badge>;
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      {cn.creditStatus !== CreditStatus.UNSPECIFIED && !isZero(cn.creditAmount?.amount) && (
        <Badge tone={creditTones[cn.creditStatus]} dot>
          {t(`creditNotes.credit.${enumKey(CreditStatus, cn.creditStatus)}` as MessageKey)}
        </Badge>
      )}
      {cn.refundStatus !== RefundStatus.UNSPECIFIED && !isZero(cn.refundAmount?.amount) && (
        <Badge tone={refundTones[cn.refundStatus]} dot>
          {t(`creditNotes.refund.${enumKey(RefundStatus, cn.refundStatus)}` as MessageKey)}
        </Badge>
      )}
      {isZero(cn.creditAmount?.amount) && isZero(cn.refundAmount?.amount) && !isZero(cn.offsetAmount?.amount) && (
        <Badge dot>{t("creditNotes.offsetApplied")}</Badge>
      )}
    </span>
  );
}

/** Downloads a credit note's PDF. */
export function useCreditNoteDownload() {
  const t = useT();
  const download = useMutation(CreditNoteService.method.downloadCreditNote);
  return {
    pending: download.isPending,
    run: async (creditNoteId: string, kind: "pdf" | "xml" = "pdf") => {
      const res = await download.mutateAsync({ creditNoteId });
      const doc = kind === "pdf" ? res.pdf : res.xml;
      if (doc?.url) openUrl(doc.url);
      else toast(t("invoices.fileNotReady"), { type: "info" });
    },
  };
}

const rows = (r: ListCreditNotesResponse) => r.creditNotes;

/** A table of credit notes, opening a credit note on click. */
export function CreditNoteTable({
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
    CreditNoteService.method.listCreditNotes,
    { customerId: customerId || undefined, filter: filter || undefined, search: search || undefined },
    rows,
  );
  const col = columnsOf<CreditNote>();
  const columns = useMemo(
    () => [
      col.display({
        id: "number",
        header: t("creditNotes.number"),
        cell: ({ row: { original: c } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-mono font-medium text-fg">{c.number || "—"}</span>
            <span className="truncate text-caption text-fg-subtle">{t(reasonKey(c.reason))}</span>
          </span>
        ),
      }),
      ...(hideCustomer
        ? []
        : [
            col.display({
              id: "customer",
              header: t("creditNotes.customer"),
              meta: { truncate: true },
              cell: ({ row: { original: c } }) => <CustomerName id={c.customerId} />,
            }),
          ]),
      col.display({
        id: "invoice",
        header: t("creditNotes.invoice"),
        meta: { width: "11rem", truncate: true },
        cell: ({ row: { original: c } }) => <span className="font-mono text-fg-muted">{c.invoiceNumber || "—"}</span>,
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "12rem" },
        cell: ({ row: { original: c } }) => <CreditNoteBadges cn={c} />,
      }),
      col.display({
        id: "issuingDate",
        header: t("creditNotes.issuingDate"),
        meta: { width: "9rem" },
        cell: ({ row: { original: c } }) => <DateTime value={dayOf(c.issuingDate)} />,
      }),
      col.display({
        id: "total",
        header: t("creditNotes.total"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: c } }) => <MoneyOf m={c.totalAmount} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: c } }) => <CreditNoteRowMenu creditNote={c} />,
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
        navigate({ to: "/o/$org/credit-notes/$creditNoteId", params: { org: org.id, creditNoteId: c.id } })
      }
      empty={empty}
      {...list.table}
    />
  );
}
