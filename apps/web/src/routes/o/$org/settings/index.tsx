import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/settings/")({
  component: () => <Stub title="nav.settings" icon="settings" />,
});
