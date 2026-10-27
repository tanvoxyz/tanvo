import { createFileRoute } from "@tanstack/react-router";
import { ActivityLogs } from "../-kit.tsx";

export const Route = createFileRoute("/o/$org/plans/$planId/activity")({
  component: function PlanActivity() {
    const { planId } = Route.useParams();
    return (
      <div className="px-6 py-6">
        <ActivityLogs resourceType="plan" resourceId={planId} />
      </div>
    );
  },
});
