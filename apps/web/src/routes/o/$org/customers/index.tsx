import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/customers/")({
  component: () => <Stub title="nav.customers" icon="customers" />,
});
