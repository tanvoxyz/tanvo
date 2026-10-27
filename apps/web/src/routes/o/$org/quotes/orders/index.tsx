import { createFileRoute } from "@tanstack/react-router";
import { ExecutionMode, OrderStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { enumKey, enumValues } from "~/lib/proto.ts";
import { FilteredEmpty } from "../../invoices/-lib.tsx";
import { FilterSelect, filterSearch, useFilter } from "../../plans/-kit.tsx";
import { executionModeKey, filterOf, OrderTable, QuotesTabs } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/orders/")({
  validateSearch: filterSearch(["status", "mode"]),
  component: Orders,
});

const snake = (s: string) => s.replace(/[A-Z]/g, (c) => `_${c.toLowerCase()}`);

function Orders() {
  const t = useT();
  const q = useListSearch();
  const status = useFilter("status");
  const mode = useFilter("mode");
  const filter = filterOf({ status, execution_mode: mode });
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
          options={enumValues(OrderStatus).map((s) => {
            const key = enumKey(OrderStatus, s);
            return { value: key, label: t(`quotes.orderStatus.${key}` as MessageKey) };
          })}
        />
        <FilterSelect
          name="mode"
          label={t("quotes.executionModeLabel")}
          allLabel={t("quotes.allExecutionModes")}
          options={enumValues(ExecutionMode).map((m) => ({
            value: snake(enumKey(ExecutionMode, m)),
            label: t(executionModeKey(m)),
          }))}
        />
      </Toolbar>
      <OrderTable
        label={t("quotes.tabOrders")}
        filter={filter}
        search={q}
        empty={
          filter || q ? (
            <FilteredEmpty />
          ) : (
            <EmptyState icon="orders" title={t("quotes.ordersEmptyTitle")} description={t("quotes.ordersEmptyHint")} />
          )
        }
      />
    </Main>
  );
}
