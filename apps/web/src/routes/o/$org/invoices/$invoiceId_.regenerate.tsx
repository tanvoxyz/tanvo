import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { type Invoice, InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs, DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { FormPage, FormSection } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { feeTypeKey, invoiceNumber, MoneyOf } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId_/regenerate")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, InvoiceService.method.getInvoice, { invoiceId: params.invoiceId }),
  component: RegenerateInvoice,
});

const decimal = /^\d+(\.\d+)?$/;

type Line = { feeId: string; name: string; units: string; unitAmount: string; label: string };

function RegenerateInvoice() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { invoiceId } = Route.useParams();
  const inv = useSuspenseQuery(InvoiceService.method.getInvoice, { invoiceId }).data.invoice!;
  const [lines, setLines] = useState<Line[]>(() =>
    inv.fees.map((f) => ({
      feeId: f.id,
      name: f.invoiceDisplayName,
      units: f.units,
      unitAmount: f.unitAmount,
      label: f.invoiceDisplayName || f.billableMetricCode || t(feeTypeKey(f.feeType)),
    })),
  );
  const [po, setPo] = useState(inv.purchaseOrderNumber);
  const [preview, setPreview] = useState<Invoice>();
  const regenerate = useMutation(InvoiceService.method.regenerateInvoice);
  const set = (i: number, patch: Partial<Line>) => {
    setPreview(undefined);
    setLines((ls) => ls.map((l, j) => (j === i ? { ...l, ...patch } : l)));
  };
  const valid = lines.every((l) => decimal.test(l.units) && (!l.unitAmount || decimal.test(l.unitAmount)));
  const request = (validateOnly: boolean) => ({
    invoiceId,
    validateOnly,
    purchaseOrderNumber: po.trim() || undefined,
    fees: lines.map((l) => ({
      feeId: l.feeId,
      units: l.units,
      unitAmount: l.unitAmount || undefined,
      invoiceDisplayName: l.name.trim() || undefined,
    })),
  });
  const params = { org: org.id, invoiceId };
  const back = () => navigate({ to: "/o/$org/invoices/$invoiceId", params });
  const submit = async () => {
    if (!valid) return;
    const res = await regenerate.mutateAsync(request(false));
    await queryClient.invalidateQueries();
    toast(t("invoices.regenerated"), { type: "success" });
    await navigate({
      to: "/o/$org/invoices/$invoiceId",
      params: { org: org.id, invoiceId: res.invoice?.id ?? invoiceId },
    });
  };
  const number = invoiceNumber(inv);
  return (
    <FormPage
      title={t("invoices.regenerateTitle", { number })}
      description={t("invoices.regenerateHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/invoices" params={{ org: org.id }}>
              {t("invoices.title")}
            </Link>,
            <Link key="invoice" to="/o/$org/invoices/$invoiceId" params={params}>
              {number}
            </Link>,
            t("invoices.regenerate"),
          ]}
        />
      }
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button
            disabled={!valid}
            loading={regenerate.isPending && !preview}
            onClick={async () => setPreview((await regenerate.mutateAsync(request(true))).invoice)}
          >
            {t("invoices.preview")}
          </Button>
          <Button type="submit" variant="primary" disabled={!valid} loading={regenerate.isPending}>
            {t("invoices.regenerate")}
          </Button>
        </>
      }
    >
      <FormSection title={t("invoices.fees")} description={t("invoices.regenerateFeesHint")}>
        {lines.length === 0 && <p className="text-callout text-fg-muted">{t("invoices.noFees")}</p>}
        {lines.map((l, i) => (
          <Card key={l.feeId}>
            <div className="flex flex-col gap-3">
              <div className="font-medium text-fg">{l.label}</div>
              <div className="grid gap-3 sm:grid-cols-[2fr_1fr_1fr]">
                <Field label={t("invoices.lineName")} optional>
                  <Input size="sm" value={l.name} onChange={(e) => set(i, { name: e.target.value })} maxLength={255} />
                </Field>
                <Field label={t("invoices.units")}>
                  <Input
                    size="sm"
                    value={l.units}
                    onChange={(e) => set(i, { units: e.target.value })}
                    inputMode="decimal"
                    mono
                  />
                </Field>
                <Field label={t("invoices.unitPrice")} optional>
                  <Input
                    size="sm"
                    value={l.unitAmount}
                    onChange={(e) => set(i, { unitAmount: e.target.value })}
                    inputMode="decimal"
                    suffix={inv.currency}
                    mono
                  />
                </Field>
              </div>
            </div>
          </Card>
        ))}
      </FormSection>
      <FormSection title={t("invoices.purchaseOrder")}>
        <Field label={t("invoices.purchaseOrder")} optional>
          <Input value={po} onChange={(e) => setPo(e.target.value)} maxLength={255} />
        </Field>
      </FormSection>
      {preview && (
        <FormSection title={t("invoices.preview")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("invoices.feesAmount"), value: <MoneyOf m={preview.feesAmount} currency={inv.currency} /> },
                { label: t("invoices.taxes"), value: <MoneyOf m={preview.taxesAmount} currency={inv.currency} /> },
                {
                  label: t("invoices.subTotalExcludingTaxes"),
                  value: <MoneyOf m={preview.subTotalExcludingTaxesAmount} currency={inv.currency} />,
                },
                { label: t("invoices.total"), value: <MoneyOf m={preview.totalAmount} currency={inv.currency} /> },
              ]}
            />
          </Card>
        </FormSection>
      )}
    </FormPage>
  );
}
