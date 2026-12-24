<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { allLifetimes, endText, rulePath, ruleScope, target } from "./lib/egress";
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
  let newAll = $state(false);
  let showDefaults = $state(false);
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

  let own = $derived(rules.filter((r) => ruleScope(r) === "repo"));
  let shared = $derived(rules.filter((r) => ruleScope(r) === "all"));
  let defaults = $derived(rules.filter((r) => ruleScope(r) === "default"));
  // A rule for all repos takes no "stop": the form falls back to 1h.
  let formLifetimes = $derived(newAll ? allLifetimes : lifetimes);
  $effect(() => {
    if (newAll && newLife === "stop") {
      newLife = "1h";
    }
  });

  async function allow(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const t = newTarget.trim();
    const path = newAll ? "/api/v1/egress/rules" : `/api/v1/repos/${repo.id}/egress/rules`;
    if (await call(`Allow ${t}`, path, "POST", { target: t, for: newLife, private: newPrivate })) {
      notice = `Allowed ${t} for ${newLife}, for ${newAll ? "all repos" : repo.name}.`;
      newTarget = "";
      newPrivate = false;
    }
  }

  async function extend(r: Rule): Promise<void> {
    const l = extendLife[r.id] ?? "1h";
    if (await call(`Extend ${target(r.host, r.port)}`, `${rulePath(repo.id, r)}/extend`, "POST", { for: l })) {
      notice = `${target(r.host, r.port)} now has ${l} from now.`;
    }
  }

  async function revoke(r: Rule): Promise<void> {
    const open = r.open ?? 0;
    const scope = ruleScope(r) === "all" ? " for all repos" : "";
    if (await call(`Revoke ${target(r.host, r.port)}`, rulePath(repo.id, r), "DELETE")) {
      notice = `Revoked ${target(r.host, r.port)}${scope}${open > 0 ? ` and closed ${open} open connection${open === 1 ? "" : "s"} of ${repo.name}` : ""}.`;
    }
  }

  async function share(r: Rule): Promise<void> {
    if (await call(`For all repos ${target(r.host, r.port)}`, `${rulePath(repo.id, r)}/share`, "POST")) {
      notice = `${target(r.host, r.port)} is now a rule for all repos, with the same end.`;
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
        <tr class="group"><th colspan="5">{repo.name} only <span class="muted">({own.length})</span></th></tr>
        {#each own as r (r.id)}
          <tr>
            <td><code>{target(r.host, r.port)}</code>{#if r.private}<span class="warn"> private addresses</span>{/if}</td>
            <td class:warn={!r.until && !r.until_stop}>{endText(r, now)}</td>
            <td class="muted">{r.source}</td>
            <td>{r.open ?? 0}</td>
            <td class="actions">
              <select bind:value={extendLife[r.id]} aria-label="New lifetime of {target(r.host, r.port)}">
                {#each lifetimes as l (l)}<option value={l} selected={l === "1h"}>{l}</option>{/each}
              </select>
              <button onclick={() => extend(r)}>Extend</button>
              <button title="Removes the rule and closes its open connections" onclick={() => revoke(r)}>Revoke</button>
              <button
                disabled={r.until_stop}
                title={r.until_stop ? "A rule that ends at the stop of the container cannot hold for all repos. Extend it first." : "Makes the rule hold for each repo, with the same end"}
                onclick={() => share(r)}>For all repos</button>
            </td>
          </tr>
        {:else}
          <tr><td colspan="5" class="muted">No rule of {repo.name} alone.</td></tr>
        {/each}
        <tr class="group"><th colspan="5">All repos <span class="muted">({shared.length})</span></th></tr>
        {#each shared as r (r.id)}
          <tr>
            <td><code>{target(r.host, r.port)}</code>{#if r.private}<span class="warn"> private addresses</span>{/if}</td>
            <td class:warn={!r.until}>{endText(r, now)}</td>
            <td class="muted">{r.source}</td>
            <td>{r.open ?? 0}</td>
            <td class="actions">
              <select bind:value={extendLife[r.id]} aria-label="New lifetime of {target(r.host, r.port)}">
                {#each allLifetimes as l (l)}<option value={l} selected={l === "1h"}>{l}</option>{/each}
              </select>
              <button onclick={() => extend(r)}>Extend</button>
              <button title="Removes the rule for each repo and closes its open connections" onclick={() => revoke(r)}>Revoke</button>
            </td>
          </tr>
        {:else}
          <tr><td colspan="5" class="muted">No rule for all repos.</td></tr>
        {/each}
        <tr class="group">
          <th colspan="4">Default rules <span class="muted">({defaults.length}, from egress-default.txt, for all repos)</span></th>
          <td class="actions"><button aria-expanded={showDefaults} onclick={() => (showDefaults = !showDefaults)}>{showDefaults ? "Hide" : "Show"}</button></td>
        </tr>
        {#if showDefaults}
          {#each defaults as r (r.id)}
            <tr>
              <td><code>{target(r.host, r.port)}</code></td>
              <td>{endText(r, now)}</td>
              <td class="muted">{r.source}</td>
              <td>{r.open ?? 0}</td>
              <td class="muted">edit egress-default.txt</td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
    <form class="add" onsubmit={allow}>
      <input bind:value={newTarget} placeholder="host, host:port, host:*, or .domain" aria-label="Target" />
      <select bind:value={newLife} aria-label="Lifetime">
        {#each formLifetimes as l (l)}<option value={l}>{l}</option>{/each}
      </select>
      <select bind:value={newAll} aria-label="For which repos">
        <option value={false}>for {repo.name}</option>
        <option value={true}>for all repos</option>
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
  .group th {
    padding-top: var(--space-2);
    color: var(--fg-bright);
    font-weight: 600;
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
