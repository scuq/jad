<script lang="ts">
  import { onMount } from "svelte";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import X from "@lucide/svelte/icons/x";
  import Confirm from "./Confirm.svelte";
  import { type ChatCmd, type McpAdd, type McpServer, pairs } from "./lib/chat";

  interface Props {
    servers: McpServer[] | null;
    /** The OAuth sign-in that waits for the redirect URL. */
    auth: { server: string; url: string } | null;
    /** Sends a command to the chat. Returns false when it failed; the chat shows the error. */
    cmd: (c: ChatCmd) => Promise<boolean>;
    /** The repo runs a jad-guest of an older build, which refuses the MCP ops. */
    guestOld?: boolean;
    onclose: () => void;
  }
  let { servers, auth, cmd, guestOld = false, onclose }: Props = $props();
  let dlg: HTMLDialogElement;

  /** The labels of the states, as the list shows them. */
  const states: Record<string, string> = {
    connected: "Connected",
    pending: "Starting",
    failed: "Failed",
    "needs-auth": "Sign-in necessary",
    disabled: "Off",
    "needs-approval": "Approval necessary",
  };
  const level = (s: string): string =>
    s === "connected" ? "ok" : s === "failed" ? "bad" : s === "needs-auth" || s === "needs-approval" ? "warn" : "idle";

  let busy = $state("");
  let callback = $state("");
  let removing = $state<McpServer | null>(null);
  let adding = $state(false);
  let add = $state({ name: "", scope: "local", transport: "stdio", command: "", args: "", env: "", url: "", headers: "" });
  let problem = $state("");

  async function run(key: string, c: ChatCmd): Promise<boolean> {
    busy = key;
    try {
      return await cmd(c);
    } finally {
      busy = "";
    }
  }

  async function sendCallback(): Promise<void> {
    if (auth && callback.trim() && (await run(`cb-${auth.server}`, { op: "mcp_callback", server: auth.server, url: callback.trim() }))) {
      callback = "";
    }
  }

  async function submitAdd(): Promise<void> {
    problem = "";
    const m: McpAdd = { name: add.name.trim(), scope: add.scope as McpAdd["scope"], transport: add.transport as McpAdd["transport"] };
    if (m.transport === "stdio") {
      m.command = add.command.trim();
      m.args = add.args.split("\n").map((a) => a.trim()).filter((a) => a !== "");
      const env = pairs(add.env, "=");
      if (typeof env === "string") {
        problem = `Environment: ${env}`;
        return;
      }
      m.env = env;
    } else {
      m.url = add.url.trim();
      const h = pairs(add.headers, ":");
      if (typeof h === "string") {
        problem = `Headers: ${h}`;
        return;
      }
      m.headers = h;
    }
    if (await run("add", { op: "mcp_add", mcp: m })) {
      adding = false;
      add = { name: "", scope: "local", transport: "stdio", command: "", args: "", env: "", url: "", headers: "" };
    }
  }

  onMount(() => {
    dlg.showModal();
    if (guestOld) return;
    void cmd({ op: "mcp_status" });
    // A server that starts has no event of its own: ask again while one starts.
    const t = setInterval(() => {
      if (servers === null || servers.some((s) => s.status === "pending")) {
        void cmd({ op: "mcp_status" });
      }
    }, 3000);
    return () => clearInterval(t);
  });
</script>

<dialog bind:this={dlg} onclose={onclose} aria-label="MCP servers">
  <header>
    <h2>MCP servers</h2>
    <button class="icon" title="Ask Claude Code for the list again" disabled={guestOld} onclick={() => run("status", { op: "mcp_status" })}><RefreshCw size={14} /></button>
    <button class="icon" title="Close" onclick={() => dlg.close()}><X size={14} /></button>
  </header>
  {#if guestOld}
    <p class="err" role="alert">An older build of jad started the guest of this repo. That guest cannot manage MCP servers. Stop and start the repo, then open a new chat.</p>
  {:else if servers === null}
    <p class="meta">Claude Code is starting.</p>
  {:else if servers.length === 0}
    <p class="meta">This chat has no MCP server.</p>
  {/if}
  <ul>
    {#each servers ?? [] as s (s.name)}
      {@const lv = level(s.status)}
      <li>
        <div class="line">
          <span class="dot {lv}" aria-hidden="true"></span>
          <strong class="name">{s.name}</strong>
          <span class="state {lv}">{states[s.status] ?? s.status}</span>
          <span class="meta">{s.scope}{s.transport ? ` · ${s.transport}` : ""}{s.status === "connected" ? ` · ${s.tools} tools` : ""}</span>
        </div>
        {#if s.target}<code class="target" title={s.target}>{s.target}</code>{/if}
        {#if s.error}<div class="err">{s.error}</div>{/if}
        {#if s.status === "needs-approval"}
          <p class="note">This server comes from .mcp.json of the repo. Claude Code runs the command above in the chat. Approve it only if you trust it.</p>
        {/if}
        {#if auth?.server === s.name}
          <div class="auth">
            <p>
              1. <a href={auth.url} target="_blank" rel="noopener noreferrer">Open the sign-in page</a> and sign in.<br />
              2. The browser then shows an error page on localhost. Copy its address and paste it here.
            </p>
            <div class="row">
              <input type="text" placeholder="http://localhost:PORT/callback?code=…" bind:value={callback} />
              <button disabled={busy !== "" || !callback.trim()} onclick={sendCallback}>Send</button>
            </div>
          </div>
        {/if}
        <div class="actions">
          {#if s.status === "needs-approval"}
            <button class="go" disabled={busy !== ""} onclick={() => run(`ap-${s.name}`, { op: "mcp_approve", server: s.name })}>Approve and start</button>
          {:else}
            {#if s.status === "needs-auth"}
              <button class="go" disabled={busy !== ""} onclick={() => run(`au-${s.name}`, { op: "mcp_auth", server: s.name })}>Sign in</button>
            {/if}
            {#if s.status === "disabled"}
              <button disabled={busy !== ""} onclick={() => run(`on-${s.name}`, { op: "mcp_toggle", server: s.name, on: true })}>Turn on</button>
            {:else}
              <button disabled={busy !== ""} onclick={() => run(`off-${s.name}`, { op: "mcp_toggle", server: s.name, on: false })}>Turn off</button>
              <button disabled={busy !== ""} onclick={() => run(`re-${s.name}`, { op: "mcp_reconnect", server: s.name })}>Reconnect</button>
            {/if}
          {/if}
          {#if ["local", "user", "project"].includes(s.scope)}
            <button disabled={busy !== ""} onclick={() => (removing = s)}>Remove</button>
          {/if}
        </div>
      </li>
    {/each}
  </ul>
  {#if adding}
    <form class="add" onsubmit={(e) => { e.preventDefault(); void submitAdd(); }}>
      <h3>Add a server</h3>
      <label>Name <input type="text" required bind:value={add.name} placeholder="filesystem" /></label>
      <label>
        Scope
        <select bind:value={add.scope}>
          <option value="local">Local: this repo, only you</option>
          <option value="project">Project: .mcp.json of the repo</option>
          <option value="user">User: all repos</option>
        </select>
      </label>
      <label>
        Transport
        <select bind:value={add.transport}>
          <option value="stdio">stdio: a command</option>
          <option value="http">http</option>
          <option value="sse">sse</option>
        </select>
      </label>
      {#if add.transport === "stdio"}
        <label>Command <input type="text" required bind:value={add.command} placeholder="npx" /></label>
        <label>Arguments, one for each line <textarea rows="3" bind:value={add.args} placeholder={"-y\n@modelcontextprotocol/server-filesystem\n."}></textarea></label>
        <label>Environment, KEY=value for each line <textarea rows="2" bind:value={add.env}></textarea></label>
      {:else}
        <label>URL <input type="url" required bind:value={add.url} placeholder="https://mcp.example/mcp" /></label>
        <label>Headers, Name: value for each line <textarea rows="2" bind:value={add.headers}></textarea></label>
      {/if}
      {#if problem}<p class="err" role="alert">{problem}</p>{/if}
      <div class="row end">
        <button type="button" onclick={() => (adding = false)}>Cancel</button>
        <button class="go" type="submit" disabled={busy !== ""}>Add</button>
      </div>
    </form>
  {:else}
    <div class="row end"><button disabled={guestOld} onclick={() => (adding = true)}>Add a server</button></div>
  {/if}
</dialog>

{#if removing}
  {@const r = removing}
  <Confirm
    title="Remove {r.name}?"
    text="Claude Code removes the server from the {r.scope} configuration."
    action="Remove"
    oncancel={() => (removing = null)}
    onconfirm={() => {
      removing = null;
      void run(`rm-${r.name}`, { op: "mcp_remove", server: r.name });
    }}
  />
{/if}

<style>
  dialog {
    width: min(620px, 92vw);
    max-height: 85vh;
    color: var(--fg);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-2) calc(var(--space-2) * 2);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 50%);
  }
  header {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  h2 {
    font-size: 15px;
    color: var(--fg-bright);
    margin-right: auto;
  }
  h3 {
    font-size: 13px;
    color: var(--fg-bright);
    margin: 0 0 8px;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    padding: 8px 0;
    border-bottom: 1px solid var(--border);
  }
  .line {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--fg-muted);
    flex: none;
  }
  .dot.ok {
    background: var(--success);
  }
  .dot.warn {
    background: var(--attention);
  }
  .dot.bad {
    background: var(--error);
  }
  .state.warn {
    color: var(--attention);
  }
  .state.bad {
    color: var(--error);
  }
  .meta {
    color: var(--fg-muted);
  }
  .target {
    display: block;
    margin: 4px 0 0 16px;
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 12px;
  }
  .err {
    margin: 4px 0 0 16px;
    color: var(--error);
  }
  .note,
  .auth {
    margin: 6px 0 0 16px;
    color: var(--fg);
  }
  .auth a {
    color: var(--claude);
  }
  .actions {
    display: flex;
    gap: 6px;
    margin: 6px 0 0 16px;
  }
  .row {
    display: flex;
    gap: 6px;
    margin-top: 6px;
  }
  .row.end {
    justify-content: flex-end;
    margin: var(--space-2) 0;
  }
  .add {
    margin-top: var(--space-2);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 3px;
    color: var(--fg-muted);
  }
  input,
  select,
  textarea {
    font: inherit;
    color: var(--fg);
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 3px 6px;
  }
  .auth input {
    flex: 1;
  }
  button {
    font: inherit;
    color: var(--fg);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: 26px;
    padding: 0 10px;
    cursor: pointer;
  }
  button.icon {
    display: inline-flex;
    align-items: center;
    padding: 0 6px;
  }
  button.go {
    border-color: var(--attention);
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
