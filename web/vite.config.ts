import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";

// serviceWorker writes sw.js into the build, with a version made from the
// names of all built files. Vite puts a content hash into each name, so a
// new build gives a new version, and the worker deletes the old cache.
function serviceWorker(): Plugin {
  return {
    name: "aditor-service-worker",
    apply: "build",
    generateBundle(_options, bundle) {
      const names = Object.keys(bundle).sort().join("\n");
      const version = createHash("sha256").update(names).digest("hex").slice(0, 16);
      const source = readFileSync(new URL("./sw.js", import.meta.url), "utf8");
      this.emitFile({
        type: "asset",
        fileName: "sw.js",
        source: source.replace("__ADITOR_BUILD__", version),
      });
    },
  };
}

export default defineConfig({
  plugins: [svelte(), serviceWorker()],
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
