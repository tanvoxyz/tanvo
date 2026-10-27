import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { PaymentService } from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import { Button } from "@tanvo/ui/button";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { Field } from "@tanvo/ui/field";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs, DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useDeferredValue, useEffect, useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dayOf } from "~/lib/proto.ts";
import { CustomerName, invoiceNumber, MoneyOf } from "../invoices/-lib.tsx";

type NewPaymentSearch = { invoiceId?: string };

export const Route = createFileRoute("/o/$org/payments/new")({
  validateSearch: (s: Record<string, unknown>): NewPaymentSearch => ({
    invoiceId: typeof s.invoiceId === "string" && s.invoiceId ? s.invoiceId : undefined,
  }),
  component: NewPayment,
});

const decimal = /^\d+(\.\d+)?$/;
const today = () => new Date().toISOString().slice(0, 10);

/** Chooses a finalized invoice with an amount due. */
function InvoicePicker({ value, onChange }: { value: string; onChange: (id: string) => void }) {
  const t = useT();
  const f = useFormat();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(InvoiceService.method.listInvoices, {
    filter: 'status = "finalized" AND payment_status = "pending" OR payment_status = "failed"',
    search: search || undefined,
    pageSize: 20,
  });
  const items: ComboboxItem[] = (q.data?.invoices ?? []).map((i) => ({
    value: i.id,
    label: invoiceNumber(i),
    hint: i.totalDueAmount ? f.money(i.totalDueAmount.amount, i.totalDueAmount.currency) : undefined,
  }));
  return (
    <Combobox
      aria-label={t("payments.invoice")}
      placeholder={t("payments.searchInvoice")}
      items={items}
      value={items.find((i) => i.value === value) ?? null}
      onValueChange={(i) => onChange(i?.value ?? "")}
      onInputValueChange={setText}
      loading={q.isFetching}
    />
  );
}

function NewPayment() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const search = Route.useSearch();
  const [invoiceId, setInvoiceId] = useState(search.invoiceId ?? "");
  const inv = useQuery(InvoiceService.method.getInvoice, { invoiceId }, { enabled: !!invoiceId }).data?.invoice;
  const [amount, setAmount] = useState("");
  const [reference, setReference] = useState("");
  const [paidOn, setPaidOn] = useState(today);
  const [tried, setTried] = useState(false);
  useEffect(() => {
    if (inv) setAmount(inv.totalDueAmount?.amount ?? "");
  }, [inv]);
  const create = useMutation(PaymentService.method.createPayment);
  const due = Number(inv?.totalDueAmount?.amount ?? 0);
  const amountError = !decimal.test(amount)
    ? t("invoices.invalidDecimal")
    : Number(amount) <= 0 || Number(amount) > due
      ? t("payments.amountTooHigh")
      : undefined;
  const refError = !reference.trim() ? t("common.required") : undefined;
  const valid = !!inv && !amountError && !refError && !!paidOn;

  const back = () =>
    search.invoiceId
      ? navigate({ to: "/o/$org/invoices/$invoiceId", params: { org: org.id, invoiceId: search.invoiceId } })
      : navigate({ to: "/o/$org/payments", params: { org: org.id } });
  const submit = async () => {
    setTried(true);
    if (!valid) return;
    const res = await create.mutateAsync({
      invoiceId,
      amount,
      reference: reference.trim(),
      paidAt: timestampFromDate(new Date(`${paidOn}T00:00:00Z`)),
    });
    await queryClient.invalidateQueries();
    toast(t("payments.recorded"), { type: "success" });
    await navigate({ to: "/o/$org/payments/$paymentId", params: { org: org.id, paymentId: res.payment?.id ?? "" } });
  };

  return (
    <FormPage
      title={t("payments.new")}
      description={t("payments.newHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/payments" params={{ org: org.id }}>
              {t("payments.title")}
            </Link>,
            t("payments.new"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" loading={create.isPending} disabled={tried && !valid}>
            {t("payments.record")}
          </Button>
        </>
      }
    >
      <FormSection title={t("payments.invoice")}>
        <Field label={t("payments.invoice")} error={tried && !invoiceId ? t("common.required") : undefined}>
          {search.invoiceId ? (
            <Input value={inv ? invoiceNumber(inv) : ""} readOnly disabled />
          ) : (
            <InvoicePicker value={invoiceId} onChange={setInvoiceId} />
          )}
        </Field>
        {inv && (
          <DescriptionList
            columns={2}
            items={[
              { label: t("payments.customer"), value: <CustomerName id={inv.customerId} /> },
              { label: t("invoices.issuingDate"), value: dayOf(inv.issuingDate) },
              { label: t("invoices.total"), value: <MoneyOf m={inv.totalAmount} currency={inv.currency} /> },
              { label: t("invoices.totalDue"), value: <MoneyOf m={inv.totalDueAmount} currency={inv.currency} /> },
            ]}
          />
        )}
      </FormSection>
      <FormSection title={t("payments.payment")}>
        <FieldRow>
          <Field label={t("common.amount")} error={tried ? amountError : undefined}>
            <Input
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
              inputMode="decimal"
              suffix={inv?.currency}
              mono
            />
          </Field>
          <Field label={t("payments.paidOn")} error={tried && !paidOn ? t("common.required") : undefined}>
            <Input type="date" value={paidOn} max={today()} onChange={(e) => setPaidOn(e.target.value)} />
          </Field>
        </FieldRow>
        <Field
          label={t("payments.reference")}
          description={t("payments.referenceHint")}
          error={tried ? refError : undefined}
        >
          <Input value={reference} onChange={(e) => setReference(e.target.value)} maxLength={40} />
        </Field>
      </FormSection>
    </FormPage>
  );
}
