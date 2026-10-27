import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { CreditNoteReason, CreditNoteService } from "@tanvo/proto/tanvo/creditnote/v1/credit_note_pb";
import { type Fee, InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Checkbox } from "@tanvo/ui/checkbox";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input, Textarea } from "@tanvo/ui/input";
import { Breadcrumbs, DescriptionList } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { Skeleton } from "@tanvo/ui/skeleton";
import { toast } from "@tanvo/ui/toast";
import { useDeferredValue, useEffect, useMemo, useState } from "react";
import { FormPage, FormSection } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { enumKey, enumValues } from "~/lib/proto.ts";
import { add, cmp, isDecimal, min, sub } from "../invoices/-decimal.ts";
import { feeTypeKey, invoiceNumber, isZero, MoneyOf } from "../invoices/-lib.tsx";
import { reasonKey } from "./-lib.tsx";

type NewCreditNoteSearch = { invoiceId: string };

export const Route = createFileRoute("/o/$org/credit-notes/new")({
  validateSearch: (s: Record<string, unknown>): NewCreditNoteSearch => ({
    invoiceId: typeof s.invoiceId === "string" ? s.invoiceId : "",
  }),
  component: NewCreditNote,
});

type Item = { selected: boolean; amount: string };

function NewCreditNote() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { invoiceId } = Route.useSearch();
  const invQ = useQuery(InvoiceService.method.getInvoice, { invoiceId }, { enabled: !!invoiceId });
  const inv = invQ.data?.invoice;
  const fees = useMemo(() => (inv?.fees ?? []).filter((x) => !isZero(x.amount?.amount)), [inv]);
  const [items, setItems] = useState<Record<string, Item>>({});
  useEffect(() => {
    setItems(Object.fromEntries(fees.map((x) => [x.id, { selected: false, amount: x.amount?.amount ?? "0" }])));
  }, [fees]);
  const [reason, setReason] = useState<CreditNoteReason>(CreditNoteReason.OTHER);
  const [description, setDescription] = useState("");
  const [credit, setCredit] = useState("0");
  const [refund, setRefund] = useState("0");
  const [offset, setOffset] = useState("0");
  const [tried, setTried] = useState(false);

  const chosen = fees
    .filter((x) => items[x.id]?.selected)
    .map((x) => ({ feeId: x.id, amount: items[x.id]!.amount.trim() }));
  const itemErrors = new Set(
    fees
      .filter((x) => items[x.id]?.selected)
      .filter((x) => !isDecimal(items[x.id]!.amount) || cmp(items[x.id]!.amount, x.amount?.amount) > 0)
      .map((x) => x.id),
  );
  const estimateInput = useDeferredValue(
    chosen.length && itemErrors.size === 0 ? { invoiceId, items: chosen } : undefined,
  );
  const estimateQ = useQuery(CreditNoteService.method.estimateCreditNote, estimateInput ?? { invoiceId }, {
    enabled: !!estimateInput,
  });
  const estimate = estimateInput ? estimateQ.data : undefined;
  const total = estimate?.creditNote?.totalAmount?.amount ?? "0";
  const maxCredit = estimate?.maxCreditableAmount?.amount ?? "0";
  const maxRefund = estimate?.maxRefundableAmount?.amount ?? "0";
  const maxOffset = estimate?.maxOffsettableAmount?.amount ?? "0";

  // Split a new total: offset what is due first, then credit, then refund.
  useEffect(() => {
    if (!estimate) return;
    const o = min(total, maxOffset);
    const c = min(sub(total, o), maxCredit);
    setOffset(o);
    setCredit(c);
    setRefund(sub(sub(total, o), c));
  }, [estimate, total, maxCredit, maxOffset]);

  const currency = inv?.currency ?? "";
  const money = (v: string) => f.money(v, currency);
  const splitErrors = [
    [credit, refund, offset].some((v) => !isDecimal(v)) && t("invoices.invalidDecimal"),
    cmp(credit, maxCredit) > 0 && t("creditNotes.creditTooHigh", { max: money(maxCredit) }),
    cmp(refund, maxRefund) > 0 && t("creditNotes.refundTooHigh", { max: money(maxRefund) }),
    cmp(offset, maxOffset) > 0 && t("creditNotes.offsetTooHigh", { max: money(maxOffset) }),
    estimate &&
      cmp(add(credit, refund, offset), total) !== 0 &&
      t("creditNotes.splitMismatch", { total: money(total) }),
  ].filter((x): x is string => !!x);
  const valid = !!estimate && chosen.length > 0 && itemErrors.size === 0 && splitErrors.length === 0;
  const create = useMutation(CreditNoteService.method.createCreditNote);

  const back = () => navigate({ to: "/o/$org/invoices/$invoiceId", params: { org: org.id, invoiceId } });
  const submit = async () => {
    setTried(true);
    if (!valid) return;
    const res = await create.mutateAsync({
      creditNote: {
        invoiceId,
        reason,
        description: description.trim() || undefined,
        items: chosen,
        creditAmount: { currency, amount: credit },
        refundAmount: { currency, amount: refund },
        offsetAmount: { currency, amount: offset },
      },
    });
    await queryClient.invalidateQueries();
    toast(t("creditNotes.created"), { type: "success" });
    await navigate({
      to: "/o/$org/credit-notes/$creditNoteId",
      params: { org: org.id, creditNoteId: res.creditNote?.id ?? "" },
    });
  };
  const toggleAll = (on: boolean) =>
    setItems((s) => Object.fromEntries(Object.entries(s).map(([k, v]) => [k, { ...v, selected: on }])));
  const feeName = (x: Fee) => x.invoiceDisplayName || x.billableMetricCode || t(feeTypeKey(x.feeType));

  if (!invoiceId) return <Callout tone="danger">{t("creditNotes.noInvoice")}</Callout>;
  return (
    <FormPage
      title={t("creditNotes.new")}
      description={inv ? t("creditNotes.newHint", { number: invoiceNumber(inv) }) : undefined}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/invoices" params={{ org: org.id }}>
              {t("invoices.title")}
            </Link>,
            <Link key="inv" to="/o/$org/invoices/$invoiceId" params={{ org: org.id, invoiceId }}>
              {inv ? invoiceNumber(inv) : "…"}
            </Link>,
            t("creditNotes.new"),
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
            {t("creditNotes.issue")}
          </Button>
        </>
      }
    >
      <FormSection title={t("creditNotes.reasonLabel")}>
        <Field label={t("creditNotes.reasonLabel")}>
          <Select
            options={enumValues(CreditNoteReason).map((v) => ({
              value: enumKey(CreditNoteReason, v),
              label: t(reasonKey(v)),
            }))}
            value={enumKey(CreditNoteReason, reason)}
            onValueChange={(v) =>
              setReason(enumValues(CreditNoteReason).find((x) => enumKey(CreditNoteReason, x) === v) ?? reason)
            }
          />
        </Field>
        <Field label={t("common.description")} optional>
          <Textarea value={description} onChange={(e) => setDescription(e.target.value)} maxLength={1024} />
        </Field>
      </FormSection>
      <FormSection title={t("creditNotes.items")} description={t("creditNotes.itemsHint")}>
        {invQ.isPending ? (
          <Skeleton className="h-24 w-full" />
        ) : fees.length === 0 ? (
          <p className="text-callout text-fg-muted">{t("invoices.noFees")}</p>
        ) : (
          <Card>
            <div className="flex flex-col divide-y divide-border">
              <div className="pb-2">
                <Checkbox
                  label={t("creditNotes.selectAll")}
                  checked={fees.every((x) => items[x.id]?.selected)}
                  onCheckedChange={toggleAll}
                />
              </div>
              {fees.map((x) => {
                const it = items[x.id];
                if (!it) return null;
                return (
                  <div key={x.id} className="flex flex-wrap items-center gap-3 py-2.5">
                    <Checkbox
                      className="min-w-0 flex-1"
                      label={feeName(x)}
                      description={t("creditNotes.feeMax", { amount: money(x.amount?.amount ?? "0") })}
                      checked={it.selected}
                      onCheckedChange={(c) => setItems((s) => ({ ...s, [x.id]: { ...it, selected: c } }))}
                    />
                    <div className="w-40">
                      <Input
                        size="sm"
                        aria-label={t("common.amount")}
                        value={it.amount}
                        disabled={!it.selected}
                        onChange={(e) => setItems((s) => ({ ...s, [x.id]: { ...it, amount: e.target.value } }))}
                        inputMode="decimal"
                        suffix={currency}
                        mono
                        aria-invalid={itemErrors.has(x.id)}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          </Card>
        )}
        {itemErrors.size > 0 && <Callout tone="danger">{t("creditNotes.itemTooHigh")}</Callout>}
        {tried && chosen.length === 0 && <Callout tone="danger">{t("creditNotes.noItems")}</Callout>}
      </FormSection>
      {estimate && (
        <FormSection title={t("creditNotes.allocation")} description={t("creditNotes.allocationHint")}>
          <Card>
            <DescriptionList
              columns={3}
              items={[
                {
                  label: t("invoices.subTotalExcludingTaxes"),
                  value: <MoneyOf m={estimate.creditNote?.subTotalExcludingTaxesAmount} currency={currency} />,
                },
                {
                  label: t("invoices.taxes"),
                  value: <MoneyOf m={estimate.creditNote?.taxesAmount} currency={currency} />,
                },
                { label: t("creditNotes.total"), value: <strong>{money(total)}</strong> },
              ]}
            />
          </Card>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field
              label={t("creditNotes.creditedToBalance")}
              description={t("creditNotes.upTo", { max: money(maxCredit) })}
            >
              <Input
                value={credit}
                onChange={(e) => setCredit(e.target.value)}
                inputMode="decimal"
                suffix={currency}
                mono
              />
            </Field>
            <Field label={t("creditNotes.refunded")} description={t("creditNotes.upTo", { max: money(maxRefund) })}>
              <Input
                value={refund}
                onChange={(e) => setRefund(e.target.value)}
                inputMode="decimal"
                suffix={currency}
                mono
              />
            </Field>
            <Field label={t("creditNotes.offset")} description={t("creditNotes.upTo", { max: money(maxOffset) })}>
              <Input
                value={offset}
                onChange={(e) => setOffset(e.target.value)}
                inputMode="decimal"
                suffix={currency}
                mono
              />
            </Field>
          </div>
          {splitErrors.map((e) => (
            <Callout key={e} tone="danger">
              {e}
            </Callout>
          ))}
        </FormSection>
      )}
    </FormPage>
  );
}
