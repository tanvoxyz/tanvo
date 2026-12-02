import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { ActivityLogTable } from "~/devtools/activity-logs.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/activity")({
  component: CustomerActivity,
});

/** What happened to the customer and its subscriptions, invoices and payments. */
function CustomerActivity() {
  const t = useT();
  const { customerId } = Route.useParams();
  const c = useSuspenseQuery(CustomerService.method.getCustomer, { customerId }).data.customer!;
  return (
    <div className="px-6 py-6">
      <ActivityLogTable
        label={t("customers.tabActivity")}
        filter={`external_customer_id = ${JSON.stringify(c.externalId)}`}
        hideCustomer
        empty={
          <EmptyState compact icon="logs" title={t("developers.noActivity")} description={t("common.activityHint")} />
        }
      />
    </div>
  );
}
