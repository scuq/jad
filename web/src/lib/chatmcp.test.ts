import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  applyLine,
  applySettings,
  type ElicitItem,
  elicitContent,
  elicitFields,
  mcpLevel,
  newChat,
  pairs,
} from "./chat";

// The MCP spike of ADR-016 (docs/spikes.md).
const fixture = readFileSync(
  new URL("../../../internal/guest/testdata/chat-spike-mcp.jsonl", import.meta.url),
  "utf8",
)
  .trim()
  .split("\n");
const elicitLine = fixture.find((l) => l.includes('"elicitation"')) ?? "";

describe("chat MCP", () => {
  it("shows an elicitation of the fixture as a form", () => {
    const st = newChat();
    applyLine(st, elicitLine);
    const e = st.items[0] as ElicitItem;
    expect(e.kind).toBe("elicit");
    expect(e.server).toBe("spike");
    expect(e.message).toBe("Pick a color");
    expect(e.mode).toBe("form");
    expect(e.fields.map((f) => [f.name, f.type, f.required])).toEqual([
      ["color", "enum", true],
      ["n", "number", false],
    ]);
    expect(e.fields[0]?.options.map((o) => o.value)).toEqual(["red", "blue"]);
  });

  it("closes an open elicitation on a cancel and at the end of the turn", () => {
    const st = newChat();
    applyLine(st, elicitLine);
    applyLine(
      st,
      JSON.stringify({
        type: "control_cancel_request",
        request_id: (st.items[0] as ElicitItem).request,
      }),
    );
    expect((st.items[0] as ElicitItem).answer).toBe("gone");
    const st2 = newChat();
    applyLine(st2, elicitLine);
    applyLine(st2, JSON.stringify({ type: "result", subtype: "success" }));
    expect((st2.items[0] as ElicitItem).answer).toBe("gone");
  });

  it("reads the field types, labels, order and defaults of a schema", () => {
    const f = elicitFields(
      {
        type: "object",
        properties: {
          a: { type: "boolean", default: true },
          b: { type: "string", enum: ["x", "y"], enumNames: ["Ex", "Why"] },
          c: { type: "string", oneOf: [{ const: "k", title: "Kay" }] },
          d: { type: "array", items: { enum: ["p", "q"] }, default: ["q"] },
          e: { type: "integer", title: "Count" },
          f: { type: "object" },
        },
        required: ["e"],
      },
      ["e", "a"],
    );
    expect(f.map((x) => x.name)).toEqual(["e", "a", "b", "c", "d", "f"]);
    expect(f.map((x) => x.type)).toEqual([
      "integer",
      "boolean",
      "enum",
      "enum",
      "multi",
      "unsupported",
    ]);
    expect(f[2]?.options).toEqual([
      { value: "x", label: "Ex" },
      { value: "y", label: "Why" },
    ]);
    expect(f[3]?.options).toEqual([{ value: "k", label: "Kay" }]);
    expect(f[1]?.initial).toBe("true");
    expect(f[4]?.initial).toBe("q");
    expect(f[0]?.title).toBe("Count");
  });

  it("builds the content of an accept and refuses bad values", () => {
    const f = elicitFields(
      {
        properties: {
          n: { type: "integer" },
          s: { type: "string" },
          ok: { type: "boolean" },
          m: { type: "array", items: { enum: ["a", "b"] } },
        },
        required: ["n"],
      },
      null,
    );
    expect(elicitContent(f, { n: "3", s: "", ok: "true", m: "a\nb" })).toEqual({
      n: 3,
      ok: true,
      m: ["a", "b"],
    });
    expect(elicitContent(f, { n: "" })).toBe("n: a value is necessary.");
    expect(elicitContent(f, { n: "1.5" })).toBe("n: type a whole number.");
    expect(
      elicitContent(elicitFields({ properties: { o: { type: "object" } } }, null), { o: "x" }),
    ).toMatch(/cannot show/);
  });

  it("keeps the server list, the sign-in and the plugin offers of the guest", () => {
    const st = newChat();
    expect(st.mcp).toBeNull();
    applyLine(
      st,
      JSON.stringify({
        type: "jad_mcp",
        servers: [
          { name: "a", status: "connected", scope: "user", tools: 2 },
          { name: "b", status: "needs-approval", scope: "project", target: "python3 x.py" },
          { status: "connected" },
        ],
      }),
    );
    expect(st.mcp?.map((s) => s.name)).toEqual(["a", "b"]);
    expect(mcpLevel(st.mcp ?? [])).toBe("warn");
    applyLine(
      st,
      JSON.stringify({ type: "jad_mcp_auth", server: "a", url: "javascript:alert(1)" }),
    );
    expect(st.mcpAuth).toBeNull();
    applyLine(
      st,
      JSON.stringify({ type: "jad_mcp_auth", server: "b", url: "https://auth.example/x" }),
    );
    expect(st.mcpAuth).toEqual({ server: "b", url: "https://auth.example/x" });
    applyLine(
      st,
      JSON.stringify({ type: "jad_mcp", servers: [{ name: "b", status: "connected" }] }),
    );
    expect(st.mcpAuth).toBeNull();
    expect(mcpLevel(st.mcp ?? [])).toBe("ok");
    expect(
      mcpLevel([
        { name: "x", status: "failed", scope: "", transport: "", target: "", tools: 0, error: "" },
      ]),
    ).toBe("bad");

    applyLine(
      st,
      JSON.stringify({ type: "jad_plugins", offers: [{ name: "gopls-lsp", language: "go" }, {}] }),
    );
    expect(st.pluginOffers).toEqual([{ name: "gopls-lsp", language: "go", description: "" }]);
    applyLine(
      st,
      JSON.stringify({
        type: "jad_plugin",
        name: "gopls-lsp",
        status: "failed",
        error: "no network",
      }),
    );
    expect(st.plugin).toEqual({ name: "gopls-lsp", status: "failed", error: "no network" });

    const st2 = newChat();
    applySettings(st2, {
      mcp: [{ name: "z", status: "disabled" }],
      plugin_offers: [{ name: "p", language: "go" }],
    });
    expect(st2.mcp?.[0]?.name).toBe("z");
    expect(st2.pluginOffers[0]?.name).toBe("p");
    applySettings(st2, {});
    expect(st2.mcp?.[0]?.name).toBe("z");
  });

  it("reads KEY=value and Name: value lines", () => {
    expect(pairs("A=1\n\n B = x=y ", "=")).toEqual({ A: "1", B: "x=y" });
    expect(pairs("Authorization: Bearer t", ":")).toEqual({ Authorization: "Bearer t" });
    expect(pairs("novalue", "=")).toMatch(/KEY=value/);
  });
});
