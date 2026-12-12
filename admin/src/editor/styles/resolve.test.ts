import { describe, expect, it } from "vitest";
import corpus from "../../../../testdata/styles/resolve.json";
import stylesFile from "../../../../themes/demo/styles.json";
import { parseStylesConfig } from "./config";
import { resolveClasses } from "./resolve";

// Spec: ADR-0042. The cases are shared with the Go view builder (milestone 11): same input, same
// class list.
const config = parseStylesConfig(stylesFile);

describe("resolveClasses on testdata/styles/resolve.json", () => {
  for (const item of corpus.cases) {
    it(item.name, () => {
      expect(resolveClasses(config, item.block, item.attrs)).toEqual(item.classes);
    });
  }
});
