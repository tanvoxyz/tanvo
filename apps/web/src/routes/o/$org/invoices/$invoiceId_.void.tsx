import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs, DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { invoiceNumber, isZero, MoneyOf } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId_/void")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, InvoiceService.method.getInvoice, { invoiceId: params.invoiceId }),
  component: VoidInvoice,
});

const decimal = /^\d+(\.\d+)?$/;

function VoidInvoice() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { invoiceId } = Route.useParams();
  const inv = useSuspenseQuery(InvoiceService.method.getInvoice, { invoiceId }).data.invoice!;
  const paid = inv.totalPaidAmount?.amount ?? "0";
  const total = inv.totalAmount?.amount ?? "0";
  const [credit, setCredit] = useState(!isZero(paid));
  const [creditAmount, setCreditAmount] = useState("0");
  const [refundAmount, setRefundAmount] = useState(isZero(paid) ? "0" : paid);
  const voidInvoice = useMutation(InvoiceService.method.voidInvoice);

  const sum = Number(creditAmount || 0) + Number(refundAmount || 0);
  const errors = credit
    ? [
        !decimal.test(creditAmount) || !decimal.test(refundAmount) ? t("invoices.voidInvalidAmount") : undefined,
        Number(refundAmount) > Number(paid)
          ? t("invoices.voidRefundTooHigh", { max: f.money(paid, inv.currency) })
          : undefined,
        sum > Number(total) ? t("invoices.voidTotalTooHigh", { max: f.money(total, inv.currency) }) : undefined,
      ].filter(Boolean)
    : [];
  const params = { org: org.id, invoiceId };
  const back = () => navigate({ to: "/o/$org/invoices/$invoiceId", params });
  const submit = async () => {
    if (errors.length) return;
    await voidInvoice.mutateAsync({
      invoiceId,
      generateCreditNote: credit,
      creditAmount: credit ? creditAmount : undefined,
      refundAmount: credit ? refundAmount : undefined,
    });
    await queryClient.invalidateQueries();
    toast(t("invoices.voided"), { type: "success" });
    await back();
  };
  const number = invoiceNumber(inv);
  return (
    <FormPage
      title={t("invoices.voidTitle", { number })}
      description={t("invoices.voidHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/invoices" params={{ org: org.id }}>
              {t("invoices.title")}
            </Link>,
            <Link key="invoice" to="/o/$org/invoices/$invoiceId" params={params}>
              {number}
            </Link>,
            t("invoices.void"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="danger" loading={voidInvoice.isPending} disabled={errors.length > 0}>
            {t("invoices.void")}
          </Button>
        </>
      }
    >
      <FormSection title={t("invoices.summary")}>
        <Card>
          <DescriptionList
            columns={2}
            items={[
              { label: t("invoices.total"), value: <MoneyOf m={inv.totalAmount} currency={inv.currency} /> },
              { label: t("invoices.totalPaid"), value: <MoneyOf m={inv.totalPaidAmount} currency={inv.currency} /> },
              {
                label: t("invoices.creditNotesAmount"),
                value: <MoneyOf m={inv.creditNotesAmount} currency={inv.currency} />,
              },
              { label: t("invoices.totalDue"), value: <MoneyOf m={inv.totalDueAmount} currency={inv.currency} /> },
            ]}
          />
        </Card>
      </FormSection>
      <FormSection title={t("invoices.voidCreditNote")} description={t("invoices.voidCreditNoteHint")}>
        <Switch label={t("invoices.generateCreditNote")} checked={credit} onCheckedChange={setCredit} />
        {credit && (
          <>
            <FieldRow>
              <Field label={t("invoices.creditAmount")} description={t("invoices.creditAmountHint")}>
                <Input
                  value={creditAmount}
                  onChange={(e) => setCreditAmount(e.target.value)}
                  inputMode="decimal"
                  suffix={inv.currency}
                  mono
                />
              </Field>
              <Field label={t("invoices.refundAmount")} description={t("invoices.refundAmountHint")}>
                <Input
                  value={refundAmount}
                  onChange={(e) => setRefundAmount(e.target.value)}
                  inputMode="decimal"
                  suffix={inv.currency}
                  mono
                />
              </Field>
            </FieldRow>
            {errors.map((e) => (
              <Callout key={e} tone="danger">
                {e}
              </Callout>
            ))}
          </>
        )}
      </FormSection>
    </FormPage>
  );
}
