import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { App } from "./App";

describe("App", () => {
  it("renders the product name as the page heading", () => {
    expect(renderToStaticMarkup(<App />)).toContain("<h1");
    expect(renderToStaticMarkup(<App />)).toContain("Lettrine</h1>");
  });
});
