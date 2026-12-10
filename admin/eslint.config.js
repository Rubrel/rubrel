import js from "@eslint/js";
import reactHooks from "eslint-plugin-react-hooks";
import reactRefresh from "eslint-plugin-react-refresh";
import globals from "globals";
import tseslint from "typescript-eslint";

// Thresholds mirror docs/specs/Harness.md (cognitive complexity ≤ 15 per function).
export default tseslint.config(
  { ignores: ["dist", "playwright-report", "test-results"] },
  {
    files: ["**/*.{ts,tsx,js}"],
    extends: [
      js.configs.recommended,
      ...tseslint.configs.strict,
      reactHooks.configs.flat.recommended,
      reactRefresh.configs.vite,
    ],
    languageOptions: {
      ecmaVersion: 2023,
      globals: { ...globals.browser, ...globals.node },
    },
    rules: {
      complexity: ["error", 15],
      // ADR 0037: Tiptap stays behind our editor interface (src/editor/index.ts).
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              group: ["@tiptap/*"],
              message: "Import the editor through src/editor/index.ts; only src/editor may use Tiptap.",
            },
          ],
        },
      ],
    },
  },
  {
    files: ["src/editor/**/*.{ts,tsx}"],
    rules: { "no-restricted-imports": "off" },
  },
);
