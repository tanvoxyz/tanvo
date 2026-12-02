import { createFileRoute } from "@tanstack/react-router";
import { PaymentService } from "@tanvo/proto/tanvo/payment/v1/payment_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { FilteredEmpty } from "../invoices/-lib.tsx";
import { PaymentTable } from "./-lib.tsx";

export const Route = createFileRoute("/o/$org/payments/")({
  validateSearch: listSearch,
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, PaymentService.method.listPayments, { search: deps.q }),
  component: Payments,
});

function Payments() {
  const t = useT();
  const q = useListSearch();
  return (
    <Main>
      <PageHeader title={t("payments.title")} description={t("payments.description")} />
      <Toolbar>
        <SearchField placeholder={t("payments.searchPlaceholder")} />
      </Toolbar>
      <PaymentTable
        label={t("payments.title")}
        search={q}
        empty={
          q ? (
            <FilteredEmpty />
          ) : (
            <EmptyState icon="payments" title={t("payments.emptyTitle")} description={t("payments.emptyHint")} />
          )
        }
      />
    </Main>
  );
}
