import { createFileRoute } from "@tanstack/react-router";
import { Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { QuoteTable } from "../../quotes/-lib.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/quotes")({
  component: CustomerQuotes,
});

function CustomerQuotes() {
  const t = useT();
  const org = useOrg();
  const { customerId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <Section
        title={t("quotes.title")}
        actions={
          org.can("quotes:create") && (
            <ButtonLink size="sm" icon="add" to="/o/$org/quotes/new" params={{ org: org.id }} search={{ customerId }}>
              {t("quotes.new")}
            </ButtonLink>
          )
        }
      >
        <QuoteTable
          label={t("quotes.title")}
          filter={`customer_id = "${customerId}"`}
          hideCustomer
          empty={
            <EmptyState icon="quotes" title={t("quotes.emptyTitle")} description={t("quotes.customerEmptyHint")} />
          }
        />
      </Section>
    </div>
  );
}
