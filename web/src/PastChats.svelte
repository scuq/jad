<script lang="ts">
  import { onMount } from "svelte";
  import { errorText, send } from "./lib/auth";
  import { ago, type ChatPast, kb } from "./lib/chat";

  interface Props {
    /** The id of the repo. */
    repo: string;
    /** Opens a past chat. Returns an error text, or "" when the dialog can close. */
    onresume: (p: ChatPast) => Promise<string>;
    onclose: () => void;
  }
  let { repo, onresume, onclose }: Props = $props();

  let dlg: HTMLDialogElement;
  let list = $state<ChatPast[] | null>(null);
  let error = $state("");
  let busy = $state("");
  const now = Date.now();

  onMount(() => {
    dlg.showModal();
    void load();
  });

  async function load(): Promise<void> {
    try {
      const r = await send(`/api/v1/repos/${repo}/chats`, "GET");
      if (!r.ok) {
        error = await errorText(r);
        list = [];
        return;
      }
      list = ((await r.json()) as ChatPast[] | null) ?? [];
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
      list = [];
    }
  }

  async function pick(p: ChatPast): Promise<void> {
    if (busy) {
      return;
    }
    busy = p.id;
    error = "";
    try {
      error = await onresume(p);
    } finally {
      busy = "";
    }
  }
</script>

<!-- Escape closes the dialog. The modal dialog keeps the focus inside. -->
<dialog bind:this={dlg} onclose={onclose} aria-labelledby="past-title">
  <h2 id="past-title">Resume a past chat</h2>
  {#if list === null}
    <p class="muted">Loading…</p>
  {:else if list.length === 0 && !error}
    <p class="muted">No past chats in this repository.</p>
  {:else}
    <ul>
      {#each list as p (p.id)}
        <li>
          <button class="row" disabled={busy !== ""} onclick={() => pick(p)} title={p.open ? "Show the session that runs this chat" : "Continue this chat in a new chat session"}>
            <span class="title">{p.title}</span>
            <span class="meta muted">
              {#if p.open}<span class="open">open</span>{/if}
              <span title={new Date(p.updated * 1000).toLocaleString()}>{ago(p.updated, now)}</span>
              {#if p.branch}<span>{p.branch}</span>{/if}
              <span>{kb(p.size)}</span>
              {#if busy === p.id}<span>opening…</span>{/if}
            </span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  <div class="buttons">
    <button onclick={() => dlg.close()}>Close</button>
  </div>
</dialog>

<style>
  dialog {
    width: min(560px, 92vw);
    color: var(--fg);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-2) calc(var(--space-2) * 2);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 50%);
  }
  h2 {
    font-size: 15px;
    color: var(--fg-bright);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    max-height: 60vh;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .row {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 2px;
    width: 100%;
    padding: 6px 10px;
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
  }
  .row:hover:not(:disabled),
  .row:focus-visible {
    background: var(--hover);
  }
  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-bright);
  }
  .meta {
    display: flex;
    gap: var(--space-2);
    font-size: 12px;
  }
  .open {
    color: var(--claude);
    border: 1px solid var(--claude);
    border-radius: var(--radius);
    padding: 0 4px;
  }
  .bad {
    color: var(--error);
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    margin: var(--space-2) 0;
  }
  button {
    font: inherit;
    color: var(--fg);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: var(--row);
    padding: 0 var(--space-2);
    cursor: pointer;
  }
</style>
