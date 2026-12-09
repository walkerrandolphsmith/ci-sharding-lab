import { describe, expect, it } from "vitest";
import { slugify } from "./slugify";

describe("slugify", () => {
  it("lowercases and joins words", () => {
    expect(slugify("Split Tests by the Clock")).toBe("split-tests-by-the-clock");
  });

  it("strips accents and punctuation", () => {
    expect(slugify("  Crème brûlée!  ")).toBe("creme-brulee");
  });
});
