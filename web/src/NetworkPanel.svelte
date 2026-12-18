<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { endText, target } from "./lib/egress";
  import type { Realtime } from "./lib/realtime";
  import { type LogEntry, lifetimes, type Repo, type Rule } from "./lib/types";

  interface Props {
    rt: Realtime;
    repo: Repo;
  }
  let { rt, repo }: Props = $props();

  let rules = $state<Rule[]>([]);
  let log = $state<LogEntry[]>([]);
  let now = $state(Date.now());
  let notice = $state("");
  let error = $state("");
  let newTarget = $state("");
  let newLife = $state("15m");
  let newPrivate = $state(false);
  let extendLife = $state<Record<string, string>>({});

  $effect(() => {
    const id = repo.id;
    rules = [];
    log = [];
    const offRules = rt.subscribe(`egress.rules/${id}`, (d) => {
      rules = (d as Rule[]) ?? [];
    });
    const offLog = rt.subscribe(`egress.log/${id}`, (d) => {
      log = ((d as LogEntry[]) ?? []).slice().reverse();
    });
    return () => {
      offRules();
      offLog();
    };
  });

  $effect(() => {
    const t = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(t);
  });

  async function call(label: string, path: string, method: string, body?: unknown): Promise<boolean> {
    error = "";
    notice = "";
    const r = await send(path, method, body);
    if (!r.ok) {
      error = `${label}: ${await errorText(r)}`;
      return false;
    }
    return true;
  }

  async function allow(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const t = newTarget.trim();
    if (await call(`Allow ${t}`, `/api/v1/repos/${repo.id}/egress/rules`, "POST", { target: t, for: newLife, private: newPrivate })) {
      notice = `Allowed ${t} for ${newLife}.`;
      newTarget = "";
      newPrivate = false;
    }
  }

  async function extend(r: Rule): Promise<void> {
    const l = extendLife[r.id] ?? "1h";
    if (await call(`Extend ${target(r.host, r.port)}`, `/api/v1/repos/${repo.id}/egress/rules/${r.id}/extend`, "POST", { for: l })) {
      notice = `${target(r.host, r.port)} now has ${l} from now.`;
    }
  }

  async function revoke(r: Rule): Promise<void> {
    const open = r.open ?? 0;
    if (await call(`Revoke ${target(r.host, r.port)}`, `/api/v1/repos/${repo.id}/egress/rules/${r.id}`, "DELETE")) {
      notice = `Revoked ${target(r.host, r.port)}${open > 0 ? ` and closed ${open} open connection${open === 1 ? "" : "s"}` : ""}.`;
    }
  }

  function time(s: string): string {
    return new Date(s).toLocaleTimeString();
  }
</script>

<div class="net">
  <section>
    <h3>Rules</h3>
    <table>
      <thead>
        <tr><th>Target</th><th>End</th><th>Source</th><th>Open</th><th></th></tr>
      </thead>
      <tbody>
        {#each rules as r (r.id)}
          <tr>
            <td><code>{target(r.host, r.port)}</code>{#if r.private}<span class="warn"> private addresses</span>{/if}</td>
            <td class:warn={!r.until && !r.until_stop && r.source !== "default"}>{endText(r, now)}</td>
            <td class="muted">{r.source}</td>
            <td>{r.open ?? 0}</td>
            <td class="actions">
              {#if r.source !== "default"}
                <select bind:value={extendLife[r.id]} aria-label="New lifetime">
                  {#each lifetimes as l (l)}<option value={l} selected={l === "1h"}>{l}</option>{/each}
                </select>
                <button onclick={() => extend(r)}>Extend</button>
                <button title="Removes the rule and closes its open connections" onclick={() => revoke(r)}>Revoke</button>
              {:else}
                <span class="muted">from egress-default.txt</span>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    <form class="add" onsubmit={allow}>
      <input bind:value={newTarget} placeholder="host, host:port, host:*, or .domain" aria-label="Target" />
      <select bind:value={newLife} aria-label="Lifetime">
        {#each lifetimes as l (l)}<option value={l}>{l}</option>{/each}
      </select>
      <label class="muted"><input type="checkbox" bind:checked={newPrivate} /> private addresses</label>
      <button type="submit" disabled={newTarget.trim() === ""}>Allow</button>
    </form>
    {#if notice}<p class="ok">{notice}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>

  <section class="logsec">
    <h3>Connections <span class="muted">(the last 500, newest first; the log starts again with each daemon start)</span></h3>
    <div class="scroll">
      <table>
        <thead>
          <tr><th>Time</th><th>Verdict</th><th>Target</th><th>Rule or reason</th></tr>
        </thead>
        <tbody>
          {#each log as e, i (i)}
            <tr>
              <td class="muted">{time(e.time)}</td>
              <td class={e.allowed ? "ok" : "error"}>{e.allowed ? "allowed" : "refused"}</td>
              <td><code>{target(e.host, e.port)}</code></td>
              <td class="muted">{e.allowed ? e.rule : e.reason}</td>
            </tr>
          {:else}
            <tr><td colspan="4" class="muted">No connection yet.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
</div>

<style>
  .net {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    height: 100%;
    padding: var(--space-2);
    overflow: hidden;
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
  .actions {
    display: flex;
    gap: var(--space-1);
    align-items: center;
  }
  .add {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    margin-top: var(--space-2);
  }
  .add input:not([type="checkbox"]) {
    flex: 1;
    max-width: 360px;
  }
  .logsec {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .scroll {
    flex: 1;
    overflow-y: auto;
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
  .warn {
    color: var(--attention);
  }
  .error {
    color: var(--error);
  }
</style>
