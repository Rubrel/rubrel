import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";

// `vite preview` serves the admin where the Go binary does, at /admin/ (the end-to-end tests use it).
const adminPath: Plugin = {
  name: "rubrel-admin-path",
  configurePreviewServer(server) {
    server.middlewares.use((request, _, next) => {
      request.url = request.url?.replace(/^\/admin\//, "/");
      next();
    });
  },
};

export default defineConfig({
  // Relative: the same build answers at / (the demo) and under /admin/ (the Go binary).
  base: "./",
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  plugins: [react(), tailwindcss(), adminPath],
  build: {
    // Hex hashes: the base64 default puts "-" and "_" in the names of chunks, which are written into
    // the chunks that import them, so a rebuild moved the compressed size of tiny chunks across their
    // budgets (admin/.size-limit.json).
    rolldownOptions: { output: { hashCharacters: "hex" } },
  },
  test: {
    include: ["src/**/*.test.{ts,tsx}"],
    // The demo theme's stylesheets are read as the editor gets them (other CSS stays empty).
    css: { include: [/themes\/demo\/.*\.css/] },
  },
});
