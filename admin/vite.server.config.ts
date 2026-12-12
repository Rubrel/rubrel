import { defineConfig } from "vite";

// The demo theme's server bundle (ADR 0039): Rubrel's renderer and the theme's components in one
// self-contained CommonJS file, run by Go under the Node permission model. No editor code, no
// node_modules at run time. Built by `npm run build:server`; Go copies it into a private folder.
export default defineConfig({
  define: { "process.env.NODE_ENV": JSON.stringify("production") },
  ssr: { noExternal: true, target: "node" },
  build: {
    ssr: "src/demo-theme/server.ts",
    outDir: "../themes/demo/server",
    emptyOutDir: true,
    minify: true,
    target: "node26",
    rolldownOptions: { output: { format: "cjs", entryFileNames: "renderer.cjs" } },
  },
});
