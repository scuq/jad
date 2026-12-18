<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { gitModes, type Repo } from "./lib/types";

  interface Props {
    repo: Repo;
  }
  let { repo }: Props = $props();

  let error = $state("");
  let saved = $derived(repo.git_mode || "guarded");
  let running = $derived(repo.container ? repo.run_git_mode || "" : "");

  async function setMode(mode: string): Promise<void> {
    error = "";
    const r = await send(`/api/v1/repos/${repo.id}/git-mode`, "PUT", { mode });
    if (!r.ok) {
      error = await errorText(r);
    }
  }
</script>

<div class="sec">
  <section>
    <h3>Git mode of {repo.name}</h3>
    <p class="muted">The mode sets what the container can change in <code>.git</code>. It applies at the next start of the container.</p>
    <fieldset>
      <legend class="muted">Mode</legend>
      {#each gitModes as g (g.mode)}
        <label>
          <input type="radio" name="gitmode-{repo.id}" value={g.mode} checked={saved === g.mode} onchange={() => setMode(g.mode)} />
          <span class="mode">{g.mode}</span><span class="muted">{g.text}</span>
        </label>
      {/each}
    </fieldset>
    {#if running && running !== saved}
      <p class="warn" role="status">The container runs with {running}. Stop and start it to use {saved}.</p>
    {:else if repo.container && !running}
      <p class="warn" role="status">The container comes from an older aditor. Stop and start it to use {saved}.</p>
    {:else if running}
      <p class="ok">The container runs with {running}.</p>
    {/if}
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
  p {
    margin: var(--space-1) 0;
  }
  fieldset {
    border: 0;
    padding: 0;
    margin: var(--space-2) 0;
  }
  label {
    display: flex;
    gap: var(--space-2);
    align-items: baseline;
    min-height: var(--row);
  }
  .mode {
    width: 90px;
    flex: none;
    color: var(--fg-bright);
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
