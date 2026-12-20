import { describe, expect, it } from "vitest";
import { previewBase } from "./preview";

describe("previewBase", () => {
  it("uses the preview port of the daemon", () => {
    expect(previewBase("127.0.0.1", 7434)).toBe("https://127.0.0.1:7434");
  });
  it("adds the path of the user on the gateway", () => {
    expect(previewBase("host.example", 7434, "/u/1000")).toBe("https://host.example:7434/u/1000");
  });
  it("puts brackets around an IPv6 address", () => {
    expect(previewBase("::1", 7434)).toBe("https://[::1]:7434");
    expect(previewBase("[::1]", 7434)).toBe("https://[::1]:7434");
  });
});
