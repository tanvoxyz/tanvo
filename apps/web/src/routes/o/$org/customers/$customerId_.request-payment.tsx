import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { InvoiceService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { PaymentRequestService } from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Checkbox } from "@tanvo/ui/checkbox";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { DateTime, Money } from "@tanvo/ui/money";
import { Breadcrumbs } from "@tanvo/ui/page";
import { Skeleton } from "@tanvo/ui/skeleton";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { FormPage, FormSection, QueryError } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dayOf } from "~/lib/proto.ts";
import { add } from "../invoices/-decimal.ts";
import { invoiceNumber, MoneyOf } from "../invoices/-lib.tsx";
import { customerName } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/customers/$customerId_/request-payment")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, CustomerService.method.getCustomer, { customerId: params.customerId }),
  component: RequestPayment,
});

function RequestPayment() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { customerId } = Route.useParams();
  const c = useSuspenseQuery(CustomerService.method.getCustomer, { customerId }).data.customer!;
  const q = useQuery(InvoiceService.method.listInvoices, {
    customerId,
    filter: 'status = "finalized" AND payment_overdue = true',
    pageSize: 100,
  });
  const invoices = q.data?.invoices ?? [];
  const [picked, setPicked] = useState<Set<string>>();
  const [email, setEmail] = useState(c.email);
  const create = useMutation(PaymentRequestService.method.createPaymentRequest);
  const selected = picked ?? new Set(invoices.map((i) => i.id));
  const chosen = invoices.filter((i) => selected.has(i.id));
  const currencies = new Set(chosen.map((i) => i.currency));
  const entities = new Set(chosen.map((i) => i.billingEntityId));
  const mixed = currencies.size > 1 || entities.size > 1;
  const total = chosen.length ? add(...chosen.map((i) => i.totalDueAmount?.amount ?? "0")) : "0";
  const valid = chosen.length > 0 && !mixed;
  const params = { org: org.id, customerId };
  const back = () => navigate({ to: "/o/$org/customers/$customerId/invoices", params });
  const toggle = (id: string, on: boolean) => {
    const next = new Set(selected);
    if (on) next.add(id);
    else next.delete(id);
    setPicked(next);
  };

  return (
    <FormPage
      title={t("customers.requestPayment")}
      description={t("customers.requestPaymentHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="list" to="/o/$org/customers" params={{ org: org.id }}>
              {t("customers.title")}
            </Link>,
            <Link key="c" to="/o/$org/customers/$customerId" params={params}>
              {customerName(c)}
            </Link>,
            t("customers.requestPayment"),
          ]}
        />
      }
      onSubmit={async () => {
        if (!valid) return;
        await create.mutateAsync({
          customerId,
          invoiceIds: chosen.map((i) => i.id),
          email: email.trim() || undefined,
        });
        await queryClient.invalidateQueries();
        toast(t("customers.paymentRequested"), { type: "success" });
        await back();
      }}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" icon="send" disabled={!valid} loading={create.isPending}>
            {t("customers.sendRequest")}
          </Button>
        </>
      }
    >
      <FormSection title={t("customers.overdueInvoices")} description={t("customers.overdueInvoicesHint")}>
        {q.isError ? (
          <QueryError error={q.error} retry={() => q.refetch()} />
        ) : q.isPending ? (
          <Skeleton className="h-32 w-full" />
        ) : invoices.length === 0 ? (
          <EmptyState
            compact
            icon="success"
            title={t("customers.noOverdue")}
            description={t("customers.noOverdueHint")}
          />
        ) : (
          <Card padded={false}>
            <ul className="divide-y divide-border">
              {invoices.map((i) => (
                <li key={i.id} className="flex items-center justify-between gap-3 px-4 py-3 text-callout">
                  <Checkbox
                    checked={selected.has(i.id)}
                    onCheckedChange={(on) => toggle(i.id, on)}
                    label={<span className="font-mono">{invoiceNumber(i)}</span>}
                    description={
                      <span>
                        {t("customers.dueOn")} <DateTime value={dayOf(i.paymentDueDate)} />
                      </span>
                    }
                  />
                  <MoneyOf m={i.totalDueAmount} currency={i.currency} className="font-mono" />
                </li>
              ))}
            </ul>
            <div className="flex items-center justify-between border-border border-t px-4 py-3 text-callout font-medium">
              <span>{t("customers.requestTotal", { count: chosen.length })}</span>
              {!mixed && chosen.length > 0 && <Money amount={total} currency={chosen[0]!.currency} />}
            </div>
          </Card>
        )}
        {mixed && <p className="text-callout text-danger-fg">{t("customers.requestMixed")}</p>}
      </FormSection>
      <FormSection title={t("customers.requestRecipient")}>
        <Field label={t("customers.email")} description={t("customers.requestEmailHint")}>
          <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        </Field>
      </FormSection>
    </FormPage>
  );
}
