import { describe, expect, it } from "vitest";
import { endText, remaining, target } from "./egress";
import type { Rule } from "./types";

const now = Date.parse("2026-01-01T00:00:00Z");
const rule = (r: Partial<Rule>): Rule => ({
  id: "x",
  host: "example.com",
  port: 443,
  created: "",
  source: "user",
  ...r,
});

describe("egress helpers", () => {
  it("write a target with * for any port", () => {
    expect(target("example.com", 443)).toBe("example.com:443");
    expect(target(".example.com", 0)).toBe(".example.com:*");
  });

  it("count the seconds to a deadline", () => {
    expect(remaining("2026-01-01T00:00:29.200Z", now)).toBe(30);
    expect(remaining("2025-12-31T23:59:00Z", now)).toBe(0);
  });

  it("describe the end of a rule", () => {
    expect(endText(rule({}), now)).toBe("no end");
    expect(endText(rule({ until_stop: true }), now)).toBe("until the container stops");
    expect(endText(rule({ until: "2026-01-01T00:00:30Z" }), now)).toBe("ends in 30 s");
    expect(endText(rule({ until: "2026-01-01T00:04:01Z" }), now)).toBe("ends in 5 min");
    expect(endText(rule({ until: "2026-01-01T01:30:00Z" }), now)).toBe("ends in 1 h 30 min");
    expect(endText(rule({ until: "2025-01-01T00:00:00Z" }), now)).toBe("ended");
    expect(endText(rule({ until: "2026-01-01T01:00:00Z" }), now)).toBe("ends in 1 h");
    expect(endText(rule({ until: "2026-01-01T00:59:30Z" }), now)).toBe("ends in 1 h");
  });
});
