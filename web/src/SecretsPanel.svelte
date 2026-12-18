<script lang="ts">
  import Confirm from "./Confirm.svelte";
  import { errorText, send } from "./lib/auth";
  import { endText } from "./lib/egress";
  import type { Realtime } from "./lib/realtime";
  import { holders, kindsFor, sizeText } from "./lib/secrets";
  import { agents, type Grant, type LoginKinds, lifetimes, type Repo, type Secret } from "./lib/types";

  interface Props {
    rt: Realtime;
    repo: Repo;
    repos: Repo[];
  }
  let { rt, repo, repos }: Props = $props();

  let secrets = $state<Secret[]>([]);
  let grants = $state<Grant[]>([]);
  let loginKinds = $state<LoginKinds>({});
  let now = $state(Date.now());
  let notice = $state("");
  let error = $state("");
  let grantName = $state("");
  let grantLife = $state("15m");
  let extendLife = $state<Record<string, string>>({});
  let newName = $state("");
  let newValue = $state("");
  let loginKind = $state<Record<string, string>>({});
  let loginSecret = $state<Record<string, string>>({});
  let confirmRemove = $state<{ name: string; holders: string[] } | null>(null);

  $effect(() =>
    rt.subscribe("secrets", (d) => {
      secrets = (d as Secret[]) ?? [];
    }),
  );

  $effect(() => {
    const id = repo.id;
    grants = [];
    return rt.subscribe(`secrets.grants/${id}`, (d) => {
      grants = (d as Grant[]) ?? [];
    });
  });

  $effect(() => {
    void fetch("/api/v1/login-kinds")
      .then((r) => (r.ok ? r.json() : {}))
      .then((k) => {
        loginKinds = k as LoginKinds;
      });
  });

  $effect(() => {
    const t = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(t);
  });

  let known = $derived(new Set(secrets.map((s) => s.name)));

  // Each select shows what its button uses: the choice of the user, else
  // the current setting, else the first option.
  let grantChoice = $derived(known.has(grantName) ? grantName : (secrets[0]?.name ?? ""));
  function kindOf(agent: string): string {
    return loginKind[agent] ?? repo.logins?.[agent]?.kind ?? kindsFor(agent, loginKinds)[0] ?? "";
  }
  function secretOf(agent: string): string {
    const cur = loginSecret[agent] ?? repo.logins?.[agent]?.secret ?? "";
    return known.has(cur) ? cur : (secrets[0]?.name ?? "");
  }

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

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const name = newName.trim();
    const value = newValue;
    // The field forgets the value at once, also when the save fails.
    newValue = "";
    const replaced = known.has(name);
    if (await call(`Save ${name}`, `/api/v1/secrets/${encodeURIComponent(name)}`, "PUT", { value })) {
      notice = `${replaced ? "Changed" : "Added"} ${name}.`;
      newName = "";
    }
  }

  async function grant(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const name = grantChoice;
    if (await call(`Grant ${name}`, `/api/v1/repos/${repo.id}/secrets`, "POST", { name, for: grantLife })) {
      notice = `${repo.name} can read ${name} (${grantLife}).`;
    }
  }

  async function extend(g: Grant): Promise<void> {
    const l = extendLife[g.id] ?? "1h";
    if (await call(`Extend ${g.name}`, `/api/v1/repos/${repo.id}/secrets/${g.id}/extend`, "POST", { for: l })) {
      notice = `${g.name} now has ${l} from now.`;
    }
  }

  async function revoke(g: Grant): Promise<void> {
    if (await call(`Revoke ${g.name}`, `/api/v1/repos/${repo.id}/secrets/${g.id}`, "DELETE")) {
      notice = `Revoked ${g.name}. The next read in ${repo.name} fails.`;
    }
  }

  async function askRemove(name: string): Promise<void> {
    const r = await fetch("/api/v1/secrets/grants");
    const all = r.ok ? ((await r.json()) as Grant[]) : [];
    confirmRemove = { name, holders: holders(name, all, repos) };
  }

  async function remove(name: string): Promise<void> {
    confirmRemove = null;
    if (await call(`Remove ${name}`, `/api/v1/secrets/${encodeURIComponent(name)}`, "DELETE")) {
      notice = `Removed ${name} and its grants.`;
    }
  }

  async function setLogin(agent: string): Promise<void> {
    const kind = kindOf(agent);
    const secret = secretOf(agent);
    if (await call(`Login of ${agent}`, `/api/v1/repos/${repo.id}/logins/${agent}`, "PUT", { kind, secret })) {
      notice = `New ${agent} sessions in ${repo.name} get ${secret} as ${loginKinds[kind]?.env ?? kind}.`;
    }
  }

  async function removeLogin(agent: string): Promise<void> {
    if (await call(`Login of ${agent}`, `/api/v1/repos/${repo.id}/logins/${agent}`, "DELETE")) {
      notice = `New ${agent} sessions in ${repo.name} get no login from the store.`;
    }
  }

  function changed(s: string): string {
    return new Date(s).toLocaleString();
  }
</script>

<div class="sec">
  <p class="warn">
    A process that read a secret can keep it. The end of a grant, a revoke, or a remove stops the next read only.
  </p>

  <section>
    <h3>Grants of {repo.name}</h3>
    <table>
      <thead>
        <tr><th>Secret</th><th>End</th><th>Source</th><th></th></tr>
      </thead>
      <tbody>
        {#each grants as g (g.id)}
          <tr>
            <td><code>{g.name}</code></td>
            <td class:warn={!g.until && !g.until_stop}>{endText(g, now)}</td>
            <td class="muted">{g.source}</td>
            <td class="actions">
              <select bind:value={extendLife[g.id]} aria-label="New lifetime">
                {#each lifetimes as l (l)}<option value={l} selected={l === "1h"}>{l}</option>{/each}
              </select>
              <button onclick={() => extend(g)}>Extend</button>
              <button onclick={() => revoke(g)}>Revoke</button>
            </td>
          </tr>
        {:else}
          <tr>
            <td colspan="4" class="muted">
              No grant. In the container, <code>creds get NAME</code> reads a secret only during a grant, and
              <code>request secret NAME</code> asks you for one.
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    <form class="row" onsubmit={grant}>
      <select
        value={grantChoice}
        onchange={(e) => (grantName = e.currentTarget.value)}
        aria-label="Secret"
        disabled={secrets.length === 0}
      >
        {#each secrets as s (s.name)}<option value={s.name}>{s.name}</option>{/each}
      </select>
      <select bind:value={grantLife} aria-label="Lifetime">
        {#each lifetimes as l (l)}<option value={l}>{l}</option>{/each}
      </select>
      <button type="submit" disabled={secrets.length === 0}>Grant</button>
      {#if secrets.length === 0}<span class="muted">Add a secret to the store first.</span>{/if}
    </form>
  </section>

  <section>
    <h3>Agent logins of {repo.name}</h3>
    <table>
      <thead>
        <tr><th>Agent</th><th>Login</th><th></th></tr>
      </thead>
      <tbody>
        {#each agents as agent (agent)}
          {@const l = repo.logins?.[agent]}
          <tr>
            <td>{agent}</td>
            <td>
              {#if l}
                <code>{l.secret}</code> as {loginKinds[l.kind]?.env ?? l.kind}
                {#if !known.has(l.secret)}<span class="error"> not in the store: the session does not start</span>{/if}
              {:else}
                <span class="muted">none: the agent asks for a login in the container</span>
              {/if}
            </td>
            <td class="actions">
              <select
                value={kindOf(agent)}
                onchange={(e) => (loginKind[agent] = e.currentTarget.value)}
                aria-label="Login kind of {agent}"
              >
                {#each kindsFor(agent, loginKinds) as k (k)}<option value={k}>{k}</option>{/each}
              </select>
              <select
                value={secretOf(agent)}
                onchange={(e) => (loginSecret[agent] = e.currentTarget.value)}
                aria-label="Secret of {agent}"
                disabled={secrets.length === 0}
              >
                {#each secrets as s (s.name)}<option value={s.name}>{s.name}</option>{/each}
              </select>
              <button disabled={secrets.length === 0} onclick={() => setLogin(agent)}>Set</button>
              {#if l}<button onclick={() => removeLogin(agent)}>Remove</button>{/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </section>

  <section>
    <h3>Store <span class="muted">(all repos)</span></h3>
    <table>
      <thead>
        <tr><th>Name</th><th>Size</th><th>Changed</th><th></th></tr>
      </thead>
      <tbody>
        {#each secrets as s (s.name)}
          <tr>
            <td><code>{s.name}</code></td>
            <td class="muted">{sizeText(s.size)}</td>
            <td class="muted">{changed(s.updated)}</td>
            <td class="actions"><button onclick={() => askRemove(s.name)}>Remove</button></td>
          </tr>
        {:else}
          <tr><td colspan="4" class="muted">The store is empty.</td></tr>
        {/each}
      </tbody>
    </table>
    <form class="row" onsubmit={save}>
      <input bind:value={newName} placeholder="name" aria-label="Name" autocomplete="off" spellcheck="false" />
      <input
        type="password"
        bind:value={newValue}
        placeholder="value"
        aria-label="Value"
        autocomplete="off"
      />
      <button type="submit" disabled={newName.trim() === "" || newValue === ""}>
        {known.has(newName.trim()) ? "Change value" : "Add"}
      </button>
      <span class="muted">The value is sent once and never shown again.</span>
    </form>
  </section>

  {#if notice}<p class="ok">{notice}</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

{#if confirmRemove}
  {@const c = confirmRemove}
  <Confirm
    title="Remove the secret {c.name}?"
    text={c.holders.length > 0
      ? `These lose it: ${c.holders.join(", ")}. A grant ends, and an agent session with this login does not start. A process that read it can keep it.`
      : "No repo has a grant for it, and no login names it."}
    action="Remove secret"
    onconfirm={() => remove(c.name)}
    oncancel={() => (confirmRemove = null)}
  />
{/if}

<style>
  .sec {
    height: 100%;
    overflow-y: auto;
    padding: var(--space-2);
  }
  section {
    margin-bottom: calc(var(--space-2) * 2);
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
  .row {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    margin-top: var(--space-2);
  }
  .row input {
    width: 220px;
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
