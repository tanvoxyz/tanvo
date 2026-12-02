import { createFileRoute } from "@tanstack/react-router";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { ActivityLogTable } from "~/devtools/activity-logs.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId/activity")({
  component: InvoiceActivity,
});

/** What happened to the invoice: its creation, finalization, payments and changes. */
function InvoiceActivity() {
  const t = useT();
  const { invoiceId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <ActivityLogTable
        label={t("invoices.tabActivity")}
        filter={`resource_id = ${JSON.stringify(invoiceId)}`}
        hideCustomer
        empty={
          <EmptyState compact icon="logs" title={t("developers.noActivity")} description={t("common.activityHint")} />
        }
      />
    </div>
  );
}
