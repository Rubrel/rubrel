import { expect, test } from "vitest";
import { count, modelsInUse, money, numberOf, OFF, textOf, total } from "./use";

// Spec: F-IA-04, ADR 0098: an empty limit is no limit, and a cost is an estimate from the site's prices.

test("an empty field is no limit, and zero is a limit", () => {
  expect([numberOf(""), numberOf(" "), numberOf("0"), numberOf("2.5")]).toEqual([null, null, 0, 2.5]);
  expect([textOf(null), textOf(0)]).toEqual(["", "0"]);
});

test("a price is asked for each model the tasks use, once", () => {
  const settings = {
    currency: "EUR",
    limit: OFF.limit,
    prices: {},
    tasks: {
      a: { ...OFF, provider: "1" },
      b: { ...OFF, provider: "1", model: "big" },
      c: { ...OFF, provider: "2", model: "big" },
      d: { ...OFF, model: "off" },
      e: { ...OFF, provider: "gone" },
    },
  };
  expect(modelsInUse(settings, [{ id: "1", model: "small" }])).toEqual(["big", "small"]);
});

test("the use adds up, and small amounts show", () => {
  const one = { task: "a", calls: 2, input_tokens: 1000, output_tokens: 500, cost_micros: 1500 };
  expect(total([one, one])).toEqual({ calls: 4, tokens: 3000, cost: 3000 });
  expect(money(1500, "EUR")).toBe("0.0015 EUR");
  expect(money(12_000_000, "USD")).toBe("12.00 USD");
  expect(count(1234567)).toBe("1,234,567");
});
