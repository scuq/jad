import { describe, expect, it } from "vitest";
import { filterItems } from "./repofilter";

const repos = [
  { name: "chalk", path: "/home/alice/repos/chalk", state: "stopped host" },
  { name: "farglass", path: "/home/alice/repos/farglass", state: "running host" },
  { name: "jad", path: "/home/alice/src/jad", state: "running" },
];
const text = (r: (typeof repos)[number]): string => `${r.name} ${r.path} ${r.state}`;
const names = (q: string, keep?: (r: (typeof repos)[number]) => boolean): string[] =>
  filterItems(repos, q, text, keep).map((r) => r.name);

describe("filterItems", () => {
  it("gives all items for an empty filter", () => {
    expect(names("  ")).toEqual(["chalk", "farglass", "jad"]);
  });
  it("matches the name, the path, and the state, in any case", () => {
    expect(names("GLASS")).toEqual(["farglass"]);
    expect(names("src")).toEqual(["jad"]);
    expect(names("running")).toEqual(["farglass", "jad"]);
  });
  it("needs each word", () => {
    expect(names("running host")).toEqual(["farglass"]);
    expect(names("running nothing")).toEqual([]);
  });
  it("keeps an item that waits for the user", () => {
    expect(names("jad", (r) => r.name === "chalk")).toEqual(["chalk", "jad"]);
  });
});
