import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/")({
  component: () => <Stub title="nav.subscriptions" icon="subscriptions" />,
});
