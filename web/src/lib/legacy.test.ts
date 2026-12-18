import { describe, expect, it } from "vitest";
import { migrateStorage } from "./legacy";

function store(init: Record<string, string>): Storage {
  const m = new Map(Object.entries(init));
  return {
    get length() {
      return m.size;
    },
    key: (i) => [...m.keys()][i] ?? null,
    getItem: (k) => m.get(k) ?? null,
    setItem: (k, v) => void m.set(k, v),
    removeItem: (k) => void m.delete(k),
    clear: () => m.clear(),
  };
}

describe("migrateStorage", () => {
  it("moves the keys of aditor to jad and keeps a jad key that is set", () => {
    const s = store({ "aditor.repo": "r1", "aditor.view": "chat", "jad.view": "tui", other: "x" });
    migrateStorage(s);
    expect(s.getItem("jad.repo")).toBe("r1");
    expect(s.getItem("jad.view")).toBe("tui");
    expect(s.getItem("aditor.repo")).toBeNull();
    expect(s.getItem("aditor.view")).toBeNull();
    expect(s.getItem("other")).toBe("x");
  });
});
