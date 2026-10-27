import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/contracts/")({
  component: () => <Stub title="nav.contracts" icon="contracts" />,
});
