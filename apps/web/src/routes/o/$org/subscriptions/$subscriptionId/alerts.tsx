import { createFileRoute } from "@tanstack/react-router";
import { useOrg } from "~/lib/org.tsx";
import { AlertsPanel } from "../-alerts.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId/alerts")({
  component: SubscriptionAlerts,
});

function SubscriptionAlerts() {
  const org = useOrg();
  const { subscriptionId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <AlertsPanel o={{ subscriptionId }} canEdit={org.can("subscriptions:update")} />
    </div>
  );
}
