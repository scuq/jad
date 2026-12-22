import { describe, expect, it } from "vitest";
import { entryScript, versionLabel } from "./update";

describe("entryScript", () => {
  it("finds the entry script of a built page", () => {
    const html =
      '<head><link rel="icon" href="/favicon.svg"><script type="module" crossorigin src="/assets/index-PdXCYqqi.js"></script></head>';
    expect(entryScript(html)).toBe("/assets/index-PdXCYqqi.js");
  });
  it("gives null for a page without one", () => {
    expect(entryScript("<html><script>1</script></html>")).toBeNull();
  });
});

describe("versionLabel", () => {
  it("shows a semver with one v", () => {
    expect(versionLabel("v0.3.4")).toBe("v0.3.4");
    expect(versionLabel("0.3.4")).toBe("v0.3.4");
    expect(versionLabel("v0.3.4-2-gabc123")).toBe("v0.3.4-2-gabc123");
    expect(versionLabel("")).toBe("");
  });
});
