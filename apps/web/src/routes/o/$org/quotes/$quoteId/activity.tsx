import { createFileRoute } from "@tanstack/react-router";
import { ActivityLogs } from "../../plans/-kit.tsx";

export const Route = createFileRoute("/o/$org/quotes/$quoteId/activity")({
  component: QuoteActivity,
});

function QuoteActivity() {
  const { quoteId } = Route.useParams();
  return (
    <div className="px-6 py-6">
      <ActivityLogs resourceType="quote" resourceId={quoteId} />
    </div>
  );
}
