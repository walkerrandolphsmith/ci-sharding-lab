import { describe, expect, it } from "vitest";
import { addItem, removeItem, subtotalCents } from "./cart";

describe("cart", () => {
  it("merges quantities for the same sku", () => {
    const items = addItem([{ sku: "a", unitCents: 100, quantity: 1 }], { sku: "a", unitCents: 100, quantity: 2 });
    expect(items).toEqual([{ sku: "a", unitCents: 100, quantity: 3 }]);
  });

  it("removes an item", () => {
    expect(removeItem([{ sku: "a", unitCents: 1, quantity: 1 }], "a")).toEqual([]);
  });

  it("totals line items", () => {
    expect(
      subtotalCents([
        { sku: "a", unitCents: 250, quantity: 2 },
        { sku: "b", unitCents: 100, quantity: 1 },
      ]),
    ).toBe(600);
  });
});
