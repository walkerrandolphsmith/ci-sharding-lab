import { describe, expect, it } from "vitest";
import { formatCents, parseCents } from "./currency";

describe("currency", () => {
  it("formats cents as dollars", () => {
    expect(formatCents(123456)).toBe("$1,234.56");
  });

  it("parses a price string", () => {
    expect(parseCents("$1,234.50")).toBe(123450);
  });

  it("rejects text that is not a price", () => {
    expect(() => parseCents("free")).toThrow();
  });
});
