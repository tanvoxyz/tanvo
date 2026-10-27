import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/billable-metrics/")({
  component: () => <Stub title="nav.billableMetrics" icon="billableMetrics" />,
});
