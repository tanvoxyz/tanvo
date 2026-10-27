import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/payments/")({
  component: () => <Stub title="nav.payments" icon="payments" />,
});
