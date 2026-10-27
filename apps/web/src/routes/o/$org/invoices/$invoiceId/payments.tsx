import { createFileRoute } from "@tanstack/react-router";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PaymentTable } from "../../payments/-lib.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId/payments")({
  component: InvoicePayments,
});

function InvoicePayments() {
  const t = useT();
  const { invoiceId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <PaymentTable
        label={t("invoices.tabPayments")}
        filter={`invoice_id = "${invoiceId}"`}
        hideInvoice
        hideCustomer
        empty={<EmptyState compact icon="payments" title={t("payments.emptyForInvoice")} />}
      />
    </div>
  );
}
