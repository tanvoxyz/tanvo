import { createFileRoute } from "@tanstack/react-router";
import { PaymentService } from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import {
  dateRange,
  equals,
  type FilterField,
  type FilterSpecs,
  type FilterValues,
  filterOf,
  filterValues,
  ListFilters,
} from "~/components/filters.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { customerField, useCurrencyField } from "../-filters.tsx";
import { FilteredEmpty } from "../invoices/-lib.tsx";
import { PaymentTable } from "./-lib.tsx";

/** The filters of the payment list; the customer is a field of the request. */
const specs: FilterSpecs = {
  customer: null,
  currency: equals("currency"),
  created: dateRange("created_at"),
};

type PaymentsSearch = { q?: string } & FilterValues;

export const Route = createFileRoute("/o/$org/payments/")({
  validateSearch: (s: Record<string, unknown>): PaymentsSearch => ({ ...listSearch(s), ...filterValues(specs, s) }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps: { q, customer, ...values } }) =>
    prefetchList(context.queryClient, params.org, PaymentService.method.listPayments, {
      customerId: customer,
      search: q,
      filter: filterOf(specs, values),
    }),
  component: Payments,
});

function Payments() {
  const t = useT();
  const q = useListSearch();
  const { q: _, customer, ...values } = Route.useSearch();
  const filter = filterOf(specs, values);
  const fields: FilterField[] = [
    customerField(t("filters.customer")),
    useCurrencyField(t("filters.currency")),
    { key: "created", label: t("filters.createdAt"), kind: "dates" },
  ];
  return (
    <Main>
      <PageHeader title={t("payments.title")} description={t("payments.description")} />
      <Toolbar>
        <SearchField placeholder={t("payments.searchPlaceholder")} />
        <ListFilters fields={fields} />
      </Toolbar>
      <PaymentTable
        label={t("payments.title")}
        customerId={customer}
        filter={filter || undefined}
        search={q}
        empty={
          q || filter || customer ? (
            <FilteredEmpty />
          ) : (
            <EmptyState icon="payments" title={t("payments.emptyTitle")} description={t("payments.emptyHint")} />
          )
        }
      />
    </Main>
  );
}
