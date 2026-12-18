import { describe, expect, it } from "vitest";
import { givenAs, holders, kindsFor, sizeText } from "./secrets";
import type { Grant, Repo } from "./types";

const repo = (id: string, name: string, logins?: Repo["logins"]): Repo => ({
  id,
  name,
  path: `/home/alice/${name}`,
  state: "running",
  guest: { connected: true },
  logins,
});
const grant = (repo: string, name: string): Grant => ({
  id: `${repo}-${name}`,
  repo,
  name,
  created: "",
  source: "user",
});

describe("secret helpers", () => {
  it("list the grants and the logins that use a secret", () => {
    const repos = [
      repo("a1", "alpha", { claude: { kind: "claude-token", secret: "tok" } }),
      repo("b2", "beta"),
    ];
    const grants = [grant("b2", "tok"), grant("a1", "other"), grant("c3", "tok")];
    expect(holders("tok", grants, repos)).toEqual([
      "alpha (claude login)",
      "beta (grant)",
      "c3 (grant)",
    ]);
    expect(holders("none", grants, repos)).toEqual([]);
    expect(
      holders("login-codex", [], repos, {
        codex: { kind: "codex-chatgpt", secret: "login-codex" },
      }),
    ).toEqual(["all repos (codex login)"]);
  });

  it("name the variable or the file of a login", () => {
    const kinds = {
      "claude-token": { agent: "claude", env: "CLAUDE_CODE_OAUTH_TOKEN" },
      "codex-chatgpt": { agent: "codex", file: ".codex/auth.json" },
    };
    expect(givenAs("claude-token", kinds)).toBe("CLAUDE_CODE_OAUTH_TOKEN");
    expect(givenAs("codex-chatgpt", kinds)).toBe("~/.codex/auth.json");
    expect(givenAs("unknown", kinds)).toBe("unknown");
  });

  it("give the login kinds of an agent", () => {
    const kinds = {
      "claude-token": { agent: "claude", env: "CLAUDE_CODE_OAUTH_TOKEN" },
      "anthropic-key": { agent: "claude", env: "ANTHROPIC_API_KEY" },
      "openai-key": { agent: "codex", env: "OPENAI_API_KEY" },
    };
    expect(kindsFor("claude", kinds)).toEqual(["claude-token", "anthropic-key"]);
    expect(kindsFor("codex", kinds)).toEqual(["openai-key"]);
    expect(kindsFor("shell", kinds)).toEqual([]);
  });

  it("write sizes", () => {
    expect(sizeText(14)).toBe("14 bytes");
    expect(sizeText(2048)).toBe("2.0 KiB");
  });
});
