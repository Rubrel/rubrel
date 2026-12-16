import { describe, expect, it } from "vitest";
import { draftOf, modelOf, move, optionsOf, optionsText, renamesOf } from "./draft";

// Spec: F-CONT-05, F-CONT-09, ADR-0050.

const model = {
  blueprints: [
    {
      key: "default",
      fields: [
        { key: "title", type: "text" },
        { key: "rows", type: "repeater", fields: [{ key: "name", type: "text" }] },
      ],
    },
  ],
  extra: { $defs: {} },
};

describe("the model being edited", () => {
  it("goes back to the server as it came", () => {
    expect(modelOf(draftOf(model), model.extra)).toEqual(model);
    expect(renamesOf(draftOf(model))).toEqual([]);
  });

  it("moves the data of renamed fields, the deepest first", () => {
    const draft = draftOf(model);
    const rows = draft[0]?.fields[1];
    const name = rows?.fields?.[0];
    if (rows && name) {
      name.key = "label";
      rows.key = "lines";
    }
    expect(renamesOf(draft)).toEqual([
      { op: "rename", field: "rows.name", to: "label" },
      { op: "rename", field: "rows", to: "lines" },
    ]);
  });

  it("reorders and reads options", () => {
    expect(move(["a", "b", "c"], 2, -1)).toEqual(["a", "c", "b"]);
    const options = [{ value: "a", label: "First" }, { value: "b" }];
    expect(optionsOf(optionsText(options) + "\n\n")).toEqual(options);
  });
});
