import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/analytics/")({
  component: () => <Stub title="nav.analytics" icon="analytics" />,
});
