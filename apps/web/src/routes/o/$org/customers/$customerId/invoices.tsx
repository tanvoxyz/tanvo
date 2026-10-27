import { createFileRoute } from "@tanstack/react-router";
import { Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { ButtonLink } from "~/components/link.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useOrg } from "~/lib/org.tsx";
import { FilteredEmpty, InvoiceTable } from "../../invoices/-lib.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/invoices")({
  validateSearch: listSearch,
  component: CustomerInvoices,
});

function CustomerInvoices() {
  const t = useT();
  const org = useOrg();
  const { customerId } = Route.useParams();
  const q = useListSearch();
  const params = { org: org.id, customerId };
  return (
    <div className="px-6 py-6">
      <Section
        title={t("invoices.title")}
        actions={
          <>
            {org.can("payments:create") && (
              <ButtonLink size="sm" icon="mail" to="/o/$org/customers/$customerId/request-payment" params={params}>
                {t("customers.requestPayment")}
              </ButtonLink>
            )}
            {org.can("invoices:create") && (
              <ButtonLink
                size="sm"
                icon="add"
                to="/o/$org/invoices/new"
                params={{ org: org.id }}
                search={{ customerId }}
              >
                {t("invoices.new")}
              </ButtonLink>
            )}
          </>
        }
      >
        <SearchField placeholder={t("invoices.searchPlaceholder")} />
        <InvoiceTable
          label={t("invoices.title")}
          customerId={customerId}
          search={q}
          hideCustomer
          empty={
            q ? (
              <FilteredEmpty />
            ) : (
              <EmptyState icon="invoices" title={t("invoices.emptyTitle")} description={t("invoices.emptyHint")} />
            )
          }
        />
      </Section>
    </div>
  );
}
