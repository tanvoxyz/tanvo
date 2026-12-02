import { createFileRoute } from "@tanstack/react-router";
import { OrderType, QuoteService, QuoteVersionStatus } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { enumKey, enumValues } from "~/lib/proto.ts";
import { FilteredEmpty } from "../invoices/-lib.tsx";
import { FilterSelect, filterSearch, useFilter } from "../plans/-kit.tsx";
import { filterOf, orderTypeKey, QuotesTabs, QuoteTable } from "./-lib.tsx";

/** The search of the page: its filters. */
const search = filterSearch(["status", "type"]);

export const Route = createFileRoute("/o/$org/quotes/")({
  validateSearch: search,
  loaderDeps: ({ search: s }) => search(s),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, QuoteService.method.listQuotes, {
      search: deps.q,
      filter: filterOf({ status: deps.status, order_type: deps.type }),
    }),
  component: Quotes,
});

function Quotes() {
  const t = useT();
  const org = useOrg();
  const q = useListSearch();
  const status = useFilter("status");
  const type = useFilter("type");
  const filter = filterOf({ status, order_type: type });
  const create = org.can("quotes:create") && (
    <ButtonLink to="/o/$org/quotes/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("quotes.new")}
    </ButtonLink>
  );
  return (
    <Main>
      <PageHeader title={t("quotes.title")} description={t("quotes.description")} actions={create} />
      <QuotesTabs />
      <Toolbar className="pt-4">
        <SearchField placeholder={t("quotes.searchQuotes")} />
        <FilterSelect
          name="status"
          label={t("common.status")}
          allLabel={t("quotes.allStatuses")}
          options={enumValues(QuoteVersionStatus).map((s) => {
            const key = enumKey(QuoteVersionStatus, s);
            return { value: key, label: t(`quotes.status.${key}` as MessageKey) };
          })}
        />
        <FilterSelect
          name="type"
          label={t("quotes.orderType")}
          allLabel={t("quotes.allOrderTypes")}
          options={enumValues(OrderType).map((v) => ({
            value: enumKey(OrderType, v).replace(/[A-Z]/g, (c) => `_${c.toLowerCase()}`),
            label: t(orderTypeKey(v)),
          }))}
        />
      </Toolbar>
      <QuoteTable
        label={t("quotes.title")}
        filter={filter}
        search={q}
        empty={
          filter || q ? (
            <FilteredEmpty />
          ) : (
            <EmptyState
              icon="quotes"
              title={t("quotes.emptyTitle")}
              description={t("quotes.emptyHint")}
              actions={create}
            />
          )
        }
      />
    </Main>
  );
}
