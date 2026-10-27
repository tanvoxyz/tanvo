import { createFileRoute } from "@tanstack/react-router";
import { ActivityLogs } from "../../../plans/-kit.tsx";

export const Route = createFileRoute("/o/$org/products/rate-cards/$rateCardId/activity")({
  component: function RateCardActivity() {
    const { rateCardId } = Route.useParams();
    return (
      <div className="px-6 py-6">
        <ActivityLogs resourceType="rate_card" resourceId={rateCardId} />
      </div>
    );
  },
});
