import { describe, expect, it } from "vitest";
import { ARTIFICIAL_DELAY_MS, artificialDelay } from "../test-support/artificial-delay";
import { receiptLines } from "./pdf-export";

describe("pdf export", () => {
  it("lays out a receipt (ARTIFICIALLY SLOW: stands in for rendering a PDF)", async () => {
    await artificialDelay(ARTIFICIAL_DELAY_MS.pdfExport);
    expect(receiptLines({ subtotalCents: 2000, taxCents: 200, totalCents: 2200 })).toEqual([
      "Subtotal  $20.00",
      "Tax       $2.00",
      "Total     $22.00",
    ]);
  }, 30_000);
});
