<script lang="ts">
  import { onMount } from "svelte";
  import { errorText, send, ticketFromHash } from "./lib/auth";
  import Detached from "./Detached.svelte";
  import Workbench from "./Workbench.svelte";

  // A window that the agent panel opened for one session: #detach=REPO/SESSION.
  const detachMatch = /^#detach=([0-9a-f]{12})\/(\d{1,9})$/.exec(location.hash);
  const detached = detachMatch ? { repo: detachMatch[1] ?? "", session: Number(detachMatch[2]) } : null;

  let phase = $state<"loading" | "login" | "ready">("loading");
  let user = $state("");
  // The gateway (ADR-019) logs in each user of the host, so it asks for
  // the user name.
  let gateway = $state(false);
  let name = $state("");
  let password = $state("");
  let error = $state("");
  let busy = $state(false);

  async function check(): Promise<void> {
    const r = await fetch("/api/me");
    if (!r.ok) {
      try {
        gateway = ((await r.json()) as { gateway?: boolean }).gateway === true;
      } catch {
        gateway = false;
      }
      phase = "login";
      return;
    }
    user = ((await r.json()) as { user: string }).user;
    error = "";
    phase = "ready";
  }

  async function login(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    error = "";
    const r = await send("/api/login", "POST", gateway ? { user: name, password } : { password });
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
    phase = "login";
  }

  function expired(): void {
    error = "The session ended. Log in again.";
    phase = "login";
  }

  // A ticket comes with the page load, or as a new hash in a tab that shows
  // the page already: the browser then loads nothing.
  async function takeTicket(): Promise<boolean> {
    const ticket = ticketFromHash(location.hash);
    if (!ticket) {
      return false;
    }
    history.replaceState(null, "", location.pathname);
    phase = "loading";
    const r = await send("/api/session", "POST", { ticket });
    if (!r.ok) {
      error =
        "The link of jad open expired or was used. Log in with your password, or run jad open again.";
    }
    await check();
    return true;
  }

  onMount(() => {
    const onHash = () => void takeTicket();
    window.addEventListener("hashchange", onHash);
    void takeTicket().then((had) => {
      if (!had) {
        void check();
      }
    });
    return () => window.removeEventListener("hashchange", onHash);
  });
</script>

{#if phase === "loading"}
  <main class="center"><p class="muted">Connecting to the daemon</p></main>
{:else if phase === "login"}
  <main class="center">
    <form class="login" onsubmit={login}>
      <h1>jad</h1>
      {#if gateway}
        <label for="name">User name</label>
        <input
          id="name"
          type="text"
          autocomplete="username"
          autocapitalize="none"
          spellcheck="false"
          bind:value={name}
          disabled={busy}
        />
      {/if}
      <label for="password">Password of your user account</label>
      <input
        id="password"
        type="password"
        autocomplete="current-password"
        bind:value={password}
        disabled={busy}
      />
      <button type="submit" disabled={busy || password === "" || (gateway && name === "")}>
        {busy ? "Checking" : "Log in"}
      </button>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <p class="muted">Or run <code>jad open</code> in a terminal.</p>
    </form>
  </main>
{:else if detached}
  <Detached repo={detached.repo} session={detached.session} />
{:else}
  <Workbench {user} onlogout={logout} onexpired={expired} />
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
  .muted {
    color: var(--fg-muted);
  }
  code {
    font-family: var(--font-code);
  }
  .error {
    color: var(--error);
  }
</style>
