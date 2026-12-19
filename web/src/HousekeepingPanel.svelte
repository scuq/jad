<script lang="ts">
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import CircleMinus from "@lucide/svelte/icons/circle-minus";
  import Confirm from "./Confirm.svelte";
  import { errorText, send } from "./lib/auth";
  import {
    ageText,
    bytesText,
    defaultPick,
    groups,
    type JanitorItem,
    type JanitorReport,
    type JanitorResult,
    picked,
  } from "./lib/janitor";

  let report = $state<JanitorReport | null>(null);
  let loading = $state(false);
  let cleaning = $state(false);
  let error = $state("");
  let results = $state<JanitorResult[] | null>(null);
  let sel = $state(new Set<string>());
  let days = $state(30);
  let confirming = $state(false);
  let now = $state(Date.now());

  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 5000);
    return () => clearInterval(t);
  });

  async function scan(fresh: boolean): Promise<void> {
    loading = true;
    error = "";
    try {
      const r = await fetch(`/api/v1/janitor?days=${days}${fresh ? "&fresh=1" : ""}`);
      if (!r.ok) {
        error = `Scan: ${await errorText(r)}`;
        return;
      }
      take((await r.json()) as JanitorReport);
    } catch (e) {
      error = `Scan: ${String(e)}`;
    } finally {
      loading = false;
    }
  }

  function take(rep: JanitorReport): void {
    report = rep;
    sel = defaultPick(rep.items);
  }

  $effect(() => {
    void scan(false);
  });

  function toggle(it: JanitorItem): void {
    const next = new Set(sel);
    if (next.has(it.id)) next.delete(it.id);
    else next.add(it.id);
    sel = next;
  }

  let grouped = $derived(report ? groups(report.items) : []);
  let pick = $derived(report ? picked(report.items, sel) : { items: [], bytes: 0, unsafe: 0 });
  let unknown = $derived(report?.processes.filter((p) => p.role === "unknown") ?? []);
  let shown = $derived(report?.processes.filter((p) => p.role !== "client" && p.role !== "daemon") ?? []);

  async function clean(): Promise<void> {
    confirming = false;
    cleaning = true;
    error = "";
    results = null;
    try {
      const r = await send("/api/v1/janitor/clean", "POST", { ids: pick.items.map((it) => it.id), days });
      if (!r.ok) {
        error = `Remove: ${await errorText(r)}`;
        return;
      }
      const out = (await r.json()) as { results: JanitorResult[]; report: JanitorReport };
      results = out.results;
      take(out.report);
    } catch (e) {
      error = `Remove: ${String(e)}`;
    } finally {
      cleaning = false;
    }
  }

  let failed = $derived(results?.filter((r) => r.error) ?? []);
  let freed = $derived(results?.reduce((n, r) => n + (r.error ? 0 : r.bytes), 0) ?? 0);

  function repoText(it: { repo?: string; repo_name?: string }): string {
    return it.repo_name || it.repo || "";
  }
</script>

<div class="sec">
  <div class="head">
    <h3>Housekeeping</h3>
    <span class="spacer"></span>
    {#if report}
      <span class="muted">Scanned {ageText(report.scanned, now)} ({new Date(report.scanned).toLocaleTimeString([], { timeZoneName: "short" })})</span>
    {/if}
    <label class="muted">
      Claude data older than
      <select bind:value={days} aria-label="Days" onchange={() => void scan(true)}>
        {#each [7, 14, 30, 60, 90] as d (d)}<option value={d}>{d} days</option>{/each}
      </select>
    </label>
    <button onclick={() => void scan(true)} disabled={loading || cleaning}>Scan</button>
  </div>
  {#if loading}<p class="muted" role="status">Scanning. {report ? "The rows show the last scan." : ""}</p>{/if}
  {#if error}
    <p class="error" role="alert"><CircleAlert size={14} aria-hidden="true" /> {error} <button onclick={() => void scan(true)}>Retry</button></p>
  {/if}

  {#if report}
    <section>
      <h3>Running</h3>
      {#if unknown.length > 0}
        <p class="warn" role="status">
          <CircleAlert size={14} aria-hidden="true" />
          {unknown.length} {unknown.length === 1 ? "process of jad is" : "processes of jad are"} not of this daemon: a second daemon, or a guest that
          an older daemon started. Stop it by hand if you do not need it.
        </p>
      {/if}
      <table>
        <thead><tr><th>Piece</th><th>State</th><th>Detail</th></tr></thead>
        <tbody>
          <tr>
            <td>Daemon, pid {report.daemon.pid}</td>
            <td><CircleCheck size={13} aria-hidden="true" /> running</td>
            <td>jad {report.daemon.version}, guest {report.daemon.guest}, since {new Date(report.daemon.started).toLocaleString([], { timeZoneName: "short" })}</td>
          </tr>
          <tr>
            <td>Egress proxy</td>
            <td><CircleCheck size={13} aria-hidden="true" /> in the daemon</td>
            <td>{report.proxy.repos} repos connected, {report.proxy.rules} rules, {report.proxy.requests} requests wait</td>
          </tr>
          {#each report.containers as c (c.name)}
            <tr>
              <td>Container <code>{c.name}</code></td>
              <td class:warn={!c.known || c.guest_old}>
                {#if c.state === "running"}<CircleCheck size={13} aria-hidden="true" />{:else}<CircleMinus size={13} aria-hidden="true" />{/if}
                {c.state}
              </td>
              <td class:warn={!c.known || c.guest_old}>
                {#if c.legacy}a container of aditor{:else if !c.known}unknown repo {c.repo}{:else}{c.repo_name}{c.guest_old ? ", older guest: restart the repo" : ""}{/if}
              </td>
            </tr>
          {/each}
          {#each shown as p (p.pid)}
            <tr>
              <td>Process, pid {p.pid}</td>
              <td class:warn={p.role === "unknown"}>
                {#if p.role === "unknown"}<CircleAlert size={13} aria-hidden="true" /> UNKNOWN{:else}<CircleCheck size={13} aria-hidden="true" /> {p.role === "guest" ? "guest" : "part of a guest"}{/if}
              </td>
              <td><code>{p.args}</code>{p.repo ? ` (${p.repo})` : ""}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>

    <section>
      <h3>Space</h3>
      <p class="muted">
        Safe items are selected. A home volume or a build output goes only if you select it. Items of a repo whose container
        runs stay: stop the repo first. jad never removes data of a host repo.
      </p>
      {#each grouped as g (g.kind)}
        <h4>{g.title}, {bytesText(g.bytes)}</h4>
        <table>
          <thead><tr><th class="cb"><span class="sr">Select</span></th><th>Item</th><th>Repo</th><th class="num">Size</th><th>Safe</th><th>Status</th></tr></thead>
          <tbody>
            {#each g.items as it (it.id)}
              <tr>
                <td class="cb">
                  <input type="checkbox" checked={sel.has(it.id) && !it.skip} disabled={!!it.skip || cleaning} onchange={() => toggle(it)} aria-label="Select {it.label}" />
                </td>
                <td>{it.label}{#if it.note}<br /><span class="muted">{it.note}</span>{/if}</td>
                <td>{repoText(it)}</td>
                <td class="num">{it.partial ? "more than " : ""}{bytesText(it.bytes)}</td>
                <td class:warn={!it.safe}>{#if it.safe}<CircleCheck size={13} aria-hidden="true" /> safe{:else}<CircleAlert size={13} aria-hidden="true" /> not safe{/if}</td>
                <td class="muted">{it.skip ? `stays: ${it.skip}` : "can go"}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else}
        <p class="muted">Nothing to remove.</p>
      {/each}
      <div class="row">
        <span id="janitor-effect" class:warn={pick.unsafe > 0}>
          {pick.items.length} items, {bytesText(pick.bytes)}{pick.unsafe > 0 ? `; ${pick.unsafe} not safe` : ""}. A safe clean of all items frees {bytesText(report.reclaim)}.
        </span>
        <span class="spacer"></span>
        <button class="danger" disabled={pick.items.length === 0 || cleaning || loading} aria-describedby="janitor-effect" onclick={() => (confirming = true)}>
          {cleaning ? "Removing…" : "Remove"}
        </button>
      </div>
      {#if results}
        <p class="ok" role="status">Removed {results.length - failed.length} items, {bytesText(freed)}.</p>
        {#each failed as f (f.id)}
          <p class="error" role="alert"><CircleAlert size={14} aria-hidden="true" /> {f.label}: {f.error}</p>
        {/each}
      {/if}
    </section>
  {/if}
</div>

{#if confirming}
  <Confirm
    title="Remove {pick.items.length} items, {bytesText(pick.bytes)}?"
    text={pick.unsafe > 0
      ? `${pick.unsafe} of them are not safe: a home volume loses the logins, settings and history of its repo, and a build output must build again. There is no undo.`
      : "The caches and leftovers go. A tool fills its cache again at its next run. There is no undo."}
    action="Remove"
    onconfirm={() => void clean()}
    oncancel={() => (confirming = false)}
  >
    <ul class="list">
      {#each pick.items as it (it.id)}<li>{it.label}{repoText(it) ? ` (${repoText(it)})` : ""}, {bytesText(it.bytes)}</li>{/each}
    </ul>
  </Confirm>
{/if}

<style>
  .sec {
    height: 100%;
    overflow-y: auto;
    padding: var(--space-2);
  }
  .head,
  .row {
    display: flex;
    gap: var(--space-2);
    align-items: center;
  }
  .row {
    margin-top: var(--space-2);
  }
  .spacer {
    flex: 1;
  }
  h3 {
    margin: var(--space-1) 0;
    font-size: 13px;
    color: var(--fg-bright);
  }
  h4 {
    margin: var(--space-2) 0 var(--space-1);
    font-size: 12px;
    font-weight: 500;
    color: var(--fg-bright);
  }
  section {
    margin-top: var(--space-2);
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
    vertical-align: middle;
  }
  th {
    color: var(--fg-muted);
    font-weight: 500;
  }
  .num {
    text-align: right;
    white-space: nowrap;
  }
  .cb {
    width: 24px;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .list {
    max-height: 200px;
    overflow-y: auto;
    margin: var(--space-1) 0;
    padding-left: var(--space-2);
  }
  code {
    font-family: var(--font-code);
  }
  p {
    margin: var(--space-1) 0;
  }
  button {
    font: inherit;
    color: var(--fg);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: var(--row);
    padding: 0 var(--space-2);
  }
  button.danger:not(:disabled) {
    border-color: var(--error);
  }
  .muted {
    color: var(--fg-muted);
  }
  .ok {
    color: var(--success);
  }
  .warn {
    color: var(--attention);
  }
  .error {
    color: var(--error);
  }
</style>
