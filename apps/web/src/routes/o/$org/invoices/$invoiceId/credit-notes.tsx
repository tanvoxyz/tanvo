import { createFileRoute } from "@tanstack/react-router";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { CreditNoteTable } from "../../credit-notes/-lib.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId/credit-notes")({
  component: InvoiceCreditNotes,
});

function InvoiceCreditNotes() {
  const t = useT();
  const { invoiceId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <CreditNoteTable
        label={t("invoices.tabCreditNotes")}
        filter={`invoice_id = "${invoiceId}"`}
        hideCustomer
        empty={<EmptyState compact icon="creditNotes" title={t("creditNotes.emptyForInvoice")} />}
      />
    </div>
  );
}
