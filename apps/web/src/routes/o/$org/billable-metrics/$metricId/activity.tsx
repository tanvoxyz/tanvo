import { createFileRoute } from "@tanstack/react-router";
import { ActivityLogs } from "../../plans/-kit.tsx";

export const Route = createFileRoute("/o/$org/billable-metrics/$metricId/activity")({
  component: function MetricActivity() {
    const { metricId } = Route.useParams();
    return (
      <div className="px-6 py-6">
        <ActivityLogs resourceType="billable_metric" resourceId={metricId} />
      </div>
    );
  },
});
