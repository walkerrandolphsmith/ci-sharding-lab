import { formatCents } from "@/lib/currency";
import { checkout } from "@/lib/checkout-flow";

export default function Home() {
  const receipt = checkout({
    items: [{ sku: "lab-mug", unitCents: 1800, quantity: 2 }],
    shippingCents: 500,
    taxRate: 0.08,
  });
  return (
    <main>
      <h1>ci-sharding-lab</h1>
      <p>A small Next.js app. Its unit tests are what this lab shards.</p>
      <p>Sample order total: {formatCents(receipt.totalCents)}</p>
    </main>
  );
}
