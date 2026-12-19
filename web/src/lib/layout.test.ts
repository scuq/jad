import { describe, expect, it } from "vitest";
import { fileKind } from "./fileicon";
import { defaultLayout, parseLayout, presetOf, presets } from "./layout";
import { claudeActive, parseNames, sessionLabel, tabState, tabStateText } from "./sessions";
import type { SessionInfo } from "./types";

describe("parseLayout", () => {
  it("gives the default for missing or broken text", () => {
    expect(parseLayout(null)).toEqual(defaultLayout);
    expect(parseLayout("{not json")).toEqual(defaultLayout);
    expect(parseLayout("[1]")).toEqual(defaultLayout);
  });
  it("keeps the sizes inside their limits", () => {
    const l = parseLayout(
      JSON.stringify({ side: 5, explorer: 20, explorerOpen: false, max: "agents" }),
    );
    expect(l).toEqual({ side: 0.8, explorer: 160, explorerOpen: false, max: "agents" });
    expect(parseLayout(JSON.stringify({ side: "x", max: "all" })).max).toBe("");
  });
  it("finds the preset", () => {
    expect(presetOf({ ...defaultLayout, side: presets.agents.side })).toBe("agents");
    expect(presetOf({ ...defaultLayout, side: 0.5 })).toBe("");
    expect(presetOf({ ...defaultLayout, max: "editor" })).toBe("");
  });
});

describe("sessionLabel", () => {
  const s = (id: number, kind: string): SessionInfo => ({
    id,
    name: "",
    kind,
    argv: [],
    running: true,
    exit_code: 0,
    started: 0,
  });
  const list = [s(1, "claude"), s(2, "shell"), s(3, "claude"), s(4, "codex")];
  it("counts each kind", () => {
    expect(list.map((x) => sessionLabel(list, x, {}, "r"))).toEqual([
      "Claude 1",
      "Shell 1",
      "Claude 2",
      "Codex 1",
    ]);
  });
  it("takes the title of the conversation after a given name", () => {
    const t = { ...s(3, "claude"), title: "Jad installation" };
    expect(sessionLabel(list, t, {}, "r")).toBe("Jad installation");
    expect(sessionLabel(list, t, { "r/3": "review" }, "r")).toBe("review");
  });
  it("takes a given name", () => {
    expect(sessionLabel(list, s(3, "claude"), { "r/3": " review " }, "r")).toBe("review");
    expect(sessionLabel(list, s(3, "claude"), { "x/3": "review" }, "r")).toBe("Claude 2");
  });
  it("keeps only string names", () => {
    expect(parseNames('{"a/1":"x","a/2":3}')).toEqual({ "a/1": "x" });
    expect(parseNames("nope")).toEqual({});
  });
});

describe("fileKind", () => {
  it("knows names and extensions", () => {
    expect(fileKind("main.go")).toBe("code");
    expect(fileKind("README.md")).toBe("doc");
    expect(fileKind("Cargo.toml")).toBe("config");
    expect(fileKind("Makefile")).toBe("script");
    expect(fileKind(".bashrc")).toBe("plain");
    expect(fileKind("logo.PNG")).toBe("image");
  });
});

describe("claudeActive", () => {
  const s = { id: 1, name: "", kind: "chat", argv: [], running: true, exit_code: 0, started: 0 };
  it("is true only while Claude Code works or waits", () => {
    expect(claudeActive(s, "working")).toBe(true);
    expect(claudeActive(s, "waiting")).toBe(true);
    expect(claudeActive(s, "ready")).toBe(false);
    expect(claudeActive(s, "ended")).toBe(false);
    expect(claudeActive({ ...s, kind: "claude" }, "running")).toBe(true);
    expect(claudeActive({ ...s, kind: "claude" }, "ended")).toBe(false);
    expect(claudeActive({ ...s, kind: "shell" }, "running")).toBe(false);
    expect(claudeActive({ ...s, kind: "codex" }, "running")).toBe(false);
  });
});

describe("tabState", () => {
  const s = { id: 1, name: "", kind: "chat", argv: [], running: true, exit_code: 0, started: 0 };
  const a = { busy: false, waiting: false, ready: false, exited: null, count: 0, settled: true };
  it("shows only states that the daemon and the chat report", () => {
    expect(tabState({ ...s, running: false, exit_code: 1 }, true)).toBe("failed");
    expect(tabState({ ...s, running: false }, true)).toBe("ended");
    expect(tabState(s, false, { ...a, busy: true })).toBe("offline");
    expect(tabState(s, true, { ...a, exited: 2 })).toBe("failed");
    expect(tabState(s, true, { ...a, busy: true, waiting: true })).toBe("waiting");
    expect(tabState(s, true, { ...a, busy: true })).toBe("working");
    expect(tabState(s, true, { ...a, ready: true })).toBe("ready");
    expect(tabState(s, true)).toBe("running");
    expect(tabStateText.offline).toBe("disconnected");
  });
});
