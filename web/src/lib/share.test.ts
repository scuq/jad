import { describe, expect, it } from "vitest";
import { shareLifetimes, sharePlan } from "./share";

describe("sharePlan", () => {
  it("lets each target read the repo", () => {
    expect(sharePlan("a", ["b", "c"], false)).toEqual([
      { from: "a", to: "b" },
      { from: "a", to: "c" },
    ]);
  });
  it("adds the other direction", () => {
    expect(sharePlan("a", ["b"], true)).toEqual([
      { from: "a", to: "b" },
      { from: "b", to: "a" },
    ]);
  });
  it("has no lifetime without an end", () => {
    expect(shareLifetimes).not.toContain("permanent");
  });
});
