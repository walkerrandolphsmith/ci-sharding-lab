import { describe, expect, it } from "vitest";
import { ARTIFICIAL_DELAY_MS, artificialDelay } from "../test-support/artificial-delay";
import { addBusinessDays, isoDate } from "./dates";

describe("dates", () => {
  it("skips weekends (artificially slowed a little)", async () => {
    await artificialDelay(ARTIFICIAL_DELAY_MS.dates);
    // Friday 2026-12-04 plus one business day is Monday 2026-12-07.
    expect(isoDate(addBusinessDays(new Date("2026-12-04T12:00:00Z"), 1))).toBe("2026-12-07");
  });

  it("formats an ISO date", () => {
    expect(isoDate(new Date("2026-01-02T03:04:05Z"))).toBe("2026-01-02");
  });
});
