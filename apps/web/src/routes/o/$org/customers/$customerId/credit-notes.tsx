import { createFileRoute } from "@tanstack/react-router";
import { Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { CreditNoteTable } from "../../credit-notes/-lib.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/credit-notes")({
  component: CustomerCreditNotes,
});

function CustomerCreditNotes() {
  const t = useT();
  const { customerId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <Section title={t("creditNotes.title")}>
        <CreditNoteTable
          label={t("creditNotes.title")}
          customerId={customerId}
          hideCustomer
          empty={
            <EmptyState
              icon="creditNotes"
              title={t("creditNotes.emptyTitle")}
              description={t("creditNotes.emptyHint")}
            />
          }
        />
      </Section>
    </div>
  );
}
