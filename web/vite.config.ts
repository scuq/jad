import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [svelte()],
  build: {
    outDir: "../internal/web/dist",
    emptyOutDir: true,
    sourcemap: true,
    target: "es2022",
    // xterm.js is about 350 kB of the bundle. The page loads from loopback,
    // so one chunk costs nothing to fetch.
    chunkSizeWarningLimit: 800,
  },
});
