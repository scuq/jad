<script lang="ts">
  import AddRepo, { type Pick } from "./AddRepo.svelte";
  import { errorText, send } from "./lib/auth";
  import { endText } from "./lib/egress";
  import type { Realtime } from "./lib/realtime";
  import { type FolderGrant, lifetimes, type Repo } from "./lib/types";

  interface Props {
    rt: Realtime;
    repo: Repo;
  }
  let { rt, repo }: Props = $props();

  let grants = $state<FolderGrant[]>([]);
  let now = $state(Date.now());
  let notice = $state("");
  let error = $state("");
  let life = $state("1h");
  let write = $state(false);
  let picking = $state(false);
  let extendLife = $state<Record<string, string>>({});

  $effect(() => {
    const id = repo.id;
    grants = [];
    return rt.subscribe(`folders/${id}`, (d) => {
      grants = (d as FolderGrant[]) ?? [];
    });
  });

  $effect(() => {
    const t = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(t);
  });

  let pick: Pick = $derived({
    title: `Give ${repo.name} a folder`,
    verb: write ? "Give writable" : "Give read-only",
    onpick: async (path: string) => {
      const r = await send(`/api/v1/repos/${repo.id}/folders`, "POST", { path, write, for: life });
      if (!r.ok) {
        return await errorText(r);
      }
      const g = (await r.json()) as FolderGrant;
      notice = `${repo.name} sees ${g.path} at /folders/${g.name}.`;
      error = "";
      return null;
    },
  });

  async function call(what: string, url: string, method: string, body?: unknown): Promise<boolean> {
    notice = "";
    error = "";
    const r = await send(url, method, body);
    if (!r.ok) {
      error = `${what}: ${await errorText(r)}`;
    }
    return r.ok;
  }

  async function extend(g: FolderGrant): Promise<void> {
    const l = extendLife[g.id] ?? "1h";
    if (await call(`Extend ${g.name}`, `/api/v1/repos/${repo.id}/folders/${g.id}/extend`, "POST", { for: l })) {
      notice = `/folders/${g.name} now has ${l} from now.`;
    }
  }

  async function revoke(g: FolderGrant): Promise<void> {
    if (await call(`Revoke ${g.name}`, `/api/v1/repos/${repo.id}/folders/${g.id}`, "DELETE")) {
      notice = `Revoked ${g.path}. /folders/${g.name} is gone in ${repo.name}.`;
    }
  }
</script>

<div class="sec">
  <p class="muted">
    A folder grant shows a host folder in the container at <code>/folders/NAME</code>, also in a container that runs. A
    process with an open file in the folder keeps it after the end of the grant. A folder of another repo is read-only
    and has an end.
  </p>
  <section>
    <h3>Folders of {repo.name}</h3>
    <table>
      <thead>
        <tr><th>In the container</th><th>Host folder</th><th>Access</th><th>End</th><th></th></tr>
      </thead>
      <tbody>
        {#each grants as g (g.id)}
          <tr>
            <td><code>/folders/{g.name}</code></td>
            <td><code>{g.path}</code>{#if g.shared}<span class="tag" title="A registered repo: read-only, with an end">repo</span>{/if}</td>
            <td class:warn={g.write}>{g.write ? "read and write" : "read-only"}</td>
            <td class:warn={!g.until && !g.until_stop}>{endText(g, now)}</td>
            <td class="actions">
              <select bind:value={extendLife[g.id]} aria-label="New lifetime">
                {#each lifetimes.filter((l) => !g.shared || l !== "permanent") as l (l)}<option value={l} selected={l === "1h"}>{l}</option>{/each}
              </select>
              <button onclick={() => extend(g)}>Extend</button>
              <button onclick={() => revoke(g)}>Revoke</button>
            </td>
          </tr>
        {:else}
          <tr><td colspan="5" class="muted">No folder grant.</td></tr>
        {/each}
      </tbody>
    </table>
    <div class="row">
      <label><input type="checkbox" bind:checked={write} /> Writable</label>
      <select bind:value={life} aria-label="Lifetime">
        {#each lifetimes as l (l)}<option value={l}>{l}</option>{/each}
      </select>
      <button onclick={() => (picking = true)}>Choose a folder…</button>
    </div>
    {#if write}<p class="warn">A writable folder lets the agent change and delete its files.</p>{/if}
    {#if notice}<p class="ok" role="status">{notice}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
</div>

{#if picking}
  <AddRepo {pick} onclose={() => (picking = false)} />
{/if}

<style>
  .sec {
    height: 100%;
    overflow-y: auto;
    padding: var(--space-2);
  }
  h3 {
    margin: var(--space-1) 0;
    font-size: 13px;
    color: var(--fg-bright);
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  th,
  td {
    text-align: left;
    padding: 2px var(--space-2);
    border-bottom: 1px solid var(--border);
    height: var(--row);
  }
  th {
    color: var(--fg-muted);
    font-weight: 500;
  }
  .actions,
  .row {
    display: flex;
    gap: var(--space-1);
    align-items: center;
  }
  .row {
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
  code {
    font-family: var(--font-code);
  }
  p {
    margin: var(--space-1) 0;
  }
  .muted {
    color: var(--fg-muted);
  }
  .ok {
    color: var(--success);
  }
  .tag {
    margin-left: 6px;
    padding: 0 5px;
    border: 1px solid var(--border);
    border-radius: 4px;
    color: var(--fg-muted);
    font-size: 11px;
  }
  .warn {
    color: var(--attention);
  }
  .error {
    color: var(--error);
  }
</style>
