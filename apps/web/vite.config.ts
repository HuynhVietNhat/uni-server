import { fileURLToPath, URL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    port: 5173,
    proxy: {
      // The API runs on :8080, either in Docker or with `make run-api`.
      // 127.0.0.1 (not localhost) because Docker publishes the port on IPv4 only.
      "/api": { target: "http://127.0.0.1:8080", ws: true },
      // Agent install script and binaries.
      "/agent": { target: "http://127.0.0.1:8080" },
    },
  },
});
