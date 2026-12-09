// ARTIFICIAL SLOWNESS. These waits exist only so the lab has slow tests to
// shard. They stand in for the slow work real suites do (rendering, indexing,
// talking to a browser). Nothing in the app needs them.
export const ARTIFICIAL_DELAY_MS = {
  checkoutFlow: 7000,
  pdfExport: 9000,
  searchIndex: 6000,
  dates: 300,
  markdown: 500,
} as const;

export function artificialDelay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
