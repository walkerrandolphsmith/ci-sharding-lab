import { describe, expect, it } from "vitest";
import { isEnabled } from "./feature-flags";

describe("feature flags", () => {
  it("is off for unknown flags", () => {
    expect(isEnabled({}, "nope", "u1")).toBe(false);
  });

  it("is on for fully enabled flags", () => {
    expect(isEnabled({ beta: { enabled: true } }, "beta", "u1")).toBe(true);
  });

  it("rolls out to a stable percentage of users", () => {
    const flags = { beta: { enabled: true, percent: 50 } };
    const first = isEnabled(flags, "beta", "user-42");
    expect(isEnabled(flags, "beta", "user-42")).toBe(first);
  });
});
