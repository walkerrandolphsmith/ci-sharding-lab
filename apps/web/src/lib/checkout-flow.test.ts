import { describe, expect, it } from "vitest";
import { ARTIFICIAL_DELAY_MS, artificialDelay } from "../test-support/artificial-delay";
import { checkout } from "./checkout-flow";

describe("checkout flow", () => {
  it("produces a receipt (ARTIFICIALLY SLOW: stands in for a browser-driven flow)", async () => {
    await artificialDelay(ARTIFICIAL_DELAY_MS.checkoutFlow);
    const receipt = checkout({
      items: [{ sku: "a", unitCents: 1000, quantity: 2 }],
      shippingCents: 500,
      taxRate: 0.1,
    });
    expect(receipt).toEqual({ subtotalCents: 2000, taxCents: 200, totalCents: 2700 });
  }, 30_000);

  it("rejects an empty cart", () => {
    expect(() => checkout({ items: [], shippingCents: 0, taxRate: 0 })).toThrow("cart is empty");
  });
});
