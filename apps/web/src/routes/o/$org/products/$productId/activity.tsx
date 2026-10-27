import { createFileRoute } from "@tanstack/react-router";
import { ActivityLogs } from "../../plans/-kit.tsx";

export const Route = createFileRoute("/o/$org/products/$productId/activity")({
  component: function ProductActivity() {
    const { productId } = Route.useParams();
    return (
      <div className="px-6 py-6">
        <ActivityLogs resourceType="product" resourceId={productId} />
      </div>
    );
  },
});
