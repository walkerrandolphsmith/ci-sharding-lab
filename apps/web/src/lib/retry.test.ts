import { describe, expect, it } from "vitest";
import { retry } from "./retry";

describe("retry", () => {
  it("returns once the call succeeds", async () => {
    let calls = 0;
    const value = await retry(async () => {
      calls += 1;
      if (calls < 3) throw new Error("flaky");
      return "ok";
    }, 5, 10);
    expect(value).toBe("ok");
    expect(calls).toBe(3);
  });

  it("gives up after the last attempt", async () => {
    await expect(retry(async () => Promise.reject(new Error("down")), 2, 1)).rejects.toThrow("down");
  });
});
