export type LineItem = { sku: string; unitCents: number; quantity: number };

export function addItem(items: LineItem[], item: LineItem): LineItem[] {
  const existing = items.find((i) => i.sku === item.sku);
  if (!existing) return [...items, item];
  return items.map((i) => (i.sku === item.sku ? { ...i, quantity: i.quantity + item.quantity } : i));
}

export function removeItem(items: LineItem[], sku: string): LineItem[] {
  return items.filter((i) => i.sku !== sku);
}

export function subtotalCents(items: LineItem[]): number {
  return items.reduce((sum, i) => sum + i.unitCents * i.quantity, 0);
}
