import { subtotalCents, type LineItem } from "./cart";

export type Order = { items: LineItem[]; shippingCents: number; taxRate: number };
export type Receipt = { subtotalCents: number; taxCents: number; totalCents: number };

export function checkout(order: Order): Receipt {
  if (order.items.length === 0) throw new Error("cart is empty");
  const subtotal = subtotalCents(order.items);
  const taxCents = Math.round(subtotal * order.taxRate);
  return { subtotalCents: subtotal, taxCents, totalCents: subtotal + taxCents + order.shippingCents };
}
