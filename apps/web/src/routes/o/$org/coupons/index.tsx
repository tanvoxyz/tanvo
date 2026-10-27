import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/coupons/")({
  component: () => <Stub title="nav.coupons" icon="coupons" />,
});
