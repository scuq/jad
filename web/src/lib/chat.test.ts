import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { applyLine, LineReader, newChat, parts, resultMax, toolSummary } from "./chat";

// The output of claude -p in the spike of F038 (docs/spikes.md).
const fixture = readFileSync(
  new URL("../../../internal/guest/testdata/chat-spike.jsonl", import.meta.url),
  "utf8",
);

function run(text: string) {
  const st = newChat();
  const r = new LineReader();
  const b = new TextEncoder().encode(text);
  // Chunks of odd size split lines and characters.
  for (let i = 0; i < b.length; i += 777) {
    for (const l of r.push(b.subarray(i, i + 777))) {
      applyLine(st, l);
    }
  }
  return st;
}

describe("chat", () => {
  it("turns the spike output into tool cards, permission prompts and text", () => {
    const st = run(fixture);
    const kinds = st.items.map((i) => i.kind);
    expect(kinds.filter((k) => k === "tool")).toHaveLength(2);
    expect(kinds.filter((k) => k === "perm")).toHaveLength(2);
    const tools = st.items.filter((i) => i.kind === "tool");
    expect(tools[0]).toMatchObject({ name: "Write", error: false });
    expect(tools[0]?.kind === "tool" && tools[0].result).toContain("File created successfully");
    expect(tools[1]).toMatchObject({ name: "Write", error: true, result: "The user declined." });
    // Both requests were answered: their tools have results.
    for (const p of st.items) {
      if (p.kind === "perm") {
        expect(p.answer).toBe("gone");
        expect(p.tool).toBe("Write");
      }
    }
    expect(
      st.items.some(
        (i) => i.kind === "text" && i.text.includes("Created `/tmp/tmpnxv5c7qp/hello.txt`"),
      ),
    ).toBe(true);
    expect(st.items.some((i) => i.kind === "note" && i.text === "Interrupted.")).toBe(true);
    expect(st.items.some((i) => i.kind === "text" && i.live)).toBe(false);
    expect(st.busy).toBe(false);
    expect(st.model).toBe("claude-haiku-5-5");
    expect(st.mode).toBe("default");
  });

  it("streams text and lets the full message replace it", () => {
    const st = newChat();
    const ev = (event: object) =>
      JSON.stringify({ type: "stream_event", api_message_id: "m1", event });
    applyLine(
      st,
      JSON.stringify({
        type: "user",
        message: { role: "user", content: "hi <b>x</b>" },
        isReplay: true,
      }),
    );
    applyLine(st, ev({ type: "message_start", message: { id: "m1" } }));
    applyLine(
      st,
      ev({ type: "content_block_delta", index: 0, delta: { type: "text_delta", text: "Hel" } }),
    );
    applyLine(
      st,
      ev({ type: "content_block_delta", index: 0, delta: { type: "text_delta", text: "lo" } }),
    );
    expect(st.items[1]).toEqual({ kind: "text", text: "Hello", live: true });
    expect(st.busy).toBe(true);
    applyLine(
      st,
      JSON.stringify({
        type: "assistant",
        message: { id: "m1", content: [{ type: "text", text: "Hello!" }] },
      }),
    );
    expect(st.items).toHaveLength(2);
    expect(st.items[0]).toEqual({ kind: "user", text: "hi <b>x</b>" });
    expect(st.items[1]).toEqual({ kind: "text", text: "Hello!", live: false });
  });

  it("keeps an open permission request until the turn ends, and takes the mode", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "control_request",
        request_id: "r1",
        request: {
          subtype: "can_use_tool",
          tool_name: "Bash",
          input: { command: "ls" },
          tool_use_id: "t1",
        },
      }),
    );
    expect(st.items[0]).toMatchObject({ kind: "perm", request: "r1", tool: "Bash", answer: "" });
    applyLine(
      st,
      JSON.stringify({
        type: "control_response",
        response: { subtype: "success", request_id: "aditor-1", response: { mode: "plan" } },
      }),
    );
    expect(st.mode).toBe("plan");
    applyLine(st, JSON.stringify({ type: "control_cancel_request", request_id: "other" }));
    expect(st.items[0]).toMatchObject({ answer: "" });
    applyLine(st, JSON.stringify({ type: "control_cancel_request", request_id: "r1" }));
    expect(st.items[0]).toMatchObject({ answer: "gone" });
    applyLine(
      st,
      JSON.stringify({
        type: "result",
        subtype: "success",
        duration_ms: 1500,
        total_cost_usd: 0.01,
      }),
    );
    expect(st.items[0]).toMatchObject({ answer: "gone" });
    expect(st.items[1]).toEqual({ kind: "note", text: "1.5 s · $0.0100" });
  });

  it("skips lines that are not JSON objects and cuts long results", () => {
    const st = newChat();
    for (const l of [
      'e":"cut start of a replay"}',
      "Error: something on stderr",
      "[1,2]",
      "null",
    ]) {
      applyLine(st, l);
    }
    expect(st.items).toEqual([]);
    applyLine(
      st,
      JSON.stringify({
        type: "assistant",
        message: {
          id: "a",
          content: [{ type: "tool_use", id: "t", name: "Read", input: { file_path: "/x" } }],
        },
      }),
    );
    applyLine(
      st,
      JSON.stringify({
        type: "user",
        message: {
          content: [
            {
              type: "tool_result",
              tool_use_id: "t",
              content: [{ type: "text", text: "x".repeat(resultMax + 5) }],
            },
          ],
        },
      }),
    );
    const t = st.items[0];
    expect(t?.kind === "tool" && t.result?.endsWith("(5 more characters)")).toBe(true);
  });

  it("summarizes tool calls and splits code fences", () => {
    expect(toolSummary("Bash", { command: "ls -la\nrm x" })).toBe("ls -la");
    expect(toolSummary("Write", { file_path: "/work/a.go", content: "x" })).toBe("/work/a.go");
    expect(toolSummary("Thing", {})).toBe("Thing");
    expect(parts("Before\n```go\nfmt.Println()\n```\nAfter")).toEqual([
      { code: false, text: "Before\n" },
      { code: true, text: "fmt.Println()" },
      { code: false, text: "\nAfter" },
    ]);
    expect(parts("open\n```\nstill code")).toEqual([
      { code: false, text: "open\n" },
      { code: true, text: "still code" },
    ]);
  });
});
