<script lang="ts">
  import { onMount, tick } from "svelte";
  import { errorText, send } from "./lib/auth";
  import {
    applyLine,
    type ChatCmd,
    type ChatState,
    chatModes,
    LineReader,
    newChat,
    type PermItem,
    parts,
    toolSummary,
  } from "./lib/chat";
  import type { TermSocket } from "./lib/term";

  interface Props {
    sock: TermSocket;
    repo: string;
    session: number;
    active: boolean;
    /** Takes the keyboard when the chat shows. */
    focus?: boolean;
  }
  let { sock, repo, session, active, focus = true }: Props = $props();

  let chat = $state<ChatState>(newChat());
  let exited = $state<number | null>(null);
  let error = $state("");
  let text = $state("");
  let log: HTMLDivElement;
  let input: HTMLTextAreaElement;
  let stick = true; // follow new output while the view is at the bottom

  // Lines come in bursts: apply them in one update per frame.
  let queue: string[] = [];
  let frame = 0;
  function flush(): void {
    frame = 0;
    for (const l of queue) {
      applyLine(chat, l);
    }
    queue = [];
    if (stick) {
      void tick().then(() => log?.scrollTo({ top: log.scrollHeight }));
    }
  }

  onMount(() => {
    const lines = new LineReader();
    const chan = sock.open(repo, session, {
      data: (b) => {
        queue.push(...lines.push(b));
        frame ||= requestAnimationFrame(flush);
      },
      reset: () => {
        // The whole buffer of the daemon follows.
        lines.reset();
        queue = [];
        chat = newChat();
        exited = null;
        error = "";
        stick = true;
      },
      exit: (code) => {
        exited = code;
      },
      error: (t) => {
        error = t;
      },
    });
    return () => {
      cancelAnimationFrame(frame);
      chan.close();
    };
  });

  $effect(() => {
    if (active && focus) {
      requestAnimationFrame(() => input?.focus());
    }
  });

  function onScroll(): void {
    stick = log.scrollHeight - log.scrollTop - log.clientHeight < 40;
  }

  async function cmd(c: ChatCmd): Promise<boolean> {
    error = "";
    const r = await send(`/api/v1/repos/${repo}/sessions/${session}/chat`, "POST", c);
    if (!r.ok) {
      error = await errorText(r);
      return false;
    }
    return true;
  }

  async function submit(): Promise<void> {
    const t = text.trim();
    if (!t) {
      return;
    }
    stick = true;
    if (await cmd({ op: "send", text: t })) {
      text = "";
    }
  }

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      void submit();
    } else if (e.key === "Escape" && chat.busy) {
      e.preventDefault();
      void cmd({ op: "interrupt" });
    }
  }

  async function answer(p: PermItem, allow: boolean): Promise<void> {
    if (await cmd({ op: "perm", request: p.request, allow })) {
      p.answer = allow ? "allow" : "deny";
    }
  }

  function json(v: unknown): string {
    try {
      return JSON.stringify(v, null, 2) ?? "";
    } catch {
      return String(v);
    }
  }

  const modeNames: Record<string, string> = { default: "Ask", acceptEdits: "Accept edits", plan: "Plan" };
</script>

<div class="pane" class:hidden={!active}>
  <div class="log" bind:this={log} onscroll={onScroll} role="log" aria-live="polite">
    {#if chat.items.length === 0}
      <p class="muted empty">Claude chat{chat.model ? ` · ${chat.model}` : ""}. Write a message below.</p>
    {/if}
    {#each chat.items as it, i (i)}
      {#if it.kind === "user"}
        <div class="user">{it.text}</div>
      {:else if it.kind === "text"}
        <div class="text" class:live={it.live}>
          {#each parts(it.text) as p, j (j)}
            {#if p.code}<pre>{p.text}</pre>{:else}<p>{p.text}</p>{/if}
          {/each}
        </div>
      {:else if it.kind === "tool"}
        <details class="tool" class:err={it.error}>
          <summary>
            <span class="tname">{it.name}</span>
            <span class="targ">{toolSummary(it.name, it.input)}</span>
            {#if it.result === null}<span class="muted">running</span>{:else if it.error}<span class="bad">error</span>{/if}
          </summary>
          <pre>{json(it.input)}</pre>
          {#if it.result !== null}<pre class="result">{it.result}</pre>{/if}
        </details>
      {:else if it.kind === "perm"}
        <div class="perm" class:open={it.answer === ""}>
          <div><strong>{it.tool}</strong> asks for permission{it.description ? `: ${it.description}` : ""}</div>
          <pre>{json(it.input)}</pre>
          {#if it.answer === ""}
            <div class="row">
              <button class="allow" onclick={() => answer(it, true)}>Allow</button>
              <button onclick={() => answer(it, false)}>Deny</button>
            </div>
          {:else}
            <div class="muted">{it.answer === "allow" ? "Allowed" : it.answer === "deny" ? "Denied" : "Answered"}</div>
          {/if}
        </div>
      {:else}
        <div class="note" class:bad={it.error}>{it.text}</div>
      {/if}
    {/each}
    {#if chat.busy && !chat.live}<div class="muted working">Claude is working…</div>{/if}
  </div>
  {#if exited !== null}
    <p class="banner">Claude ended with exit code {exited}.</p>
  {/if}
  {#if error}
    <p class="banner bad" role="alert">{error}</p>
  {/if}
  <div class="compose">
    <textarea
      bind:this={input}
      bind:value={text}
      onkeydown={onKey}
      rows="3"
      placeholder="Message Claude. Enter sends, Shift+Enter is a new line, Esc stops."
      aria-label="Message to Claude"
      disabled={exited !== null}
    ></textarea>
    <div class="bar">
      <label class="muted">
        Mode
        <select value={chat.mode} onchange={(e) => void cmd({ op: "mode", mode: e.currentTarget.value })} disabled={exited !== null}>
          {#each chatModes as m (m)}<option value={m}>{modeNames[m]}</option>{/each}
          {#if !(chatModes as readonly string[]).includes(chat.mode)}<option value={chat.mode} disabled>{chat.mode}</option>{/if}
        </select>
      </label>
      <span class="spacer"></span>
      {#if chat.busy}<button onclick={() => cmd({ op: "interrupt" })} disabled={exited !== null}>Stop</button>{/if}
      <button class="send" onclick={submit} disabled={exited !== null || text.trim() === ""}>Send</button>
    </div>
  </div>
</div>

<style>
  .pane {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--terminal-bg);
    color: var(--fg);
  }
  .hidden {
    display: none;
  }
  .log {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: var(--space-2) var(--space-2) var(--space-1);
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .empty {
    margin: auto;
  }
  .user {
    align-self: flex-end;
    max-width: 85%;
    padding: 6px 10px;
    border-radius: var(--radius);
    background: var(--surface);
    border: 1px solid var(--border);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .text p {
    margin: 0 0 6px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .live {
    border-left: 2px solid var(--claude);
    padding-left: 8px;
  }
  pre {
    margin: 4px 0;
    padding: 6px 8px;
    max-height: 320px;
    overflow: auto;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    font: var(--font-size-code) / var(--line-height-code) var(--font-code);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .tool {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 4px 8px;
    background: var(--chrome);
  }
  .tool summary {
    display: flex;
    gap: 8px;
    align-items: baseline;
    cursor: pointer;
    min-width: 0;
  }
  .tname {
    color: var(--claude);
    font-weight: 500;
  }
  .targ {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--font-code);
    color: var(--fg-muted);
  }
  .tool.err {
    border-color: var(--error);
  }
  .result {
    color: var(--fg-muted);
  }
  .perm {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 6px 10px;
    background: var(--chrome);
  }
  .perm.open {
    border-color: var(--attention);
  }
  .row {
    display: flex;
    gap: var(--space-1);
  }
  .allow,
  .send {
    border-color: var(--accent);
    color: var(--fg-bright);
  }
  .note {
    color: var(--fg-muted);
    font-size: 12px;
  }
  .working {
    font-size: 12px;
  }
  .bad {
    color: var(--error);
  }
  .banner {
    margin: 0;
    padding: var(--space-1) var(--space-2);
    background: var(--chrome);
    border-top: 1px solid var(--border);
    color: var(--fg-muted);
  }
  .banner.bad {
    color: var(--error);
  }
  .compose {
    border-top: 1px solid var(--border);
    padding: var(--space-1) var(--space-2);
    background: var(--chrome);
  }
  textarea {
    width: 100%;
    box-sizing: border-box;
    resize: vertical;
    min-height: 3em;
    font: inherit;
    color: var(--fg);
    background: var(--terminal-bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 6px 8px;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin-top: 4px;
  }
  .spacer {
    flex: 1;
  }
</style>
