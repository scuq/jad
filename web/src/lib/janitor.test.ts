import { describe, expect, it } from "vitest";
import { ageText, bytesText, defaultPick, groups, type JanitorItem, picked } from "./janitor";

const item = (p: Partial<JanitorItem>): JanitorItem => ({
  id: "x",
  kind: "cache",
  label: "l",
  target: "t",
  bytes: 0,
  safe: true,
  ...p,
});

describe("janitor helpers", () => {
  const items = [
    item({ id: "a", kind: "build.output", bytes: 10, safe: false }),
    item({ id: "b", kind: "cache", bytes: 100 }),
    item({ id: "c", kind: "cache", bytes: 50, skip: "the container runs" }),
    item({ id: "d", kind: "volume.orphan", bytes: 1000, safe: false }),
    item({ id: "e", kind: "new.kind", bytes: 1 }),
  ];

  it("group by kind in the order of the view", () => {
    const g = groups(items);
    expect(g.map((x) => x.kind)).toEqual(["cache", "volume.orphan", "build.output", "new.kind"]);
    expect(g[0]?.bytes).toBe(150);
    expect(g[3]?.title).toBe("new.kind");
  });

  it("select the safe items that can go", () => {
    expect([...defaultPick(items)].sort()).toEqual(["b", "e"]);
  });

  it("count only the selected items that can go", () => {
    const p = picked(items, new Set(["b", "c", "d", "gone"]));
    expect(p.items.map((x) => x.id)).toEqual(["b", "d"]);
    expect(p.bytes).toBe(1100);
    expect(p.unsafe).toBe(1);
  });

  it("format sizes and ages with units", () => {
    expect(bytesText(512)).toBe("512 B");
    expect(bytesText(1536)).toBe("1.5 KiB");
    expect(bytesText(5 * 1024 ** 3)).toBe("5.0 GiB");
    const now = Date.parse("2026-01-01T01:00:00Z");
    expect(ageText("2026-01-01T00:59:30Z", now)).toBe("30 s ago");
    expect(ageText("2026-01-01T00:55:00Z", now)).toBe("5 min ago");
  });
});
