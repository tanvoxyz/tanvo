import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { InvoiceService, InvoiceType } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import { toast } from "@tanvo/ui/toast";
import { ExportButton } from "~/components/export.tsx";
import {
  amountRange,
  dateRange,
  equals,
  type FilterField,
  type FilterSpecs,
  type FilterValues,
  filterOf,
  filterValues,
  isTrue,
  ListFilters,
} from "~/components/filters.tsx";
import { SearchField } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { enumName, enumValues } from "~/lib/proto.ts";
import { customerField, useBillingEntityField, useCurrencyField } from "../-filters.tsx";
import { FilteredEmpty, InvoiceTable, invoiceTypeKey, paymentStatusKey } from "./-lib.tsx";

/** The quick views of the invoice list, each an AIP-160 filter. */
const invoiceViews = {
  all: "",
  draft: 'status = "draft"',
  outstanding: 'status = "finalized" AND payment_status = "pending" OR payment_status = "failed"',
  overdue: "payment_overdue = true",
  paid: 'status = "finalized" AND payment_status = "succeeded"',
  voided: 'status = "voided"',
  failed: 'status = "failed"',
} as const;

type View = keyof typeof invoiceViews;

/** The filters of the invoice list; the customer is a field of the request. */
const specs: FilterSpecs = {
  customer: null,
  type: equals("invoice_type"),
  payment: equals("payment_status"),
  currency: equals("currency"),
  amount: amountRange("amount"),
  issued: dateRange("issuing_date"),
  overdue: isTrue("payment_overdue"),
  partial: isTrue("partially_paid"),
  dispute: isTrue("payment_dispute_lost"),
  settlement: equals("settlement"),
  entity: equals("billing_entity_id"),
  po: equals("purchase_order_number"),
  selfBilled: isTrue("self_billed"),
};

type InvoicesSearch = { q?: string; view?: View } & FilterValues;

export const Route = createFileRoute("/o/$org/invoices/")({
  validateSearch: (s: Record<string, unknown>): InvoicesSearch => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    view: typeof s.view === "string" && s.view in invoiceViews && s.view !== "all" ? (s.view as View) : undefined,
    ...filterValues(specs, s),
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, InvoiceService.method.listInvoices, {
      customerId: deps.customer,
      search: deps.q,
      filter: invoiceFilter(deps),
    }),
  component: Invoices,
});

/** The filter of the invoices list for the page's view and filters. */
const invoiceFilter = ({ view = "all", ...values }: InvoicesSearch) =>
  filterOf(specs, values, invoiceViews[view as View]);

function Invoices() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate({ from: Route.fullPath });
  const search = Route.useSearch();
  const { q, view = "all", customer } = search;
  const filter = invoiceFilter(search);
  const fields = useInvoiceFilterFields();
  const finalizeAll = useMutation(InvoiceService.method.finalizeAllInvoices);
  const retryAll = useMutation(InvoiceService.method.retryAllInvoices);
  const retryPayments = useMutation(InvoiceService.method.retryAllInvoicePayments);
  const queued = (n: number) => toast(t("invoices.queued", { count: n }), { type: "success" });

  const set = (patch: Partial<InvoicesSearch>) =>
    navigate({ search: (s: InvoicesSearch) => ({ ...s, ...patch }), replace: true });

  const items: MenuEntry[] = [
    {
      label: t("invoices.finalizeAll"),
      icon: "check",
      onClick: async () => queued((await finalizeAll.mutateAsync({})).queuedCount),
    },
    {
      label: t("invoices.retryAll"),
      icon: "refresh",
      onClick: async () => queued((await retryAll.mutateAsync({})).queuedCount),
    },
    {
      label: t("invoices.retryAllPayments"),
      icon: "payments",
      onClick: async () => queued((await retryPayments.mutateAsync({})).queuedCount),
    },
  ];

  return (
    <Main>
      <PageHeader
        title={t("invoices.title")}
        description={t("invoices.description")}
        actions={
          <>
            <ExportButton kind="invoices" filter={filter} search={q} />
            {org.can("invoices:update") && (
              <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
            )}
          </>
        }
      />
      <Toolbar>
        <SearchField placeholder={t("invoices.searchPlaceholder")} />
        <div className="overflow-x-auto">
          <Segmented
            size="sm"
            aria-label={t("invoices.view")}
            value={view}
            onValueChange={(v) => set({ view: v === "all" ? undefined : v })}
            options={(Object.keys(invoiceViews) as View[]).map((v) => ({ value: v, label: t(`invoices.view.${v}`) }))}
          />
        </div>
        <ListFilters fields={fields} />
      </Toolbar>
      <InvoiceTable
        label={t("invoices.title")}
        customerId={customer}
        filter={filter}
        search={q}
        empty={
          q || filter || customer ? (
            <FilteredEmpty />
          ) : (
            <EmptyState icon="invoices" title={t("invoices.emptyTitle")} description={t("invoices.emptyHint")} />
          )
        }
      />
    </Main>
  );
}

/** The fields of the invoice list's filter popover. */
function useInvoiceFilterFields(): (FilterField | null)[] {
  const t = useT();
  return [
    customerField(t("filters.customer")),
    {
      key: "type",
      label: t("filters.invoiceType"),
      kind: "select",
      options: enumValues(InvoiceType).map((v) => ({ value: enumName(InvoiceType, v), label: t(invoiceTypeKey(v)) })),
    },
    {
      key: "payment",
      label: t("filters.paymentStatus"),
      kind: "select",
      options: enumValues(PaymentStatus).map((v) => ({
        value: enumName(PaymentStatus, v),
        label: t(paymentStatusKey(v)),
      })),
    },
    useCurrencyField(t("filters.currency")),
    { key: "amount", label: t("filters.amount"), kind: "amount", hint: t("filters.amountHint") },
    { key: "issued", label: t("filters.issuingDate"), kind: "dates" },
    { key: "overdue", label: t("filters.overdue"), kind: "boolean" },
    { key: "partial", label: t("filters.partiallyPaid"), kind: "boolean" },
    { key: "dispute", label: t("filters.disputeLost"), kind: "boolean" },
    {
      key: "settlement",
      label: t("filters.settlement"),
      kind: "select",
      options: [
        { value: "payment", label: t("filters.settlement.payment") },
        { value: "credit_note", label: t("filters.settlement.creditNote") },
      ],
    },
    useBillingEntityField(t("filters.billingEntity")),
    { key: "po", label: t("filters.purchaseOrder"), kind: "text", mono: true },
    { key: "selfBilled", label: t("filters.selfBilled"), kind: "boolean" },
  ];
}
