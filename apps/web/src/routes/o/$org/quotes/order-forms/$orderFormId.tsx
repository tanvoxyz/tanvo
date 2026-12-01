import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { OrderFormService, OrderFormStatus, QuoteService } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Loader, LoadingValue } from "@tanvo/ui/loader";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Breadcrumbs, DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { CustomerName, openUrl } from "../../invoices/-lib.tsx";
import { ItemsView } from "../-billing.tsx";
import { itemsOf } from "../-items.ts";
import {
  OrderFormStatusBadge,
  OrderTable,
  orderFormVoidReasonKey,
  orderTypeKey,
  QuoteRef,
  useOrderFormPdf,
} from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/order-forms/$orderFormId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, OrderFormService.method.getOrderForm, {
      orderFormId: params.orderFormId,
    }),
  component: OrderFormDetail,
});

function OrderFormDetail() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { orderFormId } = Route.useParams();
  const form = useSuspenseQuery(OrderFormService.method.getOrderForm, { orderFormId }).data.orderForm!;
  const quote = useQuery(QuoteService.method.getQuote, { quoteId: form.quoteId }).data?.quote;
  const version = useQuery(QuoteService.method.getQuoteVersion, {
    quoteId: form.quoteId,
    versionId: form.quoteVersionId,
  }).data?.version;
  const [voiding, setVoiding] = useState(false);
  const voidForm = useMutation(OrderFormService.method.voidOrderForm);
  const generated = form.status === OrderFormStatus.GENERATED;
  const pdf = useOrderFormPdf(orderFormId);
  const items: MenuEntry[] = [
    {
      label: t("quotes.viewQuote"),
      icon: "quotes",
      render: (
        <Link
          to="/o/$org/quotes/$quoteId/versions/$versionId"
          params={{ org: org.id, quoteId: form.quoteId, versionId: form.quoteVersionId }}
        />
      ),
    },
    { label: t("quotes.downloadPdf"), icon: "download", onClick: pdf.run },
    ...(form.signedDocumentUrl
      ? [
          {
            label: t("quotes.downloadSigned"),
            icon: "download" as const,
            onClick: () => openUrl(form.signedDocumentUrl),
          },
        ]
      : []),
    ...(generated && org.can("order_forms:void")
      ? ([
          "separator",
          { label: t("quotes.voidOrderForm"), icon: "void", danger: true, onClick: () => setVoiding(true) },
        ] as MenuEntry[])
      : []),
  ];

  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/quotes/order-forms" params={{ org: org.id }}>
                {t("quotes.tabOrderForms")}
              </Link>,
              form.number,
            ]}
          />
        }
        title={<span className="font-mono">{form.number}</span>}
        badges={<OrderFormStatusBadge status={form.status} />}
        description={<CustomerName id={form.customerId} />}
        actions={
          <>
            {generated && org.can("order_forms:sign") && (
              <ButtonLink
                to="/o/$org/quotes/order-forms/$orderFormId/sign"
                params={{ org: org.id, orderFormId }}
                variant="primary"
                icon="check"
              >
                {t("quotes.markSigned")}
              </ButtonLink>
            )}
            <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
          </>
        }
      />
      <div className="flex flex-col gap-6 px-6 pb-10">
        <Section title={t("common.details")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("quotes.number"), value: <span className="font-mono">{form.number}</span> },
                {
                  label: t("quotes.customer"),
                  value: (
                    <Link
                      to="/o/$org/customers/$customerId"
                      params={{ org: org.id, customerId: form.customerId }}
                      className="hover:underline"
                    >
                      <CustomerName id={form.customerId} />
                    </Link>
                  ),
                },
                {
                  label: t("quotes.orderType"),
                  value: quote ? t(orderTypeKey(quote.orderType)) : <LoadingValue />,
                },
                {
                  label: t("quotes.sourceQuote"),
                  value: (
                    <Link
                      to="/o/$org/quotes/$quoteId/versions/$versionId"
                      params={{ org: org.id, quoteId: form.quoteId, versionId: form.quoteVersionId }}
                      className="hover:underline"
                    >
                      <QuoteRef quoteId={form.quoteId} versionId={form.quoteVersionId} number={form.quoteNumber} />
                    </Link>
                  ),
                },
                {
                  label: t("quotes.expiresAt"),
                  value: form.expiresAt ? <DateTime value={dateOf(form.expiresAt)} time /> : t("quotes.noExpiry"),
                },
                form.signedAt && {
                  label: t("quotes.signedAt"),
                  value: <DateTime value={dateOf(form.signedAt)} time />,
                },
                form.voidedAt && {
                  label: t("quotes.voidedAt"),
                  value: (
                    <span>
                      <DateTime value={dateOf(form.voidedAt)} time />
                      {form.voidReason ? ` · ${t(orderFormVoidReasonKey(form.voidReason))}` : ""}
                    </span>
                  ),
                },
                !!form.signedDocumentUrl && {
                  label: t("quotes.signedDocument"),
                  value: (
                    <a
                      href={form.signedDocumentUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="text-accent-fg underline"
                    >
                      {t("quotes.downloadSigned")}
                    </a>
                  ),
                },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(form.createdAt)} time /> },
              ]}
            />
          </Card>
        </Section>
        <Section title={t("quotes.billingItems")}>
          {quote ? (
            <ItemsView
              orderType={quote.orderType}
              items={itemsOf(form.billingSnapshot)}
              currency={version?.currency ?? ""}
            />
          ) : (
            <Loader compact className="min-h-24" />
          )}
        </Section>
        {org.can("orders:read") && (
          <Section title={t("quotes.tabOrders")}>
            <OrderTable
              label={t("quotes.tabOrders")}
              filter={`order_form_number = "${form.number}"`}
              hideCustomer
              empty={
                <EmptyState
                  compact
                  icon="orders"
                  title={t("quotes.ordersEmptyTitle")}
                  description={t("quotes.orderFormOrdersEmptyHint")}
                />
              }
            />
          </Section>
        )}
      </div>
      <Confirm
        open={voiding}
        onOpenChange={setVoiding}
        danger
        title={t("quotes.voidOrderFormTitle", { number: form.number })}
        description={t("quotes.voidOrderFormHint")}
        confirmLabel={t("quotes.voidOrderForm")}
        onConfirm={async () => {
          await voidForm.mutateAsync({ orderFormId });
          await queryClient.invalidateQueries();
          toast(t("quotes.orderFormVoided"), { type: "success" });
        }}
      />
    </Main>
  );
}
