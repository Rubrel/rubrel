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

// The dialect a JSON Schema file names is for editors and validators, not for the admin: left out of the
// chunks that carry schemas.
const schemaDialect: Plugin = {
  name: "rubrel-schema-dialect",
  enforce: "pre",
  transform: {
    filter: { id: /\.schema\.json$/ },
    handler: (code) => ({ code: code.replace(/"\$schema": "[^"]*",\s*/, ""), map: null }),
  },
};

export default defineConfig({
  // Relative: the same build answers at / (the demo) and under /admin/ (the Go binary).
  base: "./",
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  plugins: [react(), tailwindcss(), adminPath, schemaDialect],
  build: {
    // Hex hashes: the base64 default puts "-" and "_" in the names of chunks, which are written into
    // the chunks that import them, so a rebuild moved the compressed size of tiny chunks across their
    // budgets (admin/.size-limit.json).
    rolldownOptions: { output: { hashCharacters: "hex" } },
    // The entry is on the page before any other chunk: naming it again in each one's preload list is
    // weight without use.
    modulePreload: {
      resolveDependencies: (_, dependencies) => dependencies.filter((name) => !/\/index-\w+\./.test(name)),
    },
  },
  test: {
    include: ["src/**/*.test.{ts,tsx}"],
    // The demo theme's stylesheets are read as the editor gets them (other CSS stays empty).
    css: { include: [/themes\/demo\/.*\.css/] },
  },
});
