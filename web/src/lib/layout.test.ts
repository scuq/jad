import { describe, expect, it } from "vitest";
import { fileKind } from "./fileicon";
import { defaultLayout, parseLayout, presetOf, presets } from "./layout";
import { parseNames, sessionLabel } from "./sessions";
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
