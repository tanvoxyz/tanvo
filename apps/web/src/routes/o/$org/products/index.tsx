import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/products/")({
  component: () => <Stub title="nav.productCatalog" icon="productCatalog" />,
});
