<script lang="ts">
  import { errorText } from "./lib/auth";
  import type { Repo } from "./lib/types";

  interface Match {
    path: string;
    line: number;
    col: number;
    text: string;
  }

  interface Props {
    repo: Repo;
    onpick: (m: Match) => void;
    onclose: () => void;
  }
  let { repo, onpick, onclose }: Props = $props();

  let query = $state("");
  let regex = $state(false);
  let matchCase = $state(false);
  let matches = $state<Match[]>([]);
  let truncated = $state(false);
  let status = $state("");
  let dlg: HTMLDialogElement;
  let input: HTMLInputElement;

  $effect(() => {
    dlg.showModal();
    input.focus();
  });

  async function search(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (query.trim() === "") {
      return;
    }
    status = "Searching…";
    const p = new URLSearchParams({ q: query, regex: regex ? "1" : "", case: matchCase ? "1" : "" });
    const r = await fetch(`/api/v1/repos/${repo.id}/search?${p}`);
    if (!r.ok) {
      status = await errorText(r);
      matches = [];
      return;
    }
    const res = (await r.json()) as { matches: Match[]; truncated?: boolean };
    matches = res.matches;
    truncated = res.truncated ?? false;
    status = `${matches.length}${truncated ? "+" : ""} match${matches.length === 1 ? "" : "es"}`;
  }
</script>

<dialog bind:this={dlg} onclose={onclose} aria-label="Search in {repo.name}">
  <form onsubmit={search}>
    <input bind:this={input} bind:value={query} placeholder="Search in {repo.name}" aria-label="Search text" spellcheck="false" />
    <label><input type="checkbox" bind:checked={matchCase} /> case</label>
    <label><input type="checkbox" bind:checked={regex} /> regex</label>
    <button type="submit">Search</button>
  </form>
  <p class="muted status">{status}{#if truncated} (the first 1000; make the search narrower){/if}</p>
  <ul>
    {#each matches as m, i (i)}
      <li>
        <button onclick={() => onpick(m)} title="{m.path}:{m.line}">
          <span class="path">{m.path}:{m.line}</span>
          <code>{m.text}</code>
        </button>
      </li>
    {/each}
  </ul>
</dialog>

<style>
  dialog {
    width: min(900px, 92vw);
    margin-top: 8vh;
    padding: 0;
    background: var(--chrome);
    color: var(--fg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 40%);
  }
  form {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    padding: var(--space-2);
    border-bottom: 1px solid var(--border);
  }
  form > input {
    flex: 1;
  }
  .status {
    margin: 0;
    padding: var(--space-1) var(--space-2);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0 0 var(--space-1);
    max-height: 60vh;
    overflow-y: auto;
  }
  li button {
    display: flex;
    gap: var(--space-2);
    width: 100%;
    padding: 2px var(--space-2);
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
    white-space: nowrap;
  }
  li button:hover {
    background: var(--selection);
  }
  .path {
    color: var(--fg-muted);
  }
  code {
    font-family: var(--font-code);
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .muted {
    color: var(--fg-muted);
  }
</style>
