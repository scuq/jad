<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { crumbs, short } from "./lib/paths";

  interface Entry {
    name: string;
    path: string;
    git: boolean;
    hidden: boolean;
    repo?: string;
  }
  interface Listing {
    path: string;
    home: string;
    parent?: string;
    git: boolean;
    repo?: string;
    dirs: Entry[];
    truncated: boolean;
  }
  /** A choice of a folder for another purpose than a new repo. */
  export interface Pick {
    title: string;
    verb: string;
    /** Returns an error text, or null when the dialog can close. */
    onpick: (path: string) => Promise<string | null>;
  }
  interface Props {
    onadded?: (id: string) => void;
    onclose: () => void;
    pick?: Pick;
  }
  let { onadded, onclose, pick }: Props = $props();

  let dlg: HTMLDialogElement;
  let list = $state<Listing | null>(null);
  let error = $state("");
  let busy = $state(false);
  let showHidden = $state(false);

  let dirs = $derived((list?.dirs ?? []).filter((d) => showHidden || !d.hidden));

  async function load(path: string): Promise<void> {
    error = "";
    const r = await fetch(`/api/v1/fs?path=${encodeURIComponent(path)}`);
    if (!r.ok) {
      error = await errorText(r);
      return;
    }
    list = (await r.json()) as Listing;
  }

  async function add(path: string): Promise<void> {
    busy = true;
    error = "";
    if (pick) {
      const e = await pick.onpick(path);
      busy = false;
      if (e) {
        error = e;
      } else {
        dlg.close();
      }
      return;
    }
    const r = await send("/api/v1/repos", "POST", { path });
    busy = false;
    if (!r.ok) {
      error = await errorText(r);
      return;
    }
    onadded?.(((await r.json()) as { id: string }).id);
  }

  $effect(() => {
    dlg.showModal();
    void load("");
  });
</script>

<dialog bind:this={dlg} onclose={onclose} aria-label={pick?.title ?? "Add a repo"}>
  <h2>{pick?.title ?? "Add a repo"}</h2>
  {#if list}
    <nav class="crumbs" aria-label="Path">
      {#each crumbs(list.home, list.path) as c, i (c.path)}
        {#if i > 0}<span class="muted">/</span>{/if}
        <button class="link" onclick={() => load(c.path)}>{c.label}</button>
      {/each}
    </nav>
    <ul>
      {#if list.parent}
        <li><button class="row" onclick={() => list?.parent && load(list.parent)}>..</button></li>
      {/if}
      {#each dirs as d (d.path)}
        <li>
          <button class="row" onclick={() => load(d.path)}>
            <span class:muted={d.hidden}>{d.name}</span>
            {#if d.repo}<span class="tag ok">added</span>{:else if d.git}<span class="tag">git</span>{/if}
          </button>
        </li>
      {:else}
        <li class="muted pad">No subdirectory.</li>
      {/each}
    </ul>
    {#if list.truncated}<p class="muted">The directory has more than 2000 subdirectories. The list shows the first 2000.</p>{/if}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <div class="buttons">
    <label class="muted"><input type="checkbox" bind:checked={showHidden} /> Show hidden</label>
    <span class="spacer"></span>
    <button onclick={() => dlg.close()}>Cancel</button>
    <button
      class="primary"
      disabled={busy || !list || list.path === list.home || (!pick && !!list.repo)}
      onclick={() => list && add(list.path)}
    >
      {#if pick}{pick.verb} {list ? short(list.home, list.path) : ""}{:else if list?.repo}Added already{:else}Add {list ? short(list.home, list.path) : ""}{/if}
    </button>
  </div>
</dialog>

<style>
  dialog {
    width: min(640px, 90vw);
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
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    font-family: var(--font-code);
  }
  ul {
    list-style: none;
    margin: var(--space-2) 0;
    padding: 0;
    height: 50vh;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
  }
  .row {
    display: flex;
    justify-content: space-between;
    width: 100%;
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
    font-family: var(--font-code);
  }
  .row:hover {
    background: var(--active-line);
  }
  .tag {
    font-family: var(--font-ui);
    font-size: 12px;
    color: var(--sage);
  }
  .link {
    border: 0;
    background: none;
    padding: 0;
    min-height: 0;
    color: var(--fg-bright);
    font: inherit;
  }
  .buttons {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-2) 0;
  }
  .spacer {
    flex: 1;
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
  button:disabled {
    color: var(--fg-muted);
    cursor: default;
  }
  .primary:not(:disabled) {
    border-color: var(--success);
  }
  .pad {
    padding: var(--space-2);
  }
  .muted {
    color: var(--fg-muted);
  }
  .ok {
    color: var(--success);
  }
  .error {
    color: var(--error);
  }
</style>
