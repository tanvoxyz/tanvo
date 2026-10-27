import { createFileRoute } from "@tanstack/react-router";
import { Stub } from "~/components/stub.tsx";

export const Route = createFileRoute("/o/$org/")({ component: () => <Stub title="nav.home" icon="home" /> });
