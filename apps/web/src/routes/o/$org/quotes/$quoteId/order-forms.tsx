import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { QuoteService } from "@tanvo/proto/tanvo/quote/v1/quote_pb";
import { Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { OrderFormTable } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/quotes/$quoteId/order-forms")({
  component: QuoteOrderForms,
});

function QuoteOrderForms() {
  const t = useT();
  const { quoteId } = Route.useParams();
  const quote = useSuspenseQuery(QuoteService.method.getQuote, { quoteId }).data.quote!;
  return (
    <div className="px-6 py-6">
      <Section title={t("quotes.tabOrderForms")}>
        <OrderFormTable
          label={t("quotes.tabOrderForms")}
          filter={`quote_number = "${quote.number}"`}
          hideCustomer
          empty={
            <EmptyState
              compact
              icon="orderForms"
              title={t("quotes.orderFormsEmptyTitle")}
              description={t("quotes.quoteOrderFormsEmptyHint")}
            />
          }
        />
      </Section>
    </div>
  );
}
