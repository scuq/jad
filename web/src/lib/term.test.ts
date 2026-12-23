import { describe, expect, it } from "vitest";
import {
  binaryString,
  dispatch,
  frame,
  isCopyKey,
  linkTarget,
  osc52Text,
  parseFrame,
  type TermHandlers,
} from "./term";

describe("frames", () => {
  it("put the channel in the first 4 bytes, big-endian", () => {
    const f = frame(0x01020304, new Uint8Array([9, 8]));
    expect(Array.from(f)).toEqual([1, 2, 3, 4, 9, 8]);
    const p = parseFrame(f.buffer as ArrayBuffer);
    expect(p?.ch).toBe(0x01020304);
    expect(Array.from(p?.data ?? [])).toEqual([9, 8]);
  });

  it("refuse a frame shorter than the channel", () => {
    expect(parseFrame(new ArrayBuffer(3))).toBeNull();
  });

  it("keep each byte of an onBinary string", () => {
    expect(Array.from(binaryString("\x00\x1b\xff"))).toEqual([0, 27, 255]);
  });
});

describe("dispatch", () => {
  it("clears on attached and reset, and passes exit and error", () => {
    const got: string[] = [];
    const h: TermHandlers = {
      data: () => got.push("data"),
      reset: () => got.push("reset"),
      exit: (c) => got.push(`exit ${c}`),
      error: (t) => got.push(`error ${t}`),
    };
    dispatch({ op: "attached", ch: 1 }, h);
    dispatch({ op: "reset", ch: 1 }, h);
    dispatch({ op: "exit", ch: 1, code: 0 }, h);
    dispatch({ op: "error", ch: 1, error: "gone" }, h);
    dispatch({ op: "other", ch: 1 }, h);
    expect(got).toEqual(["reset", "reset", "exit 0", "error gone"]);
  });
});

describe("osc52Text", () => {
  it("decodes the text of a copy", () => {
    expect(osc52Text(`c;${btoa("https://example.com/a?b=1")}`)).toBe("https://example.com/a?b=1");
    expect(osc52Text(`;${btoa("x")}`)).toBe("x");
  });
  it("refuses a read and bad data", () => {
    expect(osc52Text("c;?")).toBeNull();
    expect(osc52Text("c;%%%")).toBeNull();
    expect(osc52Text("nosemicolon")).toBeNull();
    expect(osc52Text(`c;${btoa("\xff\xfe")}`)).toBeNull();
  });
});

describe("linkTarget", () => {
  it("opens only http and https", () => {
    expect(linkTarget("https://chaoz.example/oauth/authorize?x=1")).toBe(
      "https://chaoz.example/oauth/authorize?x=1",
    );
    expect(linkTarget("javascript:alert(1)")).toBeNull();
    expect(linkTarget("file:///etc/passwd")).toBeNull();
    expect(linkTarget("not a url")).toBeNull();
  });
});

describe("isCopyKey", () => {
  const k = (key: string, m: Partial<KeyboardEvent>) => ({
    key,
    ctrlKey: false,
    shiftKey: false,
    metaKey: false,
    altKey: false,
    ...m,
  });
  it("is Ctrl+Shift+C on Linux and Cmd+C on macOS", () => {
    expect(isCopyKey(k("C", { ctrlKey: true, shiftKey: true }), false)).toBe(true);
    expect(isCopyKey(k("c", { ctrlKey: true }), false)).toBe(false);
    expect(isCopyKey(k("c", { metaKey: true }), true)).toBe(true);
    expect(isCopyKey(k("c", { ctrlKey: true }), true)).toBe(false);
  });
});
