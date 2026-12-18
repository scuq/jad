import { describe, expect, it } from "vitest";
import { binaryString, dispatch, frame, parseFrame, type TermHandlers } from "./term";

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
