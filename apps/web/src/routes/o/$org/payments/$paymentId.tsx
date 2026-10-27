import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { PaymentReceiptService, PaymentService } from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { CopyValue } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { Breadcrumbs, DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { ResendDialog } from "../invoices/-dialogs.tsx";
import { CustomerName, MoneyOf, openUrl } from "../invoices/-lib.tsx";
import { InvoiceNumber, methodLabel, PaidAt, PaymentStatusBadge, paymentKindKey } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/payments/$paymentId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, PaymentService.method.getPayment, { paymentId: params.paymentId }),
  component: PaymentDetail,
});

function PaymentDetail() {
  const t = useT();
  const org = useOrg();
  const { paymentId } = Route.useParams();
  const p = useSuspenseQuery(PaymentService.method.getPayment, { paymentId }).data.payment!;
  const receipt = useQuery(
    PaymentReceiptService.method.getPaymentReceipt,
    { paymentReceiptId: p.paymentReceiptId },
    { enabled: !!p.paymentReceiptId && org.can("payment_receipts:read") },
  ).data?.paymentReceipt;
  const download = useMutation(PaymentReceiptService.method.downloadPaymentReceipt);
  const resend = useMutation(PaymentReceiptService.method.resendPaymentReceipt);
  const [resending, setResending] = useState(false);
  const invoices = p.invoiceIds.length ? p.invoiceIds : p.invoiceId ? [p.invoiceId] : [];
  const amount = <MoneyOf m={p.amount} />;

  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/payments" params={{ org: org.id }}>
                {t("payments.title")}
              </Link>,
              t("payments.payment"),
            ]}
          />
        }
        title={amount}
        badges={
          <>
            <PaymentStatusBadge status={p.status} />
            <Badge>{t(paymentKindKey(p.kind))}</Badge>
          </>
        }
        description={<CopyValue value={p.id} />}
        actions={
          receipt && (
            <>
              {receipt.fileAvailable && (
                <Button
                  icon="download"
                  loading={download.isPending}
                  onClick={async () => {
                    const res = await download.mutateAsync({ paymentReceiptId: receipt.id });
                    if (res.pdf?.url) openUrl(res.pdf.url);
                    else toast(t("invoices.fileNotReady"), { type: "info" });
                  }}
                >
                  {t("payments.downloadReceipt")}
                </Button>
              )}
              {org.can("payment_receipts:send") && (
                <Button icon="send" onClick={() => setResending(true)}>
                  {t("payments.resendReceipt")}
                </Button>
              )}
            </>
          )
        }
      />
      <div className="grid gap-6 px-6 pb-8 lg:grid-cols-[1fr_20rem]">
        <Section title={t("common.details")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("common.amount"), value: amount },
                {
                  label: t("payments.customer"),
                  value: (
                    <Link
                      to="/o/$org/customers/$customerId"
                      params={{ org: org.id, customerId: p.customerId }}
                      className="text-accent-fg hover:underline"
                    >
                      <CustomerName id={p.customerId} />
                    </Link>
                  ),
                },
                {
                  label: t("payments.invoices"),
                  value: invoices.length ? (
                    <span className="flex flex-col gap-1">
                      {invoices.map((id) => (
                        <Link
                          key={id}
                          to="/o/$org/invoices/$invoiceId"
                          params={{ org: org.id, invoiceId: id }}
                          className="text-accent-fg hover:underline"
                        >
                          <InvoiceNumber id={id} />
                        </Link>
                      ))}
                    </span>
                  ) : undefined,
                },
                { label: t("payments.method"), value: methodLabel(p.paymentMethodDetails) },
                { label: t("payments.reference"), value: p.reference || undefined },
                {
                  label: t("payments.providerPaymentId"),
                  value: p.providerPaymentId ? <CopyValue value={p.providerPaymentId} /> : undefined,
                },
                { label: t("payments.providerStatus"), value: p.providerStatus || undefined },
                { label: t("payments.receipt"), value: receipt?.number || undefined },
              ]}
            />
          </Card>
        </Section>
        <Section title={t("payments.timeline")}>
          <Card>
            <DescriptionList
              items={[
                {
                  label: t("payments.paidAt"),
                  value: p.paidAt ? <PaidAt payment={p} time /> : undefined,
                },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(p.createdAt)} time /> },
                { label: t("common.updatedAt"), value: <DateTime value={dateOf(p.updatedAt)} time /> },
              ]}
            />
          </Card>
        </Section>
      </div>
      {receipt && (
        <ResendDialog
          open={resending}
          onOpenChange={setResending}
          title={t("payments.resendReceipt")}
          onSend={(r) => resend.mutateAsync({ paymentReceiptId: receipt.id, ...r })}
        />
      )}
    </Main>
  );
}
