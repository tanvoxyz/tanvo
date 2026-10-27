import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/credit-notes/")({
  component: () => <Stub title="nav.creditNotes" icon="creditNotes" />,
});
