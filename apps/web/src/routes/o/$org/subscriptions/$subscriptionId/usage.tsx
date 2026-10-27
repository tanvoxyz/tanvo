import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { UsagePanel } from "../-usage.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId/usage")({
  component: SubscriptionUsage,
});

function SubscriptionUsage() {
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  return (
    <div className="px-6 py-6">
      <UsagePanel customerId={s.customerId} subscriptionId={s.id} />
    </div>
  );
}
