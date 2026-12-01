// The console on Cloudflare Workers (docs/web.md §8), read by `cf build`
// and `cf deploy` and by the Cloudflare Vite plugin. The origins come from
// the environment of the build: TANVO_API_URL, and for Tanvo Cloud
// TANVO_CLOUD_URL; the services' origins only when they are set apart.
import { bindings, defineConfig } from "cf/config";

const env = process.env;

/** A text binding of the variable name, left out when it is unset. */
const optional = (name: string) => {
  const value = env[name];
  return value ? bindings.text(value) : undefined;
};

export default defineConfig({
  worker: {
    name: "tanvo-web",
    compatibilityDate: "2025-09-02",
    compatibilityFlags: ["nodejs_compat"],
    entrypoint: "@tanstack/react-start/server-entry",
    observability: { enabled: true },
    env: {
      TANVO_API_URL: bindings.text(env.TANVO_API_URL ?? "http://localhost:8080"),
      TANVO_CLOUD_URL: optional("TANVO_CLOUD_URL"),
      TANVO_ANALYTICS_URL: optional("TANVO_ANALYTICS_URL"),
      TANVO_ASSISTANT_URL: optional("TANVO_ASSISTANT_URL"),
    },
  },
});
