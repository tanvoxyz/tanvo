// The Node server of the console: serves dist/client and hands every other
// request to the TanStack Start handler built in dist/server.
//
// Environment: PORT (3000), HOST (all interfaces), TANVO_API_URL (the API),
// TANVO_WEB_TRUST_PROXY ("true", "loopback" or a comma-separated list of
// proxy addresses whose forwarded headers are trusted). GET /healthz answers
// 200 while the server runs, for the probes of an orchestrator.
import { fileURLToPath } from "node:url";
import { serve } from "srvx";
import { staticMiddleware } from "srvx/static";
import handler from "./dist/server/server.js";

const dir = fileURLToPath(new URL("./dist/client", import.meta.url));
// Vite fingerprints everything under /assets/: it never changes under its URL.
const assets = staticMiddleware({ dir, maxAge: 31536000, immutable: true });
const files = staticMiddleware({ dir });

const trust = process.env.TANVO_WEB_TRUST_PROXY;

serve({
  port: process.env.PORT ?? 3000,
  hostname: process.env.HOST,
  trustProxy:
    trust === "true" ? true : trust === "loopback" ? "loopback" : trust ? trust.split(",").map((s) => s.trim()) : false,
  gracefulShutdown: true,
  middleware: [
    (request, next) => (new URL(request.url).pathname === "/healthz" ? new Response("ok\n") : next()),
    (request, next) =>
      new URL(request.url).pathname.startsWith("/assets/") ? assets(request, next) : files(request, next),
  ],
  fetch: (request) => handler.fetch(request),
});
