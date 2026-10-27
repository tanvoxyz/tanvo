import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { InvoiceTable } from "../../invoices/-lib.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId/invoices")({
  component: SubscriptionInvoices,
});

function SubscriptionInvoices() {
  const t = useT();
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  return (
    <div className="px-6 py-6">
      <InvoiceTable
        label={t("subscriptions.tabInvoices")}
        customerId={s.customerId}
        subscriptionId={s.id}
        hideCustomer
        empty={
          <EmptyState
            icon="invoices"
            title={t("subscriptions.noInvoices")}
            description={t("subscriptions.noInvoicesHint")}
          />
        }
      />
    </div>
  );
}
