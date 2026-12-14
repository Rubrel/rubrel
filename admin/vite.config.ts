import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  test: {
    include: ["src/**/*.test.{ts,tsx}"],
    // The demo theme's stylesheets are read as the editor gets them (other CSS stays empty).
    css: { include: [/themes\/demo\/.*\.css/] },
  },
});
