import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const layer = (name: string): string => fileURLToPath(new URL(`./src/${name}`, import.meta.url));

export default defineConfig({
  plugins: [react()],
  base: "./",
  resolve: {
    alias: {
      "@/contract": layer("contract"),
      "@/domain": layer("domain"),
      "@/application": layer("application"),
      "@/infrastructure": layer("infrastructure"),
      "@/interface": layer("interface"),
      "@/composition": layer("composition"),
    },
  },
  server: {
    host: "127.0.0.1",
    strictPort: true,
    proxy: { "/board.json": "http://127.0.0.1:8777", "/theme.json": "http://127.0.0.1:8777" },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    sourcemap: false,
    assetsInlineLimit: 0,
    chunkSizeWarningLimit: 1200,
    license: { fileName: "bundled-licenses.json" },
  },
});
