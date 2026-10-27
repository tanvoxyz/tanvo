import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/developers/")({
  component: () => <Stub title="nav.developers" icon="developers" />,
});
