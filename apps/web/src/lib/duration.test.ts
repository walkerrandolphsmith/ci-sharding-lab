import { describe, expect, it } from "vitest";
import { formatDuration } from "./duration";

describe("formatDuration", () => {
  it("shows seconds under a minute", () => {
    expect(formatDuration(9.42)).toBe("9.4s");
  });

  it("shows minutes and seconds", () => {
    expect(formatDuration(125)).toBe("2m 5s");
  });
});
