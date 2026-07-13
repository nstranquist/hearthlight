import { defineConfig } from "vitest/config";

export default defineConfig({
  root: new URL(".", import.meta.url).pathname,
  publicDir: "public",
  server: {
    host: "127.0.0.1",
    port: 4173,
    strictPort: true,
    proxy: {
      "/ws": { target: "ws://127.0.0.1:8080", ws: true },
      "/api": { target: "http://127.0.0.1:8080" },
    },
  },
  build: {
    outDir: "../dist",
    emptyOutDir: true,
    target: "es2022",
    sourcemap: false,
    cssCodeSplit: true,
    assetsInlineLimit: 2048,
    // Three is intentionally isolated as a long-lived vendor chunk. Its 603 KB
    // raw size is 152 KB over gzip and covered by the measured transfer budget.
    chunkSizeWarningLimit: 640,
    rollupOptions: {
      output: { manualChunks: (id) => id.includes("node_modules/three") ? "three" : undefined },
    },
  },
  test: {
    include: ["src/**/*.test.ts"],
    environment: "node",
    coverage: { reporter: ["text", "json-summary"] },
  },
});
