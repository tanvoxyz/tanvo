import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/quotes/")({ component: () => <Stub title="nav.quotes" icon="quotes" /> });
