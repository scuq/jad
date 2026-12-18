<script lang="ts">
  import Confirm from "./Confirm.svelte";
  import { errorText, send } from "./lib/auth";
  import { endText } from "./lib/egress";
  import type { Realtime } from "./lib/realtime";
  import { givenAs, holders, kindsFor, sizeText } from "./lib/secrets";
  import {
    agents,
    type Grant,
    type Login,
    type LoginKinds,
    lifetimes,
    type Repo,
    type Secret,
  } from "./lib/types";

  interface Props {
    rt: Realtime;
    repo: Repo;
    repos: Repo[];
    /** Shows the terminal of a login run. */
    onlogin?: (repo: string, session: number) => void;
  }
  let { rt, repo, repos, onlogin }: Props = $props();

  interface LoginRun {
    state: string;
    repo: string;
    session: number;
    url?: string;
    code?: string;
    error?: string;
    at: string;
  }
  let codeValue = $state("");
  let runs = $state<Record<string, LoginRun>>({});
  let canRun = $derived(repo.state === "running" && repo.guest.connected);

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
  let defaults = $state<Record<string, Login>>({});
  let setupKind = $state<Record<string, string>>({});
  let setupValue = $state<Record<string, string>>({});

  $effect(() =>
    rt.subscribe("logins.runs", (d) => {
      runs = (d as Record<string, LoginRun>) ?? {};
    }),
  );

  $effect(() =>
    rt.subscribe("logins", (d) => {
      defaults = (d as Record<string, Login>) ?? {};
    }),
  );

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
    confirmRemove = { name, holders: holders(name, all, repos, defaults) };
  }

  async function remove(name: string): Promise<void> {
    confirmRemove = null;
    if (await call(`Remove ${name}`, `/api/v1/secrets/${encodeURIComponent(name)}`, "DELETE")) {
      notice = `Removed ${name} and its grants.`;
    }
  }

  function setupKindOf(agent: string): string {
    return setupKind[agent] ?? defaults[agent]?.kind ?? kindsFor(agent, loginKinds)[0] ?? "";
  }

  async function setup(agent: string): Promise<void> {
    const kind = setupKindOf(agent);
    const value = setupValue[agent] ?? "";
    // The field forgets the value at once, also when the save fails.
    setupValue[agent] = "";
    if (await call(`Login of ${agent}`, `/api/v1/logins/${agent}/setup`, "POST", { kind, value })) {
      notice = `New ${agent} sessions in each repo without an own login get this login.`;
    }
  }

  async function runLogin(agent: string): Promise<void> {
    error = "";
    notice = "";
    const r = await send(`/api/v1/logins/${agent}/run`, "POST", { repo: repo.id });
    if (!r.ok) {
      error = `Log in ${agent}: ${await errorText(r)}`;
      return;
    }
    codeValue = "";
  }

  async function sendCode(agent: string): Promise<void> {
    const code = codeValue;
    // The field forgets the code at once, also when the send fails.
    codeValue = "";
    if (await call("Code", `/api/v1/logins/${agent}/code`, "POST", { code })) {
      notice = "Sent the code. The login ends in some seconds.";
    }
  }

  async function cancelRun(agent: string): Promise<void> {
    await call(`Cancel the ${agent} login`, `/api/v1/logins/${agent}/cancel`, "POST");
  }

  function runText(agent: string): string {
    const run = runs[agent];
    const where = repos.find((r) => r.id === run?.repo)?.name ?? run?.repo ?? "";
    switch (run?.state) {
      case "running":
        return "";
      case "done":
        return `Logged in at ${new Date(run.at).toLocaleTimeString()}. New ${agent} sessions in each repo without an own login use it.`;
      case "failed":
        return `The login in ${where} failed: ${run.error ?? ""}`;
    }
    return "";
  }

  async function importCodex(): Promise<void> {
    if (await call("Codex login", "/api/v1/logins/codex/import", "POST")) {
      notice = "New codex sessions in each repo without an own login get the Codex login of this computer.";
    }
  }

  async function removeDefault(agent: string): Promise<void> {
    if (await call(`Login of ${agent}`, `/api/v1/logins/${agent}`, "DELETE")) {
      notice = `Repos without an own ${agent} login get none from the store now.`;
    }
  }

  async function setLogin(agent: string): Promise<void> {
    const kind = kindOf(agent);
    const secret = secretOf(agent);
    if (await call(`Login of ${agent}`, `/api/v1/repos/${repo.id}/logins/${agent}`, "PUT", { kind, secret })) {
      notice = `New ${agent} sessions in ${repo.name} get ${secret} as ${givenAs(kind, loginKinds)}.`;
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
    <h3>Agent logins <span class="muted">(all repos)</span></h3>
    <p class="muted">
      One login serves each repo without its own login. Only the login is shared: each repo keeps its
      own settings and history. An agent in any repo can read the login.
    </p>
    <table>
      <thead>
        <tr><th>Agent</th><th>Login</th><th></th></tr>
      </thead>
      <tbody>
        {#each agents as agent (agent)}
          {@const l = defaults[agent]}
          {@const kind = setupKindOf(agent)}
          <tr>
            <td>{agent}</td>
            <td>
              {#if l}
                <code>{l.secret}</code> as {givenAs(l.kind, loginKinds)}
                {#if !known.has(l.secret)}<span class="error"> not in the store: the session does not start</span>{/if}
              {:else}
                <span class="muted">none</span>
              {/if}
            </td>
            <td class="actions">
              <button
                class="primary"
                disabled={!canRun || runs[agent]?.state === "running"}
                title={canRun ? `Log in with your ${agent === "claude" ? "Claude" : "ChatGPT"} subscription, in a terminal in the container of ${repo.name}` : `Start ${repo.name} first: the login runs in its container`}
                onclick={() => runLogin(agent)}
              >
                Log in
              </button>
              <span class="muted">or</span>
              <select
                value={kind}
                onchange={(e) => (setupKind[agent] = e.currentTarget.value)}
                aria-label="Login kind of {agent} for all repos"
              >
                {#each kindsFor(agent, loginKinds) as k (k)}<option value={k}>{k}</option>{/each}
              </select>
              {#if kind === "codex-chatgpt"}
                <button onclick={importCodex}>Import from this computer</button>
              {/if}
              <input
                type="password"
                value={setupValue[agent] ?? ""}
                oninput={(e) => (setupValue[agent] = e.currentTarget.value)}
                placeholder={kind === "codex-chatgpt" ? "or paste auth.json" : kind === "claude-token" ? "token of claude setup-token" : "key"}
                aria-label="Login value of {agent} for all repos"
                autocomplete="off"
              />
              <button disabled={!setupValue[agent]} onclick={() => setup(agent)}>Save</button>
              {#if l}<button onclick={() => removeDefault(agent)}>Remove</button>{/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#each agents as agent (agent)}
      {@const run = runs[agent]}
      {#if run?.state === "running"}
        <div class="steps" aria-live="polite">
          <strong>{agent === "claude" ? "Claude" : "Codex"} login</strong>
          <span class="muted">runs in the container of {repos.find((r) => r.id === run.repo)?.name ?? run.repo}</span>
          <ol>
            <li>
              {#if run.url}
                <a href={run.url} target="_blank" rel="noopener noreferrer">Open the sign-in page</a>
                and log in with your {agent === "claude" ? "Claude" : "ChatGPT"} subscription.
              {:else}
                <span class="muted">Waits for the sign-in link.</span>
              {/if}
            </li>
            {#if agent === "claude"}
              <li>
                <form
                  class="row"
                  onsubmit={(e) => {
                    e.preventDefault();
                    void sendCode(agent);
                  }}
                >
                  Paste the code that the page shows:
                  <input
                    type="password"
                    bind:value={codeValue}
                    aria-label="Code of the sign-in page"
                    autocomplete="off"
                  />
                  <button type="submit" disabled={codeValue.trim() === ""}>Send</button>
                </form>
              </li>
            {:else}
              <li>
                {#if run.code}
                  Type this code on the page: <code class="code">{run.code}</code>. The login ends by itself.
                {:else}
                  <span class="muted">Waits for the code.</span>
                {/if}
              </li>
            {/if}
          </ol>
          <div class="row">
            <button onclick={() => cancelRun(agent)}>Cancel</button>
            <button onclick={() => onlogin?.(run.repo, run.session)}>Show the terminal</button>
          </div>
        </div>
      {/if}
      {#if runText(agent)}<p class={runs[agent]?.state === "failed" ? "error" : runs[agent]?.state === "done" ? "ok" : "attn"}>{runText(agent)}</p>{/if}
    {/each}
    <p class="muted">
      Log in runs <code>claude setup-token</code> or <code>codex login --device-auth</code> in the
      container of {repo.name}, with an empty home directory. The steps show here. The daemon then
      stores the login. Use a repo that you trust: a process in its container can write
      into that terminal. You can also paste a token, an API key, or a Codex <code>auth.json</code>.
    </p>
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
                <code>{l.secret}</code> as {givenAs(l.kind, loginKinds)}
                {#if !known.has(l.secret)}<span class="error"> not in the store: the session does not start</span>{/if}
              {:else if defaults[agent]}
                <span class="muted">the login for all repos, <code>{defaults[agent]?.secret}</code></span>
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
  .steps {
    margin: var(--space-2) 0;
    padding: var(--space-2);
    border: 1px solid var(--border);
    border-left: 2px solid var(--attention);
    border-radius: var(--radius);
    background: var(--bg);
  }
  .steps ol {
    margin: var(--space-1) 0;
    padding-left: 20px;
  }
  .steps li {
    margin: 6px 0;
  }
  .steps a {
    color: var(--attention);
  }
  .code {
    font-size: 15px;
    color: var(--fg-bright);
    letter-spacing: 0.08em;
  }
  .attn {
    color: var(--attention);
  }
  .primary:not(:disabled) {
    border-color: var(--accent);
    color: var(--fg-bright);
  }
  .error {
    color: var(--error);
  }
</style>
