// The console's build: TanStack Start, for a Node server (srvx, server.mjs)
// or, with TANVO_WEB_TARGET=cloudflare, for Cloudflare Workers, the Worker
// described by cloudflare.config.ts (`pnpm build:cloudflare`, `pnpm deploy`).
import { cloudflare } from "@cloudflare/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import { tanstackStart } from "@tanstack/react-start/plugin/vite";
import viteReact from "@vitejs/plugin-react";
import { fumadocsMdx } from "fumadocs-mdx/vite";
import { defineConfig } from "vite";

const workers = process.env.TANVO_WEB_TARGET === "cloudflare";

export default defineConfig({
  resolve: { tsconfigPaths: true },
  server: { port: 3000 },
  plugins: [
    workers && cloudflare({ viteEnvironment: { name: "ssr" } }),
    fumadocsMdx(),
    tailwindcss(),
    tanstackStart({ router: { routeFileIgnorePattern: "\\.test\\." } }),
    viteReact(),
  ],
});
