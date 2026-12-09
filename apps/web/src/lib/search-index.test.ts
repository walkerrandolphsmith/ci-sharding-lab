import { describe, expect, it } from "vitest";
import { ARTIFICIAL_DELAY_MS, artificialDelay } from "../test-support/artificial-delay";
import { buildIndex, search } from "./search-index";

describe("search index", () => {
  it("finds documents with every query word (ARTIFICIALLY SLOW: stands in for indexing a corpus)", async () => {
    await artificialDelay(ARTIFICIAL_DELAY_MS.searchIndex);
    const index = buildIndex([
      { id: "1", text: "fast shards finish together" },
      { id: "2", text: "slow shards hold the pipeline" },
    ]);
    expect(search(index, "shards")).toEqual(["1", "2"]);
    expect(search(index, "slow shards")).toEqual(["2"]);
  }, 30_000);
});
