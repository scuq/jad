import { describe, expect, it } from "vitest";
import { crumbs, short, splitTyped } from "./paths";

describe("crumbs", () => {
  it("splits a path below home", () => {
    expect(crumbs("/home/alice", "/home/alice/src/tool")).toEqual([
      { label: "~", path: "/home/alice" },
      { label: "src", path: "/home/alice/src" },
      { label: "tool", path: "/home/alice/src/tool" },
    ]);
  });

  it("gives only home for home and for a path outside", () => {
    expect(crumbs("/home/alice", "/home/alice")).toHaveLength(1);
    expect(crumbs("/home/alice", "/home/alicex/src")).toHaveLength(1);
  });
});

describe("short", () => {
  it("puts ~ in place of home", () => {
    expect(short("/home/alice", "/home/alice/src")).toBe("~/src");
    expect(short("/home/alice", "/home/alice")).toBe("~");
    expect(short("/home/alice", "/srv/x")).toBe("/srv/x");
  });
});

describe("splitTyped", () => {
  const home = "/home/alice";
  it("splits a path at the last slash", () => {
    expect(splitTyped(home, "~/repos/ad")).toEqual({ dir: "/home/alice/repos", rest: "ad" });
    expect(splitTyped(home, "~/repos/")).toEqual({ dir: "/home/alice/repos", rest: "" });
    expect(splitTyped(home, "~")).toEqual({ dir: home, rest: "" });
    expect(splitTyped(home, "~/")).toEqual({ dir: home, rest: "" });
    expect(splitTyped(home, "/home/alice//x")).toEqual({ dir: home, rest: "x" });
  });
  it("gives null for a search", () => {
    expect(splitTyped(home, "aditor")).toBeNull();
  });
});
