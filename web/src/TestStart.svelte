<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { parsePorts, type Repo, testLifetimes } from "./lib/types";

  interface Props {
    repo: Repo;
    onclose: () => void;
  }
  let { repo, onclose }: Props = $props();
  let dlg: HTMLDialogElement;

  let portText = $state("");
  let life = $state<(typeof testLifetimes)[number]>("1h");
  let podman = $state(false);
  let busy = $state(false);
  let result = $state<{ ok: boolean; text: string } | null>(null);
  let ports = $derived(parsePorts(portText));

  $effect(() => {
    dlg.showModal();
  });

  async function start(): Promise<void> {
    if (ports === null) {
      return;
    }
    busy = true;
    const r = await send(`/api/v1/repos/${repo.id}/tests`, "POST", { for: life, ports, podman });
    if (r.ok) {
      const t = (await r.json()) as Repo;
      result = { ok: true, text: `${t.name} starts. In ${repo.name}, run: ssh ${t.name}` };
    } else {
      result = { ok: false, text: await errorText(r) };
    }
    busy = false;
  }
</script>

<!-- Escape closes the dialog. Cancel has the focus first. -->
<dialog bind:this={dlg} onclose={onclose} aria-labelledby="test-title">
  <h2 id="test-title">Start a test container of {repo.name}</h2>
  <p class="muted">
    A second container of the same image, with sshd, for a test deployment. Only {repo.name} reaches it, with
    <code>ssh NAME</code> and the linked ports. At its end, jad removes it with its files.
  </p>
  <div class="row">
    <label>Ports <input bind:value={portText} placeholder="8080, 5432" size="14" disabled={busy || result?.ok} aria-label="Linked ports besides ssh" /></label>
    <label>
      End
      <select bind:value={life} disabled={busy || result?.ok}>
        {#each testLifetimes as l (l)}<option value={l}>{l}</option>{/each}
      </select>
    </label>
    <label><input type="checkbox" bind:checked={podman} disabled={busy || result?.ok} /> Podman inside</label>
  </div>
  {#if ports === null}<p class="warn">A port must be a number from 1 to 65535. Port 22 is ssh already.</p>{/if}
  <p id="test-summary" class="summary">
    One test container for {repo.name}, end: {life} from now. Ports: 22{#if ports?.length}, {ports.join(", ")}{/if}.
    {#if podman}<br /><span class="warn">Podman mode: 10 capabilities and /dev/fuse in its user namespace, which the agent of {repo.name} uses through ssh. Image pulls need egress rules of the test container.</span>{/if}
  </p>
  {#if result}
    <p class={result.ok ? "ok" : "error"} role={result.ok ? "status" : "alert"}>{result.ok ? "Started" : "Failed"}: {result.text}</p>
  {/if}
  <div class="buttons">
    <button onclick={() => dlg.close()}>{result?.ok ? "Close" : "Cancel"}</button>
    <button class="primary" disabled={busy || ports === null || result?.ok} aria-describedby="test-summary" onclick={start}>
      {busy ? "Starting" : "Start"}
    </button>
  </div>
</dialog>

<style>
  dialog {
    width: min(520px, calc(100vw - 32px));
    color: var(--fg);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-2) calc(var(--space-2) * 2);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 50%);
  }
  h2 {
    font-size: 15px;
    color: var(--fg-bright);
  }
  label {
    white-space: nowrap;
  }
  input:not([type="checkbox"]) {
    font: inherit;
    color: var(--fg);
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: var(--row);
    padding: 0 var(--space-2);
  }
  .warn {
    color: var(--attention);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .summary {
    padding: var(--space-1) var(--space-2);
    background: var(--bg);
    border-radius: var(--radius);
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin: var(--space-2) 0;
  }
  button,
  select {
    font: inherit;
    color: var(--fg);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: var(--row);
    padding: 0 var(--space-2);
  }
  button {
    cursor: pointer;
  }
  button:disabled {
    cursor: default;
    color: var(--fg-muted);
  }
  .primary {
    border-color: var(--accent);
  }
  .muted {
    color: var(--fg-muted);
  }
  .ok {
    color: var(--success);
  }
  .error {
    color: var(--error);
  }
  code {
    font-family: var(--font-code);
  }
</style>
