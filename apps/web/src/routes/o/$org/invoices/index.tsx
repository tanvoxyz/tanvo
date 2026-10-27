import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/invoices/")({
  component: () => <Stub title="nav.invoices" icon="invoices" />,
});
