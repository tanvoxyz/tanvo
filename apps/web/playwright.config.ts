// End-to-end tests of the built console server (pnpm nx e2e web, after the
// build). They need no API server: the console answers for an unreachable
// one, which is what they check alongside the pages it serves on its own.
import { defineConfig } from "@playwright/test";

const port = 3199;

export default defineConfig({
  testDir: "e2e",
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "line" : "list",
  use: { baseURL: `http://127.0.0.1:${port}` },
  webServer: {
    command: "node server.mjs",
    url: `http://127.0.0.1:${port}/sign-in`,
    env: { PORT: String(port), HOST: "127.0.0.1", TANVO_API_URL: "http://127.0.0.1:9" },
    reuseExistingServer: false,
  },
});
