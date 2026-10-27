import { createFileRoute } from "@tanstack/react-router";
import { OrderFormStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { enumKey, enumValues } from "~/lib/proto.ts";
import { FilteredEmpty } from "../../invoices/-lib.tsx";
import { FilterSelect, filterSearch, useFilter } from "../../plans/-kit.tsx";
import { filterOf, OrderFormTable, QuotesTabs } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/order-forms/")({
  validateSearch: filterSearch(["status"]),
  component: OrderForms,
});

function OrderForms() {
  const t = useT();
  const q = useListSearch();
  const status = useFilter("status");
  const filter = filterOf({ status });
  return (
    <Main>
      <PageHeader title={t("quotes.title")} description={t("quotes.description")} />
      <QuotesTabs />
      <Toolbar className="pt-4">
        <SearchField placeholder={t("quotes.searchNumber")} />
        <FilterSelect
          name="status"
          label={t("common.status")}
          allLabel={t("quotes.allStatuses")}
          options={enumValues(OrderFormStatus).map((s) => {
            const key = enumKey(OrderFormStatus, s);
            return { value: key, label: t(`quotes.orderFormStatus.${key}` as MessageKey) };
          })}
        />
      </Toolbar>
      <OrderFormTable
        label={t("quotes.tabOrderForms")}
        filter={filter}
        search={q}
        empty={
          filter || q ? (
            <FilteredEmpty />
          ) : (
            <EmptyState
              icon="orderForms"
              title={t("quotes.orderFormsEmptyTitle")}
              description={t("quotes.orderFormsEmptyHint")}
            />
          )
        }
      />
    </Main>
  );
}
