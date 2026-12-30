import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  type AgentInfo,
  agentModel,
  agentUsage,
  ago,
  answerText,
  applyLine,
  btwQuestion,
  type ChatItem,
  type ChatModel,
  cacheState,
  cacheText,
  chatModes,
  chatRows,
  checkFiles,
  classify,
  currentModel,
  endAgents,
  errorPreview,
  exitText,
  filesBytesMax,
  headerLine,
  headerParts,
  LineReader,
  loadedSkills,
  modeInfo,
  msText,
  newChat,
  nextMode,
  parts,
  planAuto,
  questionsOf,
  recommended,
  resultMax,
  safeName,
  sendMax,
  sendSize,
  stillPending,
  textMax,
  toBase64,
  toolHead,
  toolLabel,
  toolOf,
  toolSummary,
  turnSkills,
  turnStats,
  turnText,
  turnTitle,
  workVerb,
  workVerbs,
} from "./chat";

// The output of claude -p in the spike of F038 (docs/spikes.md).
const fixture = readFileSync(
  new URL("../../../internal/guest/testdata/chat-spike.jsonl", import.meta.url),
  "utf8",
);

// The output of claude -p in the spike of F039: models, effort, modes,
// attachments and resume (docs/spikes.md).
const fixture2 = readFileSync(
  new URL("../../../internal/guest/testdata/chat-spike2.jsonl", import.meta.url),
  "utf8",
);

const line = (v: object) => JSON.stringify(v);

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

  it("puts the body of a skill into the closed Skill row, not into a bubble", () => {
    const st = newChat();
    const line = (o: object) => applyLine(st, JSON.stringify(o));
    line({
      type: "assistant",
      message: {
        id: "m1",
        content: [{ type: "tool_use", id: "t1", name: "Skill", input: { skill: "scraibe" } }],
      },
    });
    line({
      type: "user",
      message: {
        role: "user",
        content: [{ type: "tool_result", tool_use_id: "t1", content: "Launching skill: scraibe" }],
      },
    });
    line({
      type: "user",
      isSynthetic: true,
      message: { role: "user", content: [{ type: "text", text: "# scraibe\n\nRules." }] },
    });
    line({
      type: "user",
      message: { role: "user", content: "Base directory for this skill: /s\n\nMore." },
    });
    expect(st.items.some((i) => i.kind === "user")).toBe(false);
    const tool = st.items.find((i) => i.kind === "tool");
    expect(tool?.kind === "tool" && tool.result).toBe(
      "Launching skill: scraibe\n\n# scraibe\n\nRules.\n\nBase directory for this skill: /s\n\nMore.",
    );
    line({ type: "user", message: { role: "user", content: "hi" } });
    expect(st.items.filter((i) => i.kind === "user").length).toBe(1);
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
        response: { subtype: "success", request_id: "jad-1", response: { mode: "plan" } },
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
    expect(st.items[1]).toEqual({
      kind: "note",
      text: "1.5 s · $0.0100",
      usage: { secs: "1.5 s", cost: 0.01, tokens: undefined },
    });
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

  it("cycles the modes with Shift+Tab and switches Plan and Auto with Alt+P", () => {
    expect(chatModes.map(nextMode)).toEqual(["acceptEdits", "plan", "auto", "default"]);
    expect(nextMode("bypassPermissions")).toBe("default");
    expect(nextMode("")).toBe("default");
    expect(planAuto("plan")).toBe("auto");
    expect(planAuto("auto")).toBe("plan");
    expect(planAuto("default")).toBe("plan");
    expect(chatModes.map((m) => modeInfo[m]?.name)).toEqual([
      "Manual",
      "Accept edits",
      "Plan",
      "Auto",
    ]);
  });

  it("takes the settings of jad_state and system/status", () => {
    const st = newChat();
    st.model = "claude-haiku-5-5";
    applyLine(
      st,
      line({
        type: "jad_state",
        mode: "auto",
        model: "sonnet",
        model_id: "claude-sonnet-5-5",
        effort: "high",
        ultracode: true,
        ultracode_available: true,
      }),
    );
    expect(st).toMatchObject({
      mode: "auto",
      modelValue: "sonnet",
      model: "claude-sonnet-5-5",
      effort: "high",
      ultracode: true,
      ultracodeAvailable: true,
    });
    applyLine(
      st,
      line({
        type: "jad_state",
        mode: "",
        model: "",
        model_id: "",
        effort: "",
        ultracode: false,
        ultracode_available: false,
      }),
    );
    expect(st).toMatchObject({
      mode: "auto",
      modelValue: "",
      model: "claude-sonnet-5-5",
      effort: "high",
      ultracode: false,
      ultracodeAvailable: false,
    });
    applyLine(
      st,
      line({ type: "system", subtype: "status", status: null, permissionMode: "plan" }),
    );
    expect(st.mode).toBe("plan");
    applyLine(st, line({ type: "system", subtype: "status", status: null }));
    expect(st.mode).toBe("plan");
    expect(st.items).toEqual([]);
  });

  it("shows jad_error and jad_skipped as notes", () => {
    const st = newChat();
    applyLine(st, line({ type: "jad_error", op: "model", error: "Model 'x' not found" }));
    applyLine(st, line({ type: "jad_error", op: "settings", error: "<b>no</b>" }));
    applyLine(st, line({ type: "jad_skipped", bytes: 1234567 }));
    expect(st.items).toEqual([
      { kind: "note", text: "Model: Model 'x' not found", error: true },
      { kind: "note", text: "Chat setup: <b>no</b>", error: true },
      { kind: "note", text: "A line of 1234567 bytes was too long to show." },
    ]);
  });

  it("shows a resumed chat without a busy state", () => {
    const st = newChat();
    applyLine(
      st,
      line({ type: "jad_history", phase: "begin", id: "u", title: "Kiwi", dropped: 3 }),
    );
    expect(st.items).toEqual([
      { kind: "note", text: "Resumed chat: Kiwi" },
      { kind: "note", text: "3 earlier messages are not shown." },
    ]);
    applyLine(
      st,
      line({
        type: "user",
        message: { role: "user", content: "Remember kiwi" },
        jad_history: true,
      }),
    );
    applyLine(
      st,
      line({
        type: "assistant",
        message: { id: "m", role: "assistant", content: [{ type: "text", text: "ok" }] },
        jad_history: true,
      }),
    );
    expect(st.busy).toBe(false);
    expect(st.items.slice(2)).toEqual([
      { kind: "user", text: "Remember kiwi" },
      { kind: "text", text: "ok" },
    ]);
    st.busy = true;
    applyLine(st, line({ type: "jad_history", phase: "end", id: "u" }));
    expect(st.busy).toBe(false);
    applyLine(st, line({ type: "jad_history", phase: "begin", id: "u", title: "", dropped: 0 }));
    expect(st.items.at(-1)).toEqual({ kind: "note", text: "Resumed chat: Past chat" });
  });

  it("puts the text and the attachments of a message in one item", () => {
    const st = newChat();
    applyLine(
      st,
      line({
        type: "user",
        message: {
          role: "user",
          content: [
            { type: "text", text: "Look <img src=x>" },
            {
              type: "jad_attachment",
              kind: "image",
              name: "",
              media_type: "image/png",
              size: 70,
            },
            {
              type: "jad_attachment",
              kind: "document",
              name: "s.pdf",
              media_type: "application/pdf",
              size: 3168,
            },
          ],
        },
        isReplay: true,
      }),
    );
    expect(st.items).toEqual([
      {
        kind: "user",
        text: "Look <img src=x>",
        files: [
          { kind: "image", name: "image", mediaType: "image/png", size: 70 },
          { kind: "document", name: "s.pdf", mediaType: "application/pdf", size: 3168 },
        ],
      },
    ]);
    expect(st.busy).toBe(true);
  });

  it("shows the attachment of a tool result as its name", () => {
    const st = newChat();
    applyLine(
      st,
      line({
        type: "assistant",
        message: { id: "a", content: [{ type: "tool_use", id: "t", name: "Read", input: {} }] },
      }),
    );
    applyLine(
      st,
      line({
        type: "user",
        message: {
          content: [
            {
              type: "tool_result",
              tool_use_id: "t",
              content: [
                { type: "text", text: "read" },
                { type: "jad_attachment", kind: "image", name: "", media_type: "image/png" },
              ],
            },
          ],
        },
      }),
    );
    expect(st.items[0]).toMatchObject({ kind: "tool", result: "read\n[image]" });
  });

  it("shows the second spike without any attachment data", () => {
    const st = run(fixture2);
    expect(st.busy).toBe(false);
    expect(st.items.some((i) => i.kind === "text" && i.live)).toBe(false);
    const users = st.items.filter((i) => i.kind === "user");
    const withFiles = users.filter((i) => i.files);
    expect(withFiles.length).toBeGreaterThanOrEqual(3);
    expect(withFiles.flatMap((i) => i.files ?? []).map((f) => f.name)).toContain("notes.txt");
    // No item holds base64 or the data of a file.
    const all = JSON.stringify(st.items);
    expect(all).not.toContain("iVBORw0KGgo");
    expect(all).not.toContain("<base64");
    expect(all).not.toContain("The secret word is: walrus");
    // Plan mode asks for ExitPlanMode.
    expect(st.items.some((i) => i.kind === "perm" && i.name === "ExitPlanMode")).toBe(true);
  });

  it("finds the current model by value, then by id", () => {
    const m = (value: string, resolved: string): ChatModel => ({
      value,
      resolved_model: resolved,
      display_name: value,
      description: "",
      supports_effort: true,
      supports_auto_mode: true,
    });
    const models = [
      m("default", "claude-opus-5-5"),
      m("opus", "claude-opus-5-5"),
      m("sonnet", "claude-sonnet-5-5"),
    ];
    const st = newChat();
    st.model = "claude-opus-5-5";
    expect(currentModel(st, models)?.value).toBe("default");
    st.modelValue = "opus";
    expect(currentModel(st, models)?.value).toBe("opus");
    st.modelValue = "";
    st.model = "claude-x";
    expect(currentModel(st, models)).toBeNull();
    expect(currentModel(st, [])).toBeNull();
  });

  it("classifies files to attach", () => {
    const enc = new TextEncoder();
    expect(classify("a.png", "image/png", new Uint8Array([0x89, 0x50]))).toBe("image/png");
    expect(classify("s.pdf", "", enc.encode("%PDF-1.4\n"))).toBe("application/pdf");
    expect(classify("s.bin", "application/pdf", new Uint8Array([1]))).toBe("application/pdf");
    expect(classify("notes", "", enc.encode("héllo\n"))).toBe("text/plain");
    expect(classify("a.go", "text/x-go", enc.encode("package a\n"))).toBe("text/plain");
    expect(classify("x.bin", "", new Uint8Array([0x61, 0, 0x62]))).toBeNull();
    expect(classify("x.bin", "", new Uint8Array([0xff, 0xfe, 0xc3]))).toBeNull();
    expect(classify("x.pdf", "", enc.encode("not a pdf\u0000"))).toBeNull();
  });

  it("checks the count and the size of the files", () => {
    expect(checkFiles([1, 2, 3])).toBe("");
    expect(checkFiles(Array(9).fill(1))).toBe("At most 8 files can be attached.");
    expect(checkFiles([filesBytesMax, 1])).toBe("Attachments are larger than 512 KB in total.");
    expect(checkFiles([5, 0])).toBe("A file is empty.");
  });

  it("encodes base64 like atob decodes it", () => {
    const b = new Uint8Array(100 * 1024);
    for (let i = 0; i < b.length; i++) {
      b[i] = Math.floor(Math.random() * 256);
    }
    const back = Uint8Array.from(atob(toBase64(b)), (c) => c.charCodeAt(0));
    expect(back).toEqual(b);
    expect(toBase64(new Uint8Array())).toBe("");
  });

  it("gives a relative time", () => {
    const now = 1_766_000_000_000;
    expect(ago(1_766_000_000 - 30, now)).toBe("just now");
    expect(ago(1_766_000_000 - 600, now)).toBe("10 min ago");
    expect(ago(1_766_000_000 - 7200, now)).toBe("2 h ago");
    expect(ago(1_766_000_000 - 86400, now)).toBe("yesterday");
    expect(ago(1_766_000_000 - 3 * 86400, now)).toBe("3 days ago");
    expect(ago(0, now)).toBe("");
  });
});

describe("sendSize", () => {
  it("counts the escapes of Go and the base64 of the files", () => {
    expect(sendSize("ab", [])).toBe(2);
    expect(sendSize("<&>", [])).toBe(18);
    expect(sendSize('"\n\u0001é', [])).toBe(2 + 2 + 6 + 2);
    expect(sendSize("", [3])).toBe(4 + 400);
  });

  it("refuses text and files that each fit but not together", () => {
    const html = "<a>".repeat(textMax / 3);
    expect(sendSize(html, [])).toBeGreaterThan(sendMax);
    expect(sendSize("x".repeat(250 * 1024), [filesBytesMax])).toBeGreaterThan(sendMax);
    expect(sendSize("x".repeat(100 * 1024), [filesBytesMax])).toBeLessThan(sendMax);
  });
});

describe("safeName", () => {
  it("replaces control characters and slashes", () => {
    expect(safeName("a/b\\c\u0001.txt")).toBe("a_b_c_.txt");
    expect(safeName("")).toBe("file");
  });

  it("cuts a long name to 255 bytes and keeps the extension", () => {
    const name = `${"日".repeat(100)}.pdf`;
    const s = safeName(name);
    expect(new TextEncoder().encode(s).length).toBeLessThanOrEqual(255);
    expect(s.endsWith(".pdf")).toBe(true);
    expect(s.startsWith("日")).toBe(true);
  });
});

// The output of a chat that started a background agent on haiku and a
// foreground agent on sonnet (docs/spikes.md, F039).
const agentsFixture = readFileSync(
  new URL("../../../internal/guest/testdata/chat-spike-agents.jsonl", import.meta.url),
  "utf8",
);

describe("agent map", () => {
  it("lists the agents with their models, and keeps their lines out of the chat", () => {
    const st = run(agentsFixture);
    expect(st.agents).toHaveLength(2);
    const [bg, fg] = st.agents as [AgentInfo, AgentInfo];
    expect(bg).toMatchObject({
      description: "Haiku 2+2 background answer",
      agentType: "general-purpose",
      asked: "haiku",
      model: "claude-haiku-5-5",
      background: true,
      status: "completed",
      summary: "Four",
      tokens: 18291,
    });
    expect(fg).toMatchObject({
      asked: "sonnet",
      background: false,
      status: "completed",
      summary: "Paris",
    });
    // No bubble for the prompt of an agent, its answer or the task notice.
    expect(
      st.items.some((i) => i.kind === "user" && i.text.includes("capital of France? Answer")),
    ).toBe(false);
    expect(st.items.some((i) => i.kind === "user" && i.text.includes("task-notification"))).toBe(
      false,
    );
    expect(st.items.some((i) => i.kind === "text" && i.text === "Four")).toBe(false);
    expect(st.items.filter((i) => i.kind === "tool" && i.name === "Agent")).toHaveLength(2);
    expect(agentModel(bg, st.model)).toBe("claude-haiku-5-5");
    expect(agentModel(fg, st.model)).toBe("sonnet");
    expect(agentUsage(bg)).toBe("18.3k tokens · 1.2 s");
  });

  it("names the model of the chat for an agent that asks for none", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "assistant",
        message: {
          id: "m",
          content: [{ type: "tool_use", id: "t1", name: "Agent", input: { description: "d" } }],
        },
      }),
    );
    expect(agentModel(st.agents[0] as AgentInfo, "claude-opus-5-5")).toBe(
      "claude-opus-5-5 (as the chat)",
    );
    applyLine(
      st,
      JSON.stringify({
        type: "system",
        subtype: "task_started",
        task_id: "x",
        tool_use_id: "t1",
        task_type: "local_agent",
        is_backgrounded: true,
      }),
    );
    applyLine(
      st,
      JSON.stringify({
        type: "system",
        subtype: "task_updated",
        task_id: "x",
        patch: { status: "failed" },
      }),
    );
    expect(st.agents[0]).toMatchObject({ taskId: "x", background: true, status: "failed" });
  });
});

describe("agent ends", () => {
  const call = (id: string, bg: boolean, past = false) =>
    JSON.stringify({
      type: "assistant",
      ...(past ? { jad_history: true } : {}),
      message: {
        id: `m${id}`,
        content: [{ type: "tool_use", id, name: "Agent", input: { run_in_background: bg } }],
      },
    });

  it("ends the agents of a past chat, foreground agents with the turn, and all on exit", () => {
    const st = newChat();
    applyLine(st, JSON.stringify({ type: "jad_history", phase: "begin", title: "t" }));
    applyLine(st, call("old", true, true));
    applyLine(st, JSON.stringify({ type: "jad_history", phase: "end" }));
    expect(st.agents[0]?.status).toBe("ended");
    applyLine(st, call("fg", false));
    applyLine(st, call("bg", true));
    applyLine(st, JSON.stringify({ type: "result", subtype: "success" }));
    expect(st.agents.map((a) => a.status)).toEqual(["ended", "stopped", "running"]);
    endAgents(st, true, "stopped");
    expect(st.agents[2]?.status).toBe("stopped");
  });

  it("takes the report of a hand-back and shows no bubble for it", () => {
    const st = newChat();
    applyLine(st, call("t1", true));
    applyLine(
      st,
      JSON.stringify({
        type: "system",
        subtype: "task_started",
        task_id: "a1",
        tool_use_id: "t1",
        task_type: "local_agent",
        is_backgrounded: true,
      }),
    );
    applyLine(st, JSON.stringify({ type: "result", subtype: "success" }));
    applyLine(
      st,
      JSON.stringify({
        type: "user",
        origin: {
          kind: "peer",
          from: "a1",
          senderTaskId: "a1",
          handback: true,
          handbackReportText: "Six",
        },
        message: {
          content:
            'Another Claude session sent a message:\n<agent-message from="a1">\n  Six\n</agent-message>',
        },
      }),
    );
    expect(st.busy).toBe(true);
    applyLine(
      st,
      JSON.stringify({
        type: "system",
        subtype: "task_notification",
        task_id: "a1",
        status: "completed",
        summary: 'Agent "x" finished',
      }),
    );
    expect(st.agents[0]).toMatchObject({ status: "completed", summary: "Six" });
    expect(st.items.filter((i) => i.kind === "user")).toEqual([]);
  });

  it("shows a turn that a task notice starts as busy, with no bubble", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "user",
        message: { content: "<task-notification>\n<task-id>x</task-id>" },
      }),
    );
    expect(st.busy).toBe(true);
    expect(st.items).toEqual([]);
  });
});

describe("prompt cache", () => {
  it("takes the lifetime from the usage of the main conversation", () => {
    const st = run(agentsFixture);
    // The main messages write the 1 h cache; the agent writes the 5 min cache.
    expect(st.cache?.ttlMs).toBe(3600_000);
    const at = st.cache?.at ?? 0;
    expect(cacheState(st.cache, false, at + 10 * 60_000)).toEqual({
      kind: "warm",
      minutesLeft: 50,
    });
    const cold = cacheState(st.cache, false, at + 61 * 60_000);
    expect(cold).toEqual({ kind: "cold", idleMs: 61 * 60_000, compacted: false });
    expect(cacheText(cold)).toContain("idle 1 h 1 min");
    expect(cacheState(null, false, 0)).toEqual({ kind: "unknown" });
    // A time ahead of the clock gives at most the lifetime.
    expect(cacheState({ ttlMs: 3600_000, at: at + 90_000 }, false, at)).toEqual({
      kind: "warm",
      minutesLeft: 60,
    });
    applyLine(st, JSON.stringify({ type: "system", subtype: "compact_boundary" }));
    expect(cacheState(st.cache, st.compacted, at)).toMatchObject({ kind: "cold", compacted: true });
  });

  it("knows no lifetime from a cache read alone", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "assistant",
        message: { id: "m", content: [], usage: { cache_read_input_tokens: 9 } },
      }),
    );
    expect(st.cache).toBeNull();
  });

  it("keeps the lifetime on a cache read", () => {
    const st = newChat();
    const msg = (cc: object, read: number) =>
      JSON.stringify({
        type: "assistant",
        timestamp: "2026-12-18T10:00:00Z",
        message: {
          id: "m",
          content: [],
          usage: { cache_creation: cc, cache_read_input_tokens: read },
        },
      });
    applyLine(st, msg({ ephemeral_5m_input_tokens: 10, ephemeral_1h_input_tokens: 0 }, 0));
    expect(st.cache).toEqual({ ttlMs: 300_000, at: Date.parse("2026-12-18T10:00:00Z") });
    applyLine(st, msg({}, 500));
    expect(st.cache?.ttlMs).toBe(300_000);
  });
});

describe("turnText", () => {
  const u = { secs: "27.5 s", cost: 0.1821, tokens: { in: 45210, out: 812 } };
  it("shows tokens or cost", () => {
    expect(turnText(u, "tokens")).toBe("27.5 s · 45.2k in · 812 out");
    expect(turnText(u, "cost")).toBe("27.5 s · $0.1821");
  });
  it("falls back to the value that is there", () => {
    expect(turnText({ secs: "1 s", cost: 0.01 }, "tokens")).toBe("1 s · $0.0100");
    expect(turnText({ secs: "1 s", tokens: { in: 5, out: 2 } }, "cost")).toBe("1 s · 5 in · 2 out");
  });
});

describe("workVerb", () => {
  it("picks a word from the list for each number", () => {
    expect(workVerb(0)).toBe(workVerbs[0]);
    expect(workVerb(0.999999)).toBe(workVerbs[workVerbs.length - 1]);
    expect(workVerb(1)).toBe(workVerbs[workVerbs.length - 1]);
  });
  it("has the spinner verbs of Claude Code and the words of jad, each one time", () => {
    expect(new Set(workVerbs).size).toBe(workVerbs.length);
    expect(workVerbs).toContain("Kerfuffling");
    expect(workVerbs).toContain("Whittling");
  });
  it("takes the spinnerVerbs setting of Claude", () => {
    expect(workVerb(0.99, { mode: "replace", words: ["Zorping", "Blipping"] })).toBe("Blipping");
    expect(workVerb(0, { mode: "replace", words: ["Zorping", "Blipping"] })).toBe("Zorping");
    expect(workVerb(0.999, { mode: "append", words: ["Zorping"] })).toBe("Zorping");
    expect(workVerb(0, { mode: "append", words: ["Zorping"] })).toBe(workVerbs[0]);
  });
  it("reads the setting from a jad_state line", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "jad_state",
        spinner_mode: "replace",
        spinner_verbs: ["Zorping", 3, ""],
      }),
    );
    expect(st.verbs).toEqual({ mode: "replace", words: ["Zorping"] });
    applyLine(st, JSON.stringify({ type: "jad_state" }));
    expect(st.verbs).toBeNull();
  });
});

describe("questions", () => {
  const input = {
    questions: [
      {
        question: "Which tag?",
        header: "Version",
        options: [
          { label: "v0.2.0", description: "minor" },
          { label: "v0.1.1", preview: "x" },
          { nope: 1 },
        ],
        multiSelect: false,
      },
      { header: "no text" },
      {
        question: "Which parts?",
        options: [{ label: "a" }, { label: "b" }, { label: "c" }],
        multiSelect: true,
      },
    ],
  };

  it("reads the questions and drops the broken ones", () => {
    const qs = questionsOf(input);
    expect(qs.map((q) => q.question)).toEqual(["Which tag?", "Which parts?"]);
    expect(qs[0]?.options).toEqual([
      { label: "v0.2.0", description: "minor", preview: "" },
      { label: "v0.1.1", description: "", preview: "x" },
    ]);
    expect(qs[1]?.multiSelect).toBe(true);
    expect(questionsOf(null)).toEqual([]);
    expect(questionsOf({ questions: "x" })).toEqual([]);
  });

  it("joins the picks in the order of the options, the own text last", () => {
    const [, q] = questionsOf(input);
    if (!q) {
      throw new Error("no second question");
    }
    expect(answerText(q, ["c", "a"], "")).toBe("a, c");
    expect(answerText(q, ["b"], "  and d ")).toBe("b, and d");
    expect(answerText(q, [], " ")).toBe("");
  });
});

describe("stderr of the chat", () => {
  it("keeps the last lines that are not JSON", () => {
    const st = newChat();
    applyLine(st, `"content":[]}}`);
    applyLine(st, "");
    applyLine(st, `{"type":"system","subtype":"init"}`);
    for (let i = 0; i < 7; i++) {
      applyLine(st, `line ${i}`);
    }
    expect(st.stderr).toEqual(["line 2", "line 3", "line 4", "line 5", "line 6"]);
  });

  it("gives a hint for an unknown option", () => {
    expect(exitText(1, [])).toBe("Claude ended with exit code 1.");
    expect(exitText(1, ["error: unknown option '--permission-prompts'"])).toContain(
      "too old for the chat",
    );
  });
});

describe("chat header", () => {
  it("gives the skills of the turn after the last user message", () => {
    const skill = (id: string, name: string) =>
      ({
        kind: "tool",
        id,
        name: "Skill",
        input: { skill: name },
        result: "",
        error: false,
      }) as const;
    const items = [
      { kind: "user", text: "a" } as const,
      skill("1", "old"),
      { kind: "user", text: "b" } as const,
      skill("2", "new"),
      skill("3", "new"),
    ];
    expect(turnSkills(items)).toEqual(["new"]);
    expect(turnSkills([skill("1", "x")])).toEqual(["x"]);
    expect(turnSkills([{ kind: "user", text: "c" }])).toEqual([]);
  });

  it("takes the available skills from init", () => {
    const st = newChat();
    expect(st.skills).toBeNull();
    applyLine(st, JSON.stringify({ type: "system", subtype: "init" }));
    expect(st.skills).toBeNull();
    applyLine(st, JSON.stringify({ type: "system", subtype: "init", skills: ["a", 3, "", "b"] }));
    expect(st.skills).toEqual(["a", "b"]);
  });

  it("takes version and plan from jad_state and cwd from init", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "jad_state",
        effort: "medium",
        version: "2.1.353",
        plan: "Claude Max",
      }),
    );
    applyLine(
      st,
      JSON.stringify({
        type: "system",
        subtype: "init",
        model: "claude-opus-5-5",
        cwd: "/home/u/repo",
      }),
    );
    expect([st.version, st.plan, st.cwd]).toEqual(["2.1.353", "Claude Max", "/home/u/repo"]);
    const opus = {
      value: "default",
      resolved_model: "claude-opus-5-5",
      display_name: "Opus 5.5",
      supports_effort: true,
    };
    expect(headerLine(st, opus as ChatModel)).toBe("Opus 5.5 with medium effort · Claude Max");
    expect(headerLine(st, { ...opus, supports_effort: false } as ChatModel)).toBe(
      "Opus 5.5 · Claude Max",
    );
    expect(headerLine(newChat(), null)).toBe("");
  });
});

describe("chat rows", () => {
  const tool = (id: string, name: string, result: string | null, error = false): ChatItem => ({
    kind: "tool",
    id,
    name,
    input: {},
    result,
    error,
  });
  it("groups runs of successful calls of one tool and keeps others alone", () => {
    const items: ChatItem[] = [
      tool("1", "Read", "x"),
      tool("2", "Read", "y"),
      tool("3", "Read", "z", true),
      tool("4", "Grep", "a"),
      tool("5", "Grep", null),
      tool("6", "Agent", "r"),
      tool("7", "Agent", "r"),
    ];
    expect(chatRows(items)).toEqual([
      { kind: "group", at: 0, name: "Read", ats: [0, 1] },
      { kind: "item", at: 2 },
      { kind: "item", at: 3 },
      { kind: "item", at: 4 },
      { kind: "item", at: 5 },
      { kind: "item", at: 6 },
    ]);
  });
  it("shows an AskUserQuestion call with a request only as its card", () => {
    const items: ChatItem[] = [
      tool("q", "AskUserQuestion", null),
      {
        kind: "perm",
        request: "r",
        tool: "AskUserQuestion",
        name: "AskUserQuestion",
        description: "",
        input: {},
        toolUse: "q",
        answer: "",
      },
      tool("q2", "AskUserQuestion", "answered"),
    ];
    expect(chatRows(items)).toEqual([
      { kind: "item", at: 1 },
      { kind: "item", at: 2 },
    ]);
    expect(toolOf(items, "q")?.id).toBe("q");
    expect(toolOf(items, "")).toBeNull();
  });
});

describe("tool facts", () => {
  it("takes the time and the exit code from the result", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "assistant",
        message: {
          id: "a",
          content: [{ type: "tool_use", id: "t", name: "Bash", input: { command: "false" } }],
        },
      }),
    );
    applyLine(
      st,
      JSON.stringify({
        type: "user",
        message: {
          content: [
            { type: "tool_result", tool_use_id: "t", is_error: true, content: "Exit code 2\nboom" },
          ],
        },
        tool_use_result: { durationMs: 840 },
      }),
    );
    expect(st.items[0]).toMatchObject({ kind: "tool", error: true, ms: 840, exit: 2 });
    expect(msText(840)).toBe("840 ms");
    expect(msText(2400)).toBe("2.4 s");
  });
});

describe("turn stats", () => {
  it("shows time and tokens and gives the details in the title", () => {
    const st = newChat();
    applyLine(
      st,
      JSON.stringify({
        type: "result",
        subtype: "success",
        duration_ms: 14000,
        duration_api_ms: 12300,
        num_turns: 3,
        total_cost_usd: 0.1234,
        usage: {
          input_tokens: 400,
          cache_creation_input_tokens: 1000,
          cache_read_input_tokens: 98000,
          output_tokens: 778,
        },
      }),
    );
    const n = st.items[0];
    if (n?.kind !== "note" || !n.usage) {
      throw new Error("no usage");
    }
    expect(turnStats(n.usage)).toEqual({ secs: "14.0s", up: "99.4k", down: "778" });
    expect(turnTitle(n.usage)).toBe(
      "Time 14.0 s (API 12.3 s)\nInput 99.4k tokens\n  new 400 · cache write 1.0k · cache read 98.0k\nOutput 778 tokens\nCost $0.1234\nRequests 3",
    );
    expect(turnStats({ secs: "1.0 s" })).toEqual({ secs: "1.0s", up: "", down: "" });
    expect(turnTitle({ secs: "1.0 s" })).toBe("Time 1.0 s");
  });
});

describe("header and labels", () => {
  it("gives the parts of the header", () => {
    const st = newChat();
    st.model = "claude-opus-5-5";
    st.effort = "high";
    st.plan = "Claude Max";
    expect(headerParts(st, null)).toEqual({
      model: "claude-opus-5-5",
      effort: "high",
      plan: "Claude Max",
    });
  });
  it("names tools and finds the recommended option", () => {
    expect(toolLabel("Bash")).toBe("Run");
    expect(toolLabel("mcp__chaoz__search")).toBe("search (chaoz)");
    expect(toolLabel("Other")).toBe("Other");
    expect(toolHead("Bash", "make test")).toEqual({ label: "", icon: false, code: true });
    expect(toolHead("Agent", "Review the diff")).toEqual({ label: "", icon: true, code: false });
    expect(toolHead("Read", "src/a.ts")).toEqual({ label: "Read", icon: true, code: true });
    expect(toolHead("Bash", "Bash")).toEqual({ label: "Run", icon: true, code: false });
    expect(recommended("Svelte (Recommended)")).toEqual({ text: "Svelte", rec: true });
    expect(recommended("React")).toEqual({ text: "React", rec: false });
  });
});

describe("errorPreview", () => {
  it("drops the exit code line and keeps two lines", () => {
    expect(errorPreview("Exit code 1\nno match\nidea\nfeature\n")).toEqual({
      text: "no match\nidea",
      more: true,
    });
  });
  it("keeps short output whole", () => {
    expect(errorPreview("Exit code 2\nboom")).toEqual({ text: "boom", more: false });
    expect(errorPreview("a\nb\n")).toEqual({ text: "a\nb", more: false });
  });
  it("gives nothing for empty output", () => {
    expect(errorPreview("")).toEqual({ text: "", more: false });
    expect(errorPreview("Exit code 1")).toEqual({ text: "", more: false });
  });
});

describe("loadedSkills", () => {
  it("lists each skill of a Skill call once, in the order of the first load", () => {
    const tool = (name: string, input: unknown) => ({
      kind: "tool" as const,
      id: name,
      name,
      input,
      result: null,
      error: false,
    });
    expect(
      loadedSkills([
        tool("Skill", { skill: "scuq-scraibe" }),
        tool("Bash", { command: "ls" }),
        tool("Skill", { skill: "jad:jad", args: "x" }),
        tool("Skill", { skill: "scuq-scraibe" }),
        tool("Skill", null),
        { kind: "text", text: "hi" },
      ]),
    ).toEqual(["scuq-scraibe", "jad:jad"]);
  });
});

describe("local command", () => {
  const user = (content: unknown) => line({ type: "user", message: { role: "user", content } });

  it("shows a model switch as a note and sets the model", () => {
    const st = run(
      user("<local-command-stdout>Set model to `opus (claude-opus-5-5)`</local-command-stdout>") +
        "\n",
    );
    expect(st.items).toEqual([{ kind: "note", text: "Model: opus (claude-opus-5-5)" }]);
    expect(st.model).toBe("claude-opus-5-5");
    expect(st.busy).toBe(false);
  });

  it("shows stderr as an error note", () => {
    const st = run(
      user([
        {
          type: "text",
          text: "<local-command-stderr>\x1b[31mNo such model\x1b[0m</local-command-stderr>",
        },
      ]) + "\n",
    );
    expect(st.items).toEqual([{ kind: "note", text: "No such model", error: true }]);
  });

  it("hides the echo of the command and empty output", () => {
    const st = run(
      user("<command-name>/model</command-name>\n<command-args>opus</command-args>") +
        "\n" +
        user("<local-command-stdout></local-command-stdout>") +
        "\n",
    );
    expect(st.items).toEqual([]);
  });

  it("keeps user text that only mentions the tag", () => {
    const st = run(user("why does <local-command-stdout> show?") + "\n");
    expect(st.items).toEqual([{ kind: "user", text: "why does <local-command-stdout> show?" }]);
  });
});

describe("side questions", () => {
  it("reads /btw", () => {
    expect(btwQuestion("/btw what is X?")).toBe("what is X?");
    expect(btwQuestion("  /btw\nline two ")).toBe("line two");
    expect(btwQuestion("/btw")).toBe("");
    expect(btwQuestion("/btwx")).toBeNull();
    expect(btwQuestion("tell me /btw")).toBeNull();
  });
  it("keeps the state of each side question", () => {
    const st = newChat();
    applyLine(st, JSON.stringify({ type: "jad_btw", id: 1, question: "Q", state: "running" }));
    expect(st.side).toEqual([
      { id: 1, question: "Q", state: "running", answer: "", error: "", cost: 0 },
    ]);
    applyLine(
      st,
      JSON.stringify({
        type: "jad_btw",
        id: 1,
        question: "Q",
        state: "done",
        answer: "A",
        cost_usd: 0.5,
      }),
    );
    expect(st.side).toEqual([
      { id: 1, question: "Q", state: "done", answer: "A", error: "", cost: 0.5 },
    ]);
    expect(st.items).toEqual([]);
  });
});

describe("stillPending", () => {
  const user = (text: string): ChatItem => ({ kind: "user", text });
  it("keeps a message until Claude shows it", () => {
    const p = [{ text: "go on", after: 1 }];
    expect(stillPending(p, [user("start")])).toBe(p);
    expect(stillPending(p, [user("start"), user("go on")])).toEqual([]);
  });
  it("does not take a message from an older one with the same text", () => {
    const p = [{ text: "yes", after: 1 }];
    expect(stillPending(p, [user("yes")])).toBe(p);
  });
  it("takes two equal messages one by one", () => {
    const p = [
      { text: "yes", after: 0 },
      { text: "yes", after: 0 },
    ];
    expect(stillPending(p, [user("yes")])).toEqual([{ text: "yes", after: 0 }]);
  });
  it("takes messages that Claude joined", () => {
    const p = [
      { text: "a", after: 0 },
      { text: "b", after: 0 },
    ];
    expect(stillPending(p, [user("a\nb")])).toEqual([]);
  });
});
