<script lang="ts">
  import { onMount } from "svelte";
  import { errorText, send, ticketFromHash } from "./lib/auth";
  import { Realtime } from "./lib/realtime";

  interface Repo {
    id: string;
    name: string;
    path: string;
    state: string;
    guest: { connected: boolean };
  }

  let phase = $state<"loading" | "login" | "ready">("loading");
  let user = $state("");
  let password = $state("");
  let error = $state("");
  let busy = $state(false);
  let online = $state(false);
  let repos = $state<Repo[]>([]);
  let rt: Realtime | null = null;

  async function check(): Promise<void> {
    const r = await fetch("/api/me");
    if (!r.ok) {
      phase = "login";
      return;
    }
    user = ((await r.json()) as { user: string }).user;
    phase = "ready";
    error = "";
    connect();
  }

  function connect(): void {
    rt?.close();
    rt = new Realtime(`wss://${location.host}/ws`, (up) => {
      online = up;
      if (!up) {
        void recheck();
      }
    });
    rt.subscribe("repos", (data) => {
      repos = (data as Repo[]) ?? [];
    });
    rt.connect();
  }

  // A closed socket can mean a logout in another tab or an expired session.
  async function recheck(): Promise<void> {
    const r = await fetch("/api/me");
    if (r.status === 401) {
      rt?.close();
      rt = null;
      phase = "login";
    }
  }

  async function login(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    error = "";
    const r = await send("/api/login", "POST", { password });
    password = "";
    busy = false;
    if (r.ok) {
      await check();
    } else {
      error = await errorText(r);
    }
  }

  async function logout(): Promise<void> {
    await send("/api/session", "DELETE");
    rt?.close();
    rt = null;
    repos = [];
    phase = "login";
  }

  function stateText(r: Repo): string {
    if (r.state !== "running") {
      return r.state;
    }
    return r.guest.connected ? "running" : "running, guest not connected";
  }

  onMount(() => {
    const ticket = ticketFromHash(location.hash);
    if (!ticket) {
      void check();
      return;
    }
    history.replaceState(null, "", location.pathname);
    void send("/api/session", "POST", { ticket }).then(async (r) => {
      if (!r.ok) {
        error =
          "The link of aditor open expired or was used. Log in with your password, or run aditor open again.";
      }
      await check();
    });
  });
</script>

{#if phase === "loading"}
  <main class="center"><p class="muted">Connecting to the daemon</p></main>
{:else if phase === "login"}
  <main class="center">
    <form class="login" onsubmit={login}>
      <h1>aditor</h1>
      <label for="password">Password of your user account</label>
      <input
        id="password"
        type="password"
        autocomplete="current-password"
        bind:value={password}
        disabled={busy}
      />
      <button type="submit" disabled={busy || password === ""}>
        {busy ? "Checking" : "Log in"}
      </button>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <p class="muted">Or run <code>aditor open</code> in a terminal.</p>
    </form>
  </main>
{:else}
  <header>
    <strong>aditor</strong>
    <span class={online ? "ok" : "warn"}>
      {online ? "connected" : "reconnecting"}
    </span>
    <span class="spacer"></span>
    <span class="muted">{user}</span>
    <button onclick={logout}>Log out</button>
  </header>
  <main class="list">
    {#if repos.length === 0}
      <p class="muted">No repo is registered. Run <code>aditor add DIR</code>.</p>
    {:else}
      <table>
        <thead>
          <tr><th>Repo</th><th>State</th><th>Path</th><th>ID</th></tr>
        </thead>
        <tbody>
          {#each repos as r (r.id)}
            <tr>
              <td>{r.name}</td>
              <td class={r.state === "running" && r.guest.connected ? "ok" : ""}>
                {stateText(r)}
              </td>
              <td class="muted">{r.path}</td>
              <td class="muted mono">{r.id}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </main>
{/if}

<style>
  .center {
    display: grid;
    place-content: center;
    height: 100dvh;
  }
  .login {
    display: grid;
    gap: var(--space-2);
    width: 320px;
  }
  h1 {
    color: var(--fg-bright);
    font-size: 20px;
    font-weight: 600;
    margin: 0 0 var(--space-2);
  }
  input,
  button {
    font: inherit;
    color: var(--fg);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-1) var(--space-2);
    min-height: var(--row);
  }
  button {
    background: var(--chrome);
    cursor: pointer;
  }
  button:disabled {
    cursor: default;
    color: var(--fg-muted);
  }
  header {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    height: 36px;
    padding: 0 var(--space-2);
    background: var(--chrome);
    border-bottom: 1px solid var(--border);
  }
  .spacer {
    flex: 1;
  }
  .list {
    padding: var(--space-2);
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  th,
  td {
    text-align: left;
    padding: var(--space-1) var(--space-2);
    border-bottom: 1px solid var(--border);
    height: var(--row);
  }
  th {
    color: var(--fg-muted);
    font-weight: 500;
  }
  .muted {
    color: var(--fg-muted);
  }
  .mono,
  code {
    font-family: var(--font-code);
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
