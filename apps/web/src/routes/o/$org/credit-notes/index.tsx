import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { RefundStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { CreditNoteReason, CreditNoteService, CreditStatus } from "@tanvo/proto/tanvo/creditnote/v1/credit_note_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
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
import { enumKey, enumName, enumValues } from "~/lib/proto.ts";
import { useBillingEntityField, useCurrencyField } from "../-filters.tsx";
import { FilteredEmpty } from "../invoices/-lib.tsx";
import { CreditNoteTable, reasonKey } from "./-lib.tsx";

/** The quick views of the credit note list, each an AIP-160 filter. */
const views = {
  all: "",
  credit: 'type = "credit"',
  refund: 'type = "refund"',
  offset: 'type = "offset"',
  available: 'credit_status = "available"',
  voided: 'credit_status = "voided"',
} as const;

type View = keyof typeof views;

/** The filters of the credit note list. */
const specs: FilterSpecs = {
  creditStatus: equals("credit_status"),
  refundStatus: equals("refund_status"),
  reason: equals("reason"),
  currency: equals("currency"),
  amount: amountRange("amount"),
  issued: dateRange("issuing_date"),
  invoiceNumber: equals("invoice_number"),
  entity: equals("billing_entity_id"),
  po: equals("purchase_order_number"),
  selfBilled: isTrue("self_billed"),
};

type CreditNotesSearch = { q?: string; view?: View } & FilterValues;

/** The filter of the credit note list for the page's view and filters. */
const creditNoteFilter = ({ q: _, view = "all", ...values }: CreditNotesSearch) =>
  filterOf(specs, values, views[view as View]);

export const Route = createFileRoute("/o/$org/credit-notes/")({
  validateSearch: (s: Record<string, unknown>): CreditNotesSearch => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    view: typeof s.view === "string" && s.view in views && s.view !== "all" ? (s.view as View) : undefined,
    ...filterValues(specs, s),
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, CreditNoteService.method.listCreditNotes, {
      search: deps.q,
      filter: creditNoteFilter(deps),
    }),
  component: CreditNotes,
});

function CreditNotes() {
  const t = useT();
  const navigate = useNavigate({ from: Route.fullPath });
  const search = Route.useSearch();
  const { q, view = "all" } = search;
  const filter = creditNoteFilter(search);
  const fields = useCreditNoteFilterFields();
  return (
    <Main>
      <PageHeader
        title={t("creditNotes.title")}
        description={t("creditNotes.description")}
        actions={<ExportButton kind="creditNotes" filter={filter} search={q} />}
      />
      <Toolbar>
        <SearchField placeholder={t("creditNotes.searchPlaceholder")} />
        <div className="overflow-x-auto">
          <Segmented
            size="sm"
            aria-label={t("creditNotes.view")}
            value={view}
            onValueChange={(v) =>
              navigate({
                search: (s: CreditNotesSearch) => ({ ...s, view: v === "all" ? undefined : v }),
                replace: true,
              })
            }
            options={(Object.keys(views) as View[]).map((v) => ({ value: v, label: t(`creditNotes.view.${v}`) }))}
          />
        </div>
        <ListFilters fields={fields} />
      </Toolbar>
      <CreditNoteTable
        label={t("creditNotes.title")}
        filter={filter}
        search={q}
        empty={
          q || filter ? (
            <FilteredEmpty />
          ) : (
            <EmptyState
              icon="creditNotes"
              title={t("creditNotes.emptyTitle")}
              description={t("creditNotes.emptyHint")}
            />
          )
        }
      />
    </Main>
  );
}

/** The fields of the credit note list's filter popover. */
function useCreditNoteFilterFields(): (FilterField | null)[] {
  const t = useT();
  return [
    {
      key: "creditStatus",
      label: t("filters.creditStatus"),
      kind: "select",
      options: enumValues(CreditStatus).map((v) => ({
        value: enumName(CreditStatus, v),
        label: t(`creditNotes.credit.${enumKey(CreditStatus, v)}` as MessageKey),
      })),
    },
    {
      key: "refundStatus",
      label: t("filters.refundStatus"),
      kind: "select",
      options: enumValues(RefundStatus).map((v) => ({
        value: enumName(RefundStatus, v),
        label: t(`creditNotes.refund.${enumKey(RefundStatus, v)}` as MessageKey),
      })),
    },
    {
      key: "reason",
      label: t("filters.reason"),
      kind: "select",
      options: enumValues(CreditNoteReason).map((v) => ({
        value: enumName(CreditNoteReason, v),
        label: t(reasonKey(v)),
      })),
    },
    useCurrencyField(t("filters.currency")),
    { key: "amount", label: t("filters.amount"), kind: "amount", hint: t("filters.amountHint") },
    { key: "issued", label: t("filters.issuingDate"), kind: "dates" },
    { key: "invoiceNumber", label: t("filters.invoiceNumber"), kind: "text", mono: true },
    useBillingEntityField(t("filters.billingEntity")),
    { key: "po", label: t("filters.purchaseOrder"), kind: "text", mono: true },
    { key: "selfBilled", label: t("filters.selfBilled"), kind: "boolean" },
  ];
}
