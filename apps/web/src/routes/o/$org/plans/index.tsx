import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/plans/")({ component: () => <Stub title="nav.plans" icon="plans" /> });
