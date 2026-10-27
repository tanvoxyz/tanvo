import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/add-ons/")({
  component: () => <Stub title="nav.addOns" icon="addOns" />,
});
