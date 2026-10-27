import { useMutation, useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { type Customer, CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Combobox } from "@tanvo/ui/combobox";
import { Field } from "@tanvo/ui/field";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useRef, useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { currencyItems } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { customerName } from "../customers/-lib.ts";
import { AddOnPicker, CustomerPicker } from "./-pickers.tsx";

type NewInvoiceSearch = { customerId?: string };

export const Route = createFileRoute("/o/$org/invoices/new")({
  validateSearch: (s: Record<string, unknown>): NewInvoiceSearch => ({
    customerId: typeof s.customerId === "string" && s.customerId ? s.customerId : undefined,
  }),
  component: NewInvoice,
});

const decimal = /^\d+(\.\d+)?$/;

type Line = { key: number; addOnId: string; units: string; unitAmount: string; name: string; description: string };

const blank = (key: number): Line => ({ key, addOnId: "", units: "1", unitAmount: "", name: "", description: "" });

function NewInvoice() {
  const t = useT();
  const f = useFormat();
  const { locale } = useI18n();
  const org = useOrg();
  const navigate = useNavigate();
  const { customerId } = Route.useSearch();
  const preset = useQuery(
    CustomerService.method.getCustomer,
    { customerId: customerId ?? "" },
    { enabled: !!customerId },
  ).data?.customer;
  const [customer, setCustomer] = useState<Customer>();
  useEffect(() => {
    if (preset) setCustomer(preset);
  }, [preset]);
  const [currency, setCurrency] = useState("");
  useEffect(() => {
    if (customer?.currency) setCurrency(customer.currency);
  }, [customer]);
  const seq = useRef(0);
  const [lines, setLines] = useState<Line[]>(() => [blank(0)]);
  const [po, setPo] = useState("");
  const [skipPayment, setSkipPayment] = useState(false);
  const [tried, setTried] = useState(false);
  const create = useMutation(InvoiceService.method.createInvoice);

  const set = (key: number, patch: Partial<Line>) =>
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)));
  const lineValid = (l: Line) => !!l.addOnId && decimal.test(l.units) && (!l.unitAmount || decimal.test(l.unitAmount));
  const valid = !!customer && !!currency && lines.length > 0 && lines.every(lineValid);
  // An estimate before taxes and coupons, for display only.
  const estimate = lines.reduce((s, l) => s + Number(l.units || 0) * Number(l.unitAmount || 0), 0);

  const back = () =>
    customerId
      ? navigate({ to: "/o/$org/customers/$customerId/invoices", params: { org: org.id, customerId } })
      : navigate({ to: "/o/$org/invoices", params: { org: org.id } });
  const submit = async () => {
    setTried(true);
    if (!valid || !customer) return;
    const res = await create.mutateAsync({
      customerId: customer.id,
      currency,
      skipAutomaticPayment: skipPayment,
      purchaseOrderNumber: po.trim() || undefined,
      fees: lines.map((l) => ({
        addOnId: l.addOnId,
        units: l.units,
        unitAmount: l.unitAmount || undefined,
        invoiceDisplayName: l.name.trim() || undefined,
        description: l.description.trim() || undefined,
      })),
    });
    toast(t("invoices.created"), { type: "success" });
    await navigate({ to: "/o/$org/invoices/$invoiceId", params: { org: org.id, invoiceId: res.invoice?.id ?? "" } });
  };

  return (
    <FormPage
      title={t("invoices.new")}
      description={t("invoices.newHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            customer && customerId ? (
              <Link key="c" to="/o/$org/customers/$customerId" params={{ org: org.id, customerId }}>
                {customerName(customer)}
              </Link>
            ) : (
              <Link key="list" to="/o/$org/invoices" params={{ org: org.id }}>
                {t("invoices.title")}
              </Link>
            ),
            t("invoices.new"),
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
            {t("invoices.createInvoice")}
          </Button>
        </>
      }
    >
      <FormSection title={t("invoices.customer")}>
        <FieldRow>
          <Field label={t("invoices.customer")} error={tried && !customer ? t("common.required") : undefined}>
            {customerId ? (
              <Input value={customer ? customerName(customer) : ""} readOnly disabled />
            ) : (
              <CustomerPicker value={customer} onChange={setCustomer} />
            )}
          </Field>
          <Field
            label={t("common.currency")}
            description={customer?.currency ? t("invoices.currencyLocked") : undefined}
            error={tried && !currency ? t("common.required") : undefined}
          >
            <Combobox
              aria-label={t("common.currency")}
              items={currencyItems(locale)}
              value={currencyItems(locale).find((c) => c.value === currency) ?? null}
              onValueChange={(c) => setCurrency(c?.value ?? "")}
              disabled={!!customer?.currency}
              placeholder={t("common.select")}
            />
          </Field>
        </FieldRow>
      </FormSection>
      <FormSection title={t("invoices.items")} description={t("invoices.itemsHint")}>
        {lines.map((l) => (
          <Card key={l.key}>
            <div className="flex flex-col gap-3">
              <div className="flex items-start gap-2">
                <Field
                  label={t("invoices.addOn")}
                  className="flex-1"
                  error={tried && !l.addOnId ? t("common.required") : undefined}
                >
                  <AddOnPicker
                    value={l.addOnId}
                    onChange={(a) =>
                      set(l.key, {
                        addOnId: a?.id ?? "",
                        unitAmount: a?.amount?.amount ?? l.unitAmount,
                        name: l.name || a?.invoiceDisplayName || "",
                      })
                    }
                  />
                </Field>
                {lines.length > 1 && (
                  <Button
                    variant="ghost"
                    icon="delete"
                    className="mt-6"
                    aria-label={t("common.remove")}
                    onClick={() => setLines((ls) => ls.filter((x) => x.key !== l.key))}
                  />
                )}
              </div>
              <div className="grid gap-3 sm:grid-cols-[1fr_1fr_2fr]">
                <Field
                  label={t("invoices.units")}
                  error={tried && !decimal.test(l.units) ? t("invoices.invalidDecimal") : undefined}
                >
                  <Input
                    value={l.units}
                    onChange={(e) => set(l.key, { units: e.target.value })}
                    inputMode="decimal"
                    mono
                  />
                </Field>
                <Field
                  label={t("invoices.unitPrice")}
                  error={
                    tried && l.unitAmount && !decimal.test(l.unitAmount) ? t("invoices.invalidDecimal") : undefined
                  }
                >
                  <Input
                    value={l.unitAmount}
                    onChange={(e) => set(l.key, { unitAmount: e.target.value })}
                    inputMode="decimal"
                    suffix={currency}
                    mono
                  />
                </Field>
                <Field label={t("invoices.lineName")} optional>
                  <Input value={l.name} onChange={(e) => set(l.key, { name: e.target.value })} maxLength={255} />
                </Field>
              </div>
              <Field label={t("common.description")} optional>
                <Input
                  value={l.description}
                  onChange={(e) => set(l.key, { description: e.target.value })}
                  maxLength={1024}
                />
              </Field>
            </div>
          </Card>
        ))}
        <div className="flex items-center justify-between gap-3">
          <Button icon="add" size="sm" onClick={() => setLines((ls) => [...ls, blank(++seq.current)])}>
            {t("invoices.addItem")}
          </Button>
          {currency && (
            <span className="text-callout text-fg-muted">
              {t("invoices.estimate", { amount: f.money(estimate.toFixed(2), currency) })}
            </span>
          )}
        </div>
      </FormSection>
      <FormSection title={t("invoices.settings")}>
        <Field label={t("invoices.purchaseOrder")} optional>
          <Input value={po} onChange={(e) => setPo(e.target.value)} maxLength={255} />
        </Field>
        <Switch
          label={t("invoices.skipAutomaticPayment")}
          description={t("invoices.skipAutomaticPaymentHint")}
          checked={skipPayment}
          onCheckedChange={setSkipPayment}
        />
      </FormSection>
    </FormPage>
  );
}
