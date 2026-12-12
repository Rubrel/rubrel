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
  {
    // The theme kit reaches the public site and the Node renderer (rendering plan, milestone 1): no
    // editor code through it. Types and the URL check are all it takes from the editor package.
    files: ["src/theme/**/*.{ts,tsx}"],
    ignores: ["src/theme/**/*.test.{ts,tsx}"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            { group: ["@tiptap/*"], message: "The theme kit holds no editor code." },
            {
              group: ["../editor", "../editor/*", "!../editor/safe-url"],
              allowTypeImports: true,
              message: "The theme kit may import only types and safe-url from the editor package.",
            },
          ],
        },
      ],
    },
  },
  {
    // The server renderer also takes the core blocks' schemas, which are data, not editor code.
    files: ["src/theme/kit.ts"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            { group: ["@tiptap/*"], message: "The theme kit holds no editor code." },
            {
              regex: "^\\.\\./editor(?!/core-blocks$)",
              allowTypeImports: true,
              message: "The server side of the theme kit may import only types and the core block schemas.",
            },
          ],
        },
      ],
    },
  },
);
