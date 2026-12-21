<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { shareLifetimes, sharePlan } from "./lib/share";
  import type { FolderGrant, Repo } from "./lib/types";

  interface Props {
    repo: Repo;
    repos: Repo[];
    onclose: () => void;
  }
  let { repo, repos, onclose }: Props = $props();
  let dlg: HTMLDialogElement;

  // A host repo reaches all folders of the host already, so it gets no grant.
  let others = $derived(repos.filter((r) => r.id !== repo.id && !r.host));
  let picked = $state<Record<string, boolean>>({});
  let life = $state<(typeof shareLifetimes)[number]>("1h");
  let both = $state(false);
  let busy = $state(false);
  let results = $state<{ ok: boolean; text: string }[]>([]);

  let targets = $derived(others.filter((r) => picked[r.id]));
  let plan = $derived(sharePlan(repo, targets, both && !repo.host));

  $effect(() => {
    dlg.showModal();
  });

  async function share(): Promise<void> {
    busy = true;
    const out: { ok: boolean; text: string }[] = [];
    for (const p of plan) {
      const r = await send(`/api/v1/repos/${p.to.id}/folders`, "POST", { path: p.from.path, write: false, for: life });
      if (r.ok) {
        const g = (await r.json()) as FolderGrant;
        out.push({ ok: true, text: `${p.to.name} reads ${p.from.name} at /folders/${g.name}.` });
      } else {
        out.push({ ok: false, text: `${p.to.name} does not get ${p.from.name}: ${await errorText(r)}` });
      }
    }
    results = out;
    busy = false;
  }
</script>

<!-- Escape closes the dialog. Cancel has the focus first. -->
<dialog bind:this={dlg} onclose={onclose} aria-labelledby="share-title">
  <h2 id="share-title">Share the code of {repo.name}</h2>
  <p class="muted">
    A container that you select reads <code>{repo.path}</code> at <code>/folders/NAME</code>, read-only, until the end.
    It reads each file of the repo, also <code>.git</code> and files with secrets.
  </p>
  {#if others.length === 0}
    <p class="muted">No other repo with a container is registered.</p>
  {:else}
    <fieldset disabled={busy}>
      <legend>Containers that read {repo.name}</legend>
      {#each others as r (r.id)}
        <label><input type="checkbox" bind:checked={picked[r.id]} /> {r.name} <span class="muted">{r.path}</span></label>
      {/each}
    </fieldset>
    <div class="row">
      <label>
        End
        <select bind:value={life} disabled={busy}>
          {#each shareLifetimes as l (l)}<option value={l}>{l === "stop" ? "container stops" : l}</option>{/each}
        </select>
      </label>
      {#if !repo.host}
        <label><input type="checkbox" bind:checked={both} disabled={busy} /> {repo.name} also reads the selected repos</label>
      {/if}
    </div>
  {/if}
  <p id="share-summary" class="summary">
    {#if plan.length === 0}
      Select a container.
    {:else}
      {plan.length} read-only {plan.length === 1 ? "grant" : "grants"}, end: {life === "stop" ? "the stop of the container" : `${life} from now`}.
      {#each plan as p (p.to.id + p.from.id)}<br />{p.to.name} reads {p.from.name}{/each}
    {/if}
  </p>
  {#each results as r, i (i)}
    <p class={r.ok ? "ok" : "error"} role={r.ok ? "status" : "alert"}>{r.ok ? "Shared" : "Failed"}: {r.text}</p>
  {/each}
  <div class="buttons">
    <button onclick={() => dlg.close()}>{results.length > 0 ? "Close" : "Cancel"}</button>
    <button class="primary" disabled={busy || plan.length === 0} aria-describedby="share-summary" onclick={share}>
      {busy ? "Sharing" : "Share"}
    </button>
  </div>
</dialog>

<style>
  dialog {
    width: min(520px, calc(100vw - 32px));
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
  fieldset {
    display: flex;
    flex-direction: column;
    gap: 4px;
    max-height: 220px;
    overflow-y: auto;
    margin: 0 0 var(--space-2);
    padding: var(--space-1) var(--space-2);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  legend {
    padding: 0 4px;
    font-size: 12px;
    color: var(--fg-muted);
  }
  label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .summary {
    padding: var(--space-1) var(--space-2);
    background: var(--bg);
    border-radius: var(--radius);
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin: var(--space-2) 0;
  }
  button,
  select {
    font: inherit;
    color: var(--fg);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: var(--row);
    padding: 0 var(--space-2);
  }
  button {
    cursor: pointer;
  }
  button:disabled {
    cursor: default;
    color: var(--fg-muted);
  }
  .primary {
    border-color: var(--accent);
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
  code {
    font-family: var(--font-code);
  }
</style>
