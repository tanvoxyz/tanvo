import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { InvoiceErrorCode, InvoiceService, InvoiceStatus, InvoiceType } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { MetadataDialog, PaymentStatusDialog, ResendDialog } from "../-dialogs.tsx";
import { CustomerName, InvoiceStatusBadge, invoiceNumber, invoiceTypeKey, useInvoiceDownload } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, InvoiceService.method.getInvoice, { invoiceId: params.invoiceId }),
  component: InvoiceLayout,
});

type Pending = "delete" | "dispute" | "retryPayment" | "paymentStatus" | "metadata" | "resend" | undefined;

function InvoiceLayout() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { invoiceId } = Route.useParams();
  const { data } = useSuspenseQuery(InvoiceService.method.getInvoice, { invoiceId });
  const inv = data.invoice!;
  const [open, setOpen] = useState<Pending>();
  const download = useInvoiceDownload();
  const finalize = useMutation(InvoiceService.method.finalizeInvoice);
  const refresh = useMutation(InvoiceService.method.refreshInvoice);
  const retry = useMutation(InvoiceService.method.retryInvoice);
  const retryPayment = useMutation(InvoiceService.method.retryInvoicePayment);
  const retrySync = useMutation(InvoiceService.method.retryInvoiceSync);
  const retryTaxVoiding = useMutation(InvoiceService.method.retryInvoiceTaxVoiding);
  const dispute = useMutation(InvoiceService.method.loseInvoiceDispute);
  const del = useMutation(InvoiceService.method.deleteInvoice);
  const resend = useMutation(InvoiceService.method.resendInvoice);
  const paymentUrl = useMutation(InvoiceService.method.generateInvoicePaymentUrl);

  const params = { org: org.id, invoiceId };
  const done = async (message: string) => {
    await queryClient.invalidateQueries();
    toast(message, { type: "success" });
  };
  const close = (o: boolean) => !o && setOpen(undefined);

  const draft = inv.status === InvoiceStatus.DRAFT;
  const finalized = inv.status === InvoiceStatus.FINALIZED;
  const voided = inv.status === InvoiceStatus.VOIDED;
  const failed = inv.status === InvoiceStatus.FAILED;
  const paid = inv.paymentStatus === PaymentStatus.SUCCEEDED;
  const can = (p: string) => org.can(p);
  const unpaid = finalized && !paid && inv.invoiceType !== InvoiceType.CREDIT;

  const items: MenuEntry[] = [
    ...(finalized && inv.fileAvailable
      ? [{ label: t("invoices.downloadPdf"), icon: "filePdf" as const, onClick: () => download.run(invoiceId) }]
      : []),
    ...(finalized && inv.xmlFileAvailable
      ? [{ label: t("invoices.downloadXml"), icon: "download" as const, onClick: () => download.run(invoiceId, "xml") }]
      : []),
    ...(finalized && can("invoices:send")
      ? [{ label: t("invoices.resend"), icon: "send" as const, onClick: () => setOpen("resend") }]
      : []),
    ...(unpaid && can("invoices:read")
      ? [
          {
            label: t("invoices.copyPaymentUrl"),
            icon: "link" as const,
            onClick: async () => {
              const { paymentUrl: url } = await paymentUrl.mutateAsync({ invoiceId });
              await navigator.clipboard.writeText(url);
              toast(t("invoices.paymentUrlCopied"), { type: "success" });
            },
          },
        ]
      : []),
    {
      label: t("invoices.copyId"),
      icon: "copy",
      onClick: async () => {
        await navigator.clipboard.writeText(invoiceId);
        toast(t("common.copied"), { type: "success" });
      },
    },
    ...(can("invoices:update")
      ? ([
          "separator",
          ...(draft
            ? [
                {
                  label: t("invoices.refresh"),
                  icon: "refresh",
                  onClick: async () => {
                    await refresh.mutateAsync({ invoiceId });
                    await done(t("invoices.refreshed"));
                  },
                },
              ]
            : []),
          ...(failed
            ? [
                {
                  label: t("invoices.retry"),
                  icon: "refresh",
                  onClick: async () => {
                    await retry.mutateAsync({ invoiceId });
                    await done(t("invoices.retried"));
                  },
                },
              ]
            : []),
          ...(unpaid
            ? [
                { label: t("invoices.retryPayment"), icon: "payments", onClick: () => setOpen("retryPayment") },
                { label: t("invoices.updatePaymentStatus"), icon: "edit", onClick: () => setOpen("paymentStatus") },
              ]
            : []),
          ...(finalized
            ? [
                {
                  label: t("invoices.retrySync"),
                  icon: "integrations",
                  onClick: async () => {
                    await retrySync.mutateAsync({ invoiceId });
                    await done(t("invoices.syncQueued"));
                  },
                },
              ]
            : []),
          ...(inv.errors.some((e) => e.code === InvoiceErrorCode.TAX_VOIDING_ERROR)
            ? [
                {
                  label: t("invoices.retryTaxVoiding"),
                  icon: "taxes",
                  onClick: async () => {
                    await retryTaxVoiding.mutateAsync({ invoiceId });
                    await done(t("invoices.retried"));
                  },
                },
              ]
            : []),
          { label: t("invoices.editMetadata"), icon: "edit", onClick: () => setOpen("metadata") },
          ...(finalized && !inv.paymentDisputeLostAt && !paid
            ? [{ label: t("invoices.markDisputeLost"), icon: "warning", onClick: () => setOpen("dispute") }]
            : []),
        ] as MenuEntry[])
      : []),
    ...(voided && !inv.regeneratedInvoiceId && can("invoices:create")
      ? ([
          "separator",
          {
            label: t("invoices.regenerate"),
            icon: "duplicate",
            onClick: () => navigate({ to: "/o/$org/invoices/$invoiceId/regenerate", params }),
          },
        ] as MenuEntry[])
      : []),
    ...(finalized && can("invoices:void")
      ? ([
          "separator",
          {
            label: t("invoices.void"),
            icon: "void",
            danger: true,
            onClick: () => navigate({ to: "/o/$org/invoices/$invoiceId/void", params }),
          },
        ] as MenuEntry[])
      : []),
    ...(draft && can("invoices:delete")
      ? ([
          "separator",
          { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setOpen("delete") },
        ] as MenuEntry[])
      : []),
  ];

  const number = invoiceNumber(inv);
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/invoices" params={{ org: org.id }}>
                {t("invoices.title")}
              </Link>,
              number,
            ]}
          />
        }
        title={<span className="font-mono">{inv.number || t("invoices.draftTitle")}</span>}
        badges={
          <>
            <InvoiceStatusBadge invoice={inv} />
            <Badge>{t(invoiceTypeKey(inv.invoiceType))}</Badge>
            {inv.selfBilled && <Badge tone="violet">{t("invoices.selfBilled")}</Badge>}
          </>
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link
              to="/o/$org/customers/$customerId"
              params={{ org: org.id, customerId: inv.customerId }}
              className="text-accent-fg hover:underline"
            >
              <CustomerName id={inv.customerId} />
            </Link>
            <CopyValue value={invoiceId} />
          </span>
        }
        actions={
          <>
            {draft && can("invoices:update") && (
              <Button
                variant="primary"
                icon="check"
                loading={finalize.isPending}
                onClick={async () => {
                  await finalize.mutateAsync({ invoiceId });
                  await done(t("invoices.finalized"));
                }}
              >
                {t("invoices.finalize")}
              </Button>
            )}
            {unpaid && can("payments:create") && (
              <ButtonLink to="/o/$org/payments/new" params={{ org: org.id }} search={{ invoiceId }} icon="payments">
                {t("invoices.recordPayment")}
              </ButtonLink>
            )}
            {finalized && can("credit_notes:create") && inv.invoiceType !== InvoiceType.CREDIT && (
              <ButtonLink
                to="/o/$org/credit-notes/new"
                params={{ org: org.id }}
                search={{ invoiceId }}
                icon="creditNotes"
              >
                {t("invoices.issueCreditNote")}
              </ButtonLink>
            )}
            {finalized && inv.fileAvailable && (
              <Button
                icon="download"
                loading={download.pending}
                aria-label={t("invoices.downloadPdf")}
                onClick={() => download.run(invoiceId)}
              />
            )}
            <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/invoices/$invoiceId", params, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/invoices/$invoiceId/payments",
            params,
            label: t("invoices.tabPayments"),
            hidden: draft || !can("payments:read"),
          },
          {
            to: "/o/$org/invoices/$invoiceId/credit-notes",
            params,
            label: t("invoices.tabCreditNotes"),
            hidden: draft || !can("credit_notes:read"),
          },
        ]}
      />
      <Outlet />
      <Confirm
        open={open === "delete"}
        onOpenChange={close}
        danger
        title={t("invoices.deleteTitle")}
        description={t("invoices.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync({ invoiceId });
          toast(t("invoices.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/invoices", params: { org: org.id } });
        }}
      />
      <Confirm
        open={open === "dispute"}
        onOpenChange={close}
        danger
        title={t("invoices.disputeTitle")}
        description={t("invoices.disputeHint")}
        confirmLabel={t("invoices.markDisputeLost")}
        onConfirm={async () => {
          await dispute.mutateAsync({ invoiceId });
          await done(t("invoices.disputeMarked"));
        }}
      />
      <Confirm
        open={open === "retryPayment"}
        onOpenChange={close}
        title={t("invoices.retryPaymentTitle")}
        description={t("invoices.retryPaymentHint")}
        confirmLabel={t("invoices.retryPayment")}
        onConfirm={async () => {
          await retryPayment.mutateAsync({ invoiceId });
          await done(t("invoices.paymentRetried"));
        }}
      />
      <PaymentStatusDialog invoice={inv} open={open === "paymentStatus"} onOpenChange={close} />
      <MetadataDialog invoice={inv} open={open === "metadata"} onOpenChange={close} />
      <ResendDialog
        open={open === "resend"}
        onOpenChange={close}
        title={t("invoices.resendTitle", { number })}
        onSend={(r) => resend.mutateAsync({ invoiceId, ...r })}
      />
    </Main>
  );
}
