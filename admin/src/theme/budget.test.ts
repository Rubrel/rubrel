import { brotliCompressSync } from "node:zlib";
import { build } from "vite";
import { expect, it } from "vitest";

// Spec: docs/specs/Rendering.md section 7 ("Theme kit on the public site < 1 kB brotli"): the kit
// bundled alone, React left out as the site provides it. A test rather than a size-limit entry, because
// the kit has no chunk of its own in the admin build, and the point is the bytes a public page loads.
it("keeps the public part of the theme kit under 1 kB brotli, with no editor code in it", async () => {
  const result = await build({
    configFile: false,
    mode: "production",
    logLevel: "silent",
    build: {
      write: false,
      minify: true,
      lib: { entry: new URL("./index.ts", import.meta.url).pathname, formats: ["es"], fileName: "kit" },
      rollupOptions: { external: ["react", "react/jsx-runtime", "react/jsx-dev-runtime"] },
    },
  });
  const outputs = (Array.isArray(result) ? result : [result]).flatMap((r) => ("output" in r ? r.output : []));
  const chunks = outputs.filter((o) => o.type === "chunk");
  const code = chunks.map((c) => c.code).join("\n");
  expect(code).not.toMatch(/tiptap|prosemirror/i);
  expect(brotliCompressSync(code).length).toBeLessThan(1024);
}, 30_000);
