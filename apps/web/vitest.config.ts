// Library tests of the console, in Node: the console's own build plugins
// (TanStack Start, Fumadocs, Tailwind) are not needed for them.
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: { tsconfigPaths: true },
  test: { environment: "node", include: ["src/**/*.test.{ts,tsx}"] },
});
