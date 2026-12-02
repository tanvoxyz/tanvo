import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { InvoiceService, InvoiceType } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import { toast } from "@tanvo/ui/toast";
import { ExportButton } from "~/components/export.tsx";
import { SearchField } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { enumKey, enumValues } from "~/lib/proto.ts";
import { FilteredEmpty, InvoiceTable, invoiceTypeKey } from "./-lib.tsx";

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

type InvoicesSearch = { q?: string; view?: View; type?: string };

export const Route = createFileRoute("/o/$org/invoices/")({
  validateSearch: (s: Record<string, unknown>): InvoicesSearch => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    view: typeof s.view === "string" && s.view in invoiceViews && s.view !== "all" ? (s.view as View) : undefined,
    type: typeof s.type === "string" && s.type ? s.type : undefined,
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, InvoiceService.method.listInvoices, {
      search: deps.q,
      filter: invoiceFilter(deps),
    }),
  component: Invoices,
});

/** The filter of the invoices list for the page's view and type. */
const invoiceFilter = ({ view = "all", type }: InvoicesSearch) =>
  [invoiceViews[view], type ? `invoice_type = "${type}"` : ""].filter(Boolean).join(" AND ");

function Invoices() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate({ from: Route.fullPath });
  const { q, view = "all", type } = Route.useSearch();
  const filter = invoiceFilter({ view, type });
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

  const typeOptions = [
    { value: "", label: t("invoices.allTypes") },
    ...enumValues(InvoiceType).map((v) => ({ value: enumKey(InvoiceType, v), label: t(invoiceTypeKey(v)) })),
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
        <div className="w-44">
          <Select
            size="sm"
            aria-label={t("invoices.invoiceType")}
            options={typeOptions}
            value={type ?? ""}
            onValueChange={(v) => set({ type: v || undefined })}
          />
        </div>
      </Toolbar>
      <InvoiceTable
        label={t("invoices.title")}
        filter={filter}
        search={q}
        empty={
          q || filter ? (
            <FilteredEmpty />
          ) : (
            <EmptyState icon="invoices" title={t("invoices.emptyTitle")} description={t("invoices.emptyHint")} />
          )
        }
      />
    </Main>
  );
}
