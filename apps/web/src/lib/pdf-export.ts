import type { Receipt } from "./checkout-flow";
import { formatCents } from "./currency";

// Builds the text layout that a PDF renderer would draw.
export function receiptLines(receipt: Receipt): string[] {
  return [
    `Subtotal  ${formatCents(receipt.subtotalCents)}`,
    `Tax       ${formatCents(receipt.taxCents)}`,
    `Total     ${formatCents(receipt.totalCents)}`,
  ];
}
