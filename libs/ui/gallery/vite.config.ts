// The component gallery: every component of the library on one page, in
// each locale and theme.
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  root: import.meta.dirname,
  server: { port: 3300 },
  plugins: [tailwindcss(), react()],
});
