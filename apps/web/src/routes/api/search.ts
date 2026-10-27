// The documentation's search: a ZBSearch index of every page, built once
// per server instance on the first query.
import { createFileRoute } from "@tanstack/react-router";
import type { createFromSource } from "fumadocs-core/search/server";

let server: Promise<ReturnType<typeof createFromSource>> | undefined;

async function search() {
  server ??= Promise.all([import("fumadocs-core/search/server"), import("~/lib/docs/source.ts")]).then(
    ([{ createFromSource }, { source }]) => createFromSource(source),
  );
  return server;
}

export const Route = createFileRoute("/api/search")({
  server: { handlers: { GET: async ({ request }) => (await search()).GET(request) } },
});
