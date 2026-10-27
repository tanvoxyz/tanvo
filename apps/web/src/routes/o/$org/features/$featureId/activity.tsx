import { createFileRoute } from "@tanstack/react-router";
import { ActivityLogs } from "../../plans/-kit.tsx";

export const Route = createFileRoute("/o/$org/features/$featureId/activity")({
  component: function FeatureActivity() {
    const { featureId } = Route.useParams();
    return (
      <div className="px-6 py-6">
        <ActivityLogs resourceType="feature" resourceId={featureId} />
      </div>
    );
  },
});
