<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { type Forward, gatewayForwardURL, type PortRow, type PortsState, portRows, validPort } from "./lib/ports";
  import type { Realtime } from "./lib/realtime";
  import type { Repo } from "./lib/types";

  interface Props {
    rt: Realtime;
    repo: Repo;
  }
  let { rt, repo }: Props = $props();

  let st = $state<PortsState | null>(null);
  let notice = $state("");
  let error = $state("");
  let manual = $state("");
  let busy = $state<number | null>(null);
  // The forward origin of the gateway, or 0 without the gateway (ADR-019).
  let forwardPort = $state(0);

  $effect(() => {
    void fetch("/api/me")
      .then((r) => r.json())
      .then((me: { forward_port?: number }) => {
        forwardPort = me.forward_port ?? 0;
      })
      .catch(() => {
        forwardPort = 0;
      });
  });

  $effect(() => {
    const id = repo.id;
    st = null;
    return rt.subscribe(`ports/${id}`, (d) => {
      st = d as PortsState;
    });
  });

  let running = $derived(repo.state === "running" && repo.guest.connected);
  let rows: PortRow[] = $derived(st ? portRows(st) : []);

  function openURL(f: Forward): string {
    return forwardPort ? gatewayForwardURL(location.hostname, forwardPort, repo.id, f.port) : f.url;
  }

  async function add(port: number): Promise<void> {
    notice = "";
    error = "";
    busy = port;
    const r = await send(`/api/v1/repos/${repo.id}/ports`, "POST", { port });
    busy = null;
    if (!r.ok) {
      error = `Forward port ${port}: ${await errorText(r)}`;
      return;
    }
    const f = (await r.json()) as Forward;
    notice = forwardPort
      ? `Port ${f.port} of ${repo.name} is on the forward origin of the gateway, and at ${f.url} on the host.`
      : `Port ${f.port} of ${repo.name} is at ${f.url}.`;
    manual = "";
  }

  async function remove(port: number): Promise<void> {
    notice = "";
    error = "";
    busy = port;
    const r = await send(`/api/v1/repos/${repo.id}/ports/${port}`, "DELETE");
    busy = null;
    if (!r.ok) {
      error = `Stop the forward of port ${port}: ${await errorText(r)}`;
      return;
    }
    notice = `Port ${port} has no forward now. Its open connections are closed.`;
  }
</script>

<div class="sec">
  <p class="muted">
    A forward gives a port of the container on <code>127.0.0.1</code> of the host{#if forwardPort}, and on the forward
      origin of the gateway, port {forwardPort}, after your login{/if}. Each process of the host can connect to a
    forwarded port. A forward ends when you stop it, when the container stops, or when the daemon stops.
  </p>
  <section>
    <h3>Ports of {repo.name}</h3>
    {#if !running}
      <p class="muted">Start the container to see the ports that listen in it.</p>
    {:else if st && !st.known}
      <p class="warn">The guest reports no ports. If the container started before an upgrade of jad, restart it.</p>
    {/if}
    <table>
      <thead>
        <tr><th>Port</th><th>Process</th><th>Listens on</th><th>Forward</th><th></th></tr>
      </thead>
      <tbody>
        {#each rows as r (r.port)}
          <tr>
            <td><code>{r.port}</code></td>
            <td>{#if r.listening}{r.process || "unknown"}{:else}<span class="warn">nothing listens</span>{/if}</td>
            <td>{#if r.addr}<code>{r.addr}</code>{/if}</td>
            <td>
              {#if r.forward}
                <a href={openURL(r.forward)} target="_blank" rel="noopener noreferrer">Open</a>
                <code class="muted">{r.forward.url}</code>{#if forwardPort}<span class="tag" title="The address on the host where the daemon runs">host</span>{/if}
              {:else}
                <span class="muted">none</span>
              {/if}
            </td>
            <td class="actions">
              {#if r.forward}
                <button disabled={busy === r.port} onclick={() => remove(r.port)}>Stop</button>
              {:else}
                <button disabled={busy === r.port || !running} onclick={() => add(r.port)}>Forward</button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="5" class="muted">{running ? "No process listens on a TCP port." : "No port."}</td></tr>
        {/each}
      </tbody>
    </table>
    <form
      class="row"
      onsubmit={(e) => {
        e.preventDefault();
        if (validPort(manual)) {
          void add(Number(manual));
        }
      }}
    >
      <label>Port <input bind:value={manual} inputmode="numeric" size="6" placeholder="18080" aria-label="Port in the container" /></label>
      <button type="submit" disabled={!running || !validPort(manual)}>Forward</button>
    </form>
    {#if notice}<p class="ok" role="status">{notice}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
</div>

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
