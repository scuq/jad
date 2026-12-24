<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { endText } from "./lib/egress";
  import { parsePorts, type Repo, testLifetimes } from "./lib/types";

  interface Props {
    repo: Repo;
    repos: Repo[];
  }
  let { repo, repos }: Props = $props();

  let life = $state("1h");
  let portText = $state("");
  let podmanMode = $state(false);
  let busy = $state(false);
  let notice = $state("");
  let error = $state("");
  let now = $state(Date.now());
  let extendLife = $state<Record<string, string>>({});

  $effect(() => {
    const t = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(t);
  });

  let tests = $derived(repos.filter((r) => r.test_of === repo.id));
  let parent = $derived(repo.test_of ? repos.find((r) => r.id === repo.test_of) : undefined);
  let ports = $derived(parsePorts(portText));

  async function call(what: string, url: string, method: string, body?: unknown): Promise<Response | null> {
    notice = "";
    error = "";
    busy = true;
    const r = await send(url, method, body);
    busy = false;
    if (!r.ok) {
      error = `${what}: ${await errorText(r)}`;
      return null;
    }
    return r;
  }

  async function start(): Promise<void> {
    if (ports === null) {
      return;
    }
    const r = await call("Start a test container", `/api/v1/repos/${repo.id}/tests`, "POST", { for: life, ports, podman: podmanMode });
    if (r) {
      const t = (await r.json()) as Repo;
      notice = `${t.name} starts. In ${repo.name}, run: ssh ${t.name}`;
      portText = "";
      podmanMode = false;
    }
  }

  async function extend(t: Repo): Promise<void> {
    const l = extendLife[t.id] ?? "1h";
    if (await call(`Extend ${t.name}`, `/api/v1/repos/${t.id}/test/extend`, "POST", { for: l })) {
      notice = `${t.name} now ends ${l} from now.`;
    }
  }

  async function end(t: Repo): Promise<void> {
    if (await call(`End ${t.name}`, `/api/v1/repos/${t.id}/test`, "DELETE")) {
      notice = `${t.name} is gone, with its files.`;
    }
  }
</script>

{#if repo.test_of}
  <section>
    <h3>Test container {repo.name}</h3>
    <p class="muted">
      A test container of {parent?.name ?? "a removed repo"}. Only {parent?.name ?? "that repo"} reaches it: with
      <code>ssh {repo.name}</code>{#if repo.test_ports?.length}, and on the ports {repo.test_ports.join(", ")}{/if}.
      At its end, jad removes it with its files.
    </p>
    <p class:warn={repo.until && Date.parse(repo.until) - now < 10 * 60_000}>{endText({ until: repo.until }, now)}</p>
    <div class="row">
      <select bind:value={extendLife[repo.id]} aria-label="New lifetime">
        {#each testLifetimes as l (l)}<option value={l} selected={l === "1h"}>{l}</option>{/each}
      </select>
      <button disabled={busy} onclick={() => extend(repo)}>Extend</button>
      <button disabled={busy} onclick={() => end(repo)}>End now</button>
    </div>
    {#if notice}<p class="ok" role="status">{notice}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
{:else if !repo.host}
  <section>
    <h3>Test containers of {repo.name}</h3>
    <p class="muted">
      A test container is a second container of the same image, with sshd, for a test deployment. Only {repo.name} reaches
      it: <code>ssh NAME</code> in {repo.name}, and the linked ports, as <code>http://NAME:8080/</code>. It has no
      agent login and no network except through its own egress rules. At its end, jad removes it with its files.
    </p>
    <table>
      <thead>
        <tr><th>Name</th><th>State</th><th>Ports</th><th>End</th><th></th></tr>
      </thead>
      <tbody>
        {#each tests as t (t.id)}
          <tr>
            <td><code>{t.name}</code></td>
            <td>{t.state}</td>
            <td>22{#if t.test_ports?.length}, {t.test_ports.join(", ")}{/if}{#if t.test_podman}<br /><span class="muted">podman mode</span>{/if}</td>
            <td>{endText({ until: t.until }, now)}</td>
            <td class="actions">
              <select bind:value={extendLife[t.id]} aria-label="New lifetime of {t.name}">
                {#each testLifetimes as l (l)}<option value={l} selected={l === "1h"}>{l}</option>{/each}
              </select>
              <button disabled={busy} onclick={() => extend(t)}>Extend</button>
              <button disabled={busy} onclick={() => end(t)}>End</button>
            </td>
          </tr>
        {:else}
          <tr><td colspan="5" class="muted">No test container.</td></tr>
        {/each}
      </tbody>
    </table>
    <div class="row">
      <label>Ports <input bind:value={portText} placeholder="8080, 5432" size="14" aria-label="Linked ports besides ssh" /></label>
      <select bind:value={life} aria-label="Lifetime">
        {#each testLifetimes as l (l)}<option value={l}>{l}</option>{/each}
      </select>
      <label><input type="checkbox" bind:checked={podmanMode} aria-describedby="podman-effect" /> Podman inside</label>
      <button disabled={busy || ports === null} onclick={start} aria-describedby="podman-effect">Start test container</button>
    </div>
    {#if podmanMode}
      <p class="warn" id="podman-effect">
        Podman mode: the test container gets 10 capabilities and /dev/fuse, so podman runs nested containers in it.
        The capabilities hold only in its user namespace, not on the host. The agent of {repo.name} uses them through ssh.
        Image pulls need egress rules of the test container, as for quay.io.
      </p>
    {/if}
    {#if ports === null}<p class="warn">A port must be a number from 1 to 65535. Port 22 is ssh already.</p>{/if}
    {#if notice}<p class="ok" role="status">{notice}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
{/if}

<style>
  h3 {
    margin: var(--space-1) 0;
    font-size: 13px;
    color: var(--fg-bright);
  }
  p {
    margin: var(--space-1) 0;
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
