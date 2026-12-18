import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [svelte()],
  resolve: {
    // The exports map of monaco-editor adds ".js" to each path, so a CSS
    // file of the package needs its file path.
    alias: [
      {
        find: /^monaco-editor\/(.*\.css)$/,
        replacement: `${decodeURIComponent(new URL("./node_modules/monaco-editor/esm/vs/", import.meta.url).pathname)}$1`,
      },
    ],
  },
  build: {
    outDir: "../internal/web/dist",
    emptyOutDir: true,
    sourcemap: true,
    target: "es2022",
    // The page loads from loopback, so a large chunk costs nothing to
    // fetch. Monaco is about 3 MB and loads on the first use of the editor.
    chunkSizeWarningLimit: 4000,
  },
});
