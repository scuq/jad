import { describe, expect, it } from "vitest";
import { ticketFromHash } from "./auth";
import { type Envelope, isNewer } from "./realtime";
import { sessionColor, sessionKind } from "./sessions";
import { parsePorts } from "./types";

describe("ticketFromHash", () => {
  it("takes only a ticket of 64 hexadecimal characters", () => {
    const t = "a".repeat(64);
    expect(ticketFromHash(`#ticket=${t}`)).toBe(t);
    expect(ticketFromHash(`#ticket=${t}&x=1`)).toBeNull();
    expect(ticketFromHash("#ticket=abc")).toBeNull();
    expect(ticketFromHash("")).toBeNull();
  });
});

describe("isNewer", () => {
  const env = (topic: string, seq: number): Envelope => ({
    v: 1,
    type: "snapshot",
    topic,
    seq,
  });

  it("drops an older snapshot of the same topic", () => {
    const last = new Map<string, number>();
    expect(isNewer(last, env("repos", 5))).toBe(true);
    expect(isNewer(last, env("repos", 3))).toBe(false);
    expect(isNewer(last, env("repos", 5))).toBe(false);
    expect(isNewer(last, env("egress.requests", 4))).toBe(true);
    expect(isNewer(last, env("repos", 6))).toBe(true);
  });
});

describe("sessionColor", () => {
  it("maps the /color names of Claude Code and nothing else", () => {
    expect(sessionColor("green")).toMatch(/^#[0-9a-f]{6}$/);
    expect(sessionColor("default")).toBeNull();
    expect(sessionColor("toString")).toBeNull();
    expect(sessionColor(undefined)).toBeNull();
  });
});

describe("sessionKind", () => {
  it("starts a chat for claude only when the user chose it", () => {
    expect(sessionKind("claude", true)).toBe("chat");
    expect(sessionKind("claude", false)).toBe("claude");
    expect(sessionKind("shell", true)).toBe("shell");
  });
});

describe("parsePorts", () => {
  it("takes a list of ports, without 22", () => {
    expect(parsePorts("8080, 5432 8080")).toEqual([8080, 5432]);
    expect(parsePorts("")).toEqual([]);
    expect(parsePorts("22")).toBeNull();
    expect(parsePorts("70000")).toBeNull();
    expect(parsePorts("80a")).toBeNull();
  });
});
