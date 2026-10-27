import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { CreditNoteErrorCode, CreditNoteService } from "@tanvo/proto/tanvo/creditnote/v1/credit_note_pb";
import { InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Breadcrumbs, DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, dayOf } from "~/lib/proto.ts";
import { ResendDialog } from "../invoices/-dialogs.tsx";
import { CustomerName, feeTypeKey, isZero, MoneyOf } from "../invoices/-lib.tsx";
import { CreditNoteBadges, reasonKey, useCreditNoteDownload } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/credit-notes/$creditNoteId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, CreditNoteService.method.getCreditNote, {
      creditNoteId: params.creditNoteId,
    }),
  component: CreditNoteDetail,
});

function Row({ label, children, strong }: { label: ReactNode; children: ReactNode; strong?: boolean }) {
  return (
    <div className={`flex items-baseline justify-between gap-4 py-1.5 ${strong ? "font-semibold text-fg" : ""}`}>
      <span className={strong ? "" : "text-fg-muted"}>{label}</span>
      <span>{children}</span>
    </div>
  );
}

function CreditNoteDetail() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { creditNoteId } = Route.useParams();
  const cn = useSuspenseQuery(CreditNoteService.method.getCreditNote, { creditNoteId }).data.creditNote!;
  const inv = useQuery(InvoiceService.method.getInvoice, { invoiceId: cn.invoiceId }, { enabled: !!cn.invoiceId }).data
    ?.invoice;
  const download = useCreditNoteDownload();
  const voidCn = useMutation(CreditNoteService.method.voidCreditNote);
  const resend = useMutation(CreditNoteService.method.resendCreditNote);
  const retrySync = useMutation(CreditNoteService.method.retryCreditNoteSync);
  const retryTax = useMutation(CreditNoteService.method.retryCreditNoteTaxReporting);
  const [open, setOpen] = useState<"void" | "resend">();
  const currency = cn.totalAmount?.currency ?? inv?.currency ?? "";
  const done = async (message: string) => {
    await queryClient.invalidateQueries();
    toast(message, { type: "success" });
  };
  const fee = (id: string) => inv?.fees.find((x) => x.id === id);

  const items: MenuEntry[] = [
    ...(cn.xmlFileAvailable
      ? [{ label: t("invoices.downloadXml"), icon: "download" as const, onClick: () => download.run(cn.id, "xml") }]
      : []),
    ...(org.can("credit_notes:send")
      ? [{ label: t("creditNotes.resend"), icon: "send" as const, onClick: () => setOpen("resend") }]
      : []),
    ...(cn.integrationSyncable && org.can("credit_notes:update")
      ? [
          {
            label: t("creditNotes.retrySync"),
            icon: "integrations" as const,
            onClick: async () => {
              await retrySync.mutateAsync({ creditNoteId });
              await done(t("invoices.syncQueued"));
            },
          },
        ]
      : []),
    ...(cn.taxProviderSyncable && org.can("credit_notes:update")
      ? [
          {
            label: t("creditNotes.retryTaxReporting"),
            icon: "taxes" as const,
            onClick: async () => {
              await retryTax.mutateAsync({ creditNoteId });
              await done(t("invoices.retried"));
            },
          },
        ]
      : []),
    {
      label: t("invoices.copyId"),
      icon: "copy",
      onClick: async () => {
        await navigator.clipboard.writeText(cn.id);
        toast(t("common.copied"), { type: "success" });
      },
    },
    ...(cn.voidable && org.can("credit_notes:void")
      ? ([
          "separator",
          { label: t("creditNotes.void"), icon: "void", danger: true, onClick: () => setOpen("void") },
        ] as MenuEntry[])
      : []),
  ];
  const neg = (amount: string | undefined) => (isZero(amount) ? null : f.money(`-${amount}`, currency));

  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/credit-notes" params={{ org: org.id }}>
                {t("creditNotes.title")}
              </Link>,
              cn.number,
            ]}
          />
        }
        title={<span className="font-mono">{cn.number}</span>}
        badges={<CreditNoteBadges cn={cn} />}
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link
              to="/o/$org/customers/$customerId"
              params={{ org: org.id, customerId: cn.customerId }}
              className="text-accent-fg hover:underline"
            >
              <CustomerName id={cn.customerId} />
            </Link>
            <CopyValue value={cn.id} />
          </span>
        }
        actions={
          <>
            {cn.fileAvailable && (
              <Button icon="download" loading={download.pending} onClick={() => download.run(cn.id)}>
                {t("invoices.downloadPdf")}
              </Button>
            )}
            <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
          </>
        }
      />
      <div className="grid gap-6 px-6 pb-8 lg:grid-cols-[1fr_20rem]">
        <div className="flex min-w-0 flex-col gap-6">
          {cn.errors.map((e) => (
            <Callout
              key={`${e.code}-${e.message}`}
              tone="danger"
              title={t(e.code === CreditNoteErrorCode.TAX_ERROR ? "invoices.error.tax" : "invoices.error.other")}
            >
              {e.message}
            </Callout>
          ))}
          <Section title={t("creditNotes.items")}>
            <Card>
              <table className="w-full text-callout">
                <thead>
                  <tr className="border-border border-b text-left text-caption text-fg-subtle">
                    <th className="py-2 pr-3 font-medium">{t("invoices.item")}</th>
                    <th className="w-36 py-2 text-right font-medium">{t("common.amount")}</th>
                  </tr>
                </thead>
                <tbody>
                  {cn.items.map((it) => {
                    const x = fee(it.feeId);
                    return (
                      <tr key={it.id || it.feeId} className="border-border border-b last:border-0">
                        <td className="py-2.5 pr-3">
                          {x ? x.invoiceDisplayName || x.billableMetricCode || t(feeTypeKey(x.feeType)) : it.feeId}
                        </td>
                        <td className="py-2.5 text-right">{f.money(it.amount, currency)}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
              <div className="mt-4 ml-auto flex max-w-md flex-col border-border border-t pt-3 text-callout">
                <Row label={t("invoices.subTotalExcludingTaxes")}>
                  <MoneyOf m={cn.subTotalExcludingTaxesAmount} currency={currency} />
                </Row>
                {!isZero(cn.couponsAdjustmentAmount?.amount) && (
                  <Row label={t("creditNotes.couponsAdjustment")}>{neg(cn.couponsAdjustmentAmount?.amount)}</Row>
                )}
                {cn.appliedTaxes.map((tax) => (
                  <Row key={tax.id || tax.taxCode} label={`${tax.taxName || tax.taxCode} (${f.number(tax.taxRate)}%)`}>
                    <MoneyOf m={tax.amount} currency={currency} />
                  </Row>
                ))}
                <Row label={t("creditNotes.total")} strong>
                  <MoneyOf m={cn.totalAmount} currency={currency} />
                </Row>
                {!isZero(cn.creditAmount?.amount) && (
                  <Row label={t("creditNotes.creditedToBalance")}>
                    <MoneyOf m={cn.creditAmount} currency={currency} />
                  </Row>
                )}
                {!isZero(cn.refundAmount?.amount) && (
                  <Row label={t("creditNotes.refunded")}>
                    <MoneyOf m={cn.refundAmount} currency={currency} />
                  </Row>
                )}
                {!isZero(cn.offsetAmount?.amount) && (
                  <Row label={t("creditNotes.offset")}>
                    <MoneyOf m={cn.offsetAmount} currency={currency} />
                  </Row>
                )}
              </div>
            </Card>
          </Section>
        </div>
        <Section title={t("common.details")}>
          <Card>
            <DescriptionList
              items={[
                {
                  label: t("creditNotes.invoice"),
                  value: (
                    <Link
                      to="/o/$org/invoices/$invoiceId"
                      params={{ org: org.id, invoiceId: cn.invoiceId }}
                      className="font-mono text-accent-fg hover:underline"
                    >
                      {cn.invoiceNumber || cn.invoiceId.slice(0, 8)}
                    </Link>
                  ),
                },
                { label: t("creditNotes.issuingDate"), value: <DateTime value={dayOf(cn.issuingDate)} /> },
                { label: t("creditNotes.reasonLabel"), value: t(reasonKey(cn.reason)) },
                { label: t("common.description"), value: cn.description || undefined },
                {
                  label: t("creditNotes.balance"),
                  value: !isZero(cn.creditAmount?.amount) ? (
                    <MoneyOf m={cn.balanceAmount} currency={currency} />
                  ) : undefined,
                },
                { label: t("invoices.purchaseOrder"), value: cn.purchaseOrderNumber || undefined },
                {
                  label: t("creditNotes.refundedAt"),
                  value: cn.refundedAt ? <DateTime value={dateOf(cn.refundedAt)} time /> : undefined,
                },
                {
                  label: t("invoices.voidedAt"),
                  value: cn.voidedAt ? <DateTime value={dateOf(cn.voidedAt)} time /> : undefined,
                },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(cn.createdAt)} time /> },
              ]}
            />
          </Card>
        </Section>
      </div>
      <Confirm
        open={open === "void"}
        onOpenChange={(o) => !o && setOpen(undefined)}
        danger
        title={t("creditNotes.voidTitle", { number: cn.number })}
        description={t("creditNotes.voidHint")}
        confirmLabel={t("creditNotes.void")}
        onConfirm={async () => {
          await voidCn.mutateAsync({ creditNoteId });
          await done(t("creditNotes.voided"));
        }}
      />
      <ResendDialog
        open={open === "resend"}
        onOpenChange={(o) => !o && setOpen(undefined)}
        title={t("creditNotes.resend")}
        onSend={(r) => resend.mutateAsync({ creditNoteId, ...r })}
      />
    </Main>
  );
}
