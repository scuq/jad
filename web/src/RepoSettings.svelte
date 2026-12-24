<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { chatModes, modeInfo } from "./lib/chat";
  import { gitModes, type Repo } from "./lib/types";
  import TestsPanel from "./TestsPanel.svelte";
  import ViewPrefs from "./ViewPrefs.svelte";

  interface Props {
    repo: Repo;
    repos?: Repo[];
  }
  let { repo, repos = [] }: Props = $props();

  let error = $state("");
  let saved = $derived(repo.git_mode || "guarded");
  let running = $derived(repo.container ? repo.run_git_mode || "" : "");
  let chatMode = $derived(repo.chat_mode || "auto");
  let skills = $derived(repo.no_skills ? "off" : "on");
  let runSkills = $derived(repo.container ? repo.run_skills || "off" : "");

  async function setSkills(on: boolean): Promise<void> {
    error = "";
    const r = await send(`/api/v1/repos/${repo.id}/skills`, "PUT", { on });
    if (!r.ok) {
      error = await errorText(r);
    }
  }

  async function setChatMode(mode: string): Promise<void> {
    error = "";
    const r = await send(`/api/v1/repos/${repo.id}/chat-mode`, "PUT", { mode });
    if (!r.ok) {
      error = await errorText(r);
    }
  }

  async function setMode(mode: string): Promise<void> {
    error = "";
    const r = await send(`/api/v1/repos/${repo.id}/git-mode`, "PUT", { mode });
    if (!r.ok) {
      error = await errorText(r);
    }
  }
</script>

<div class="sec">
  <ViewPrefs />
  <TestsPanel {repo} {repos} />
  {#if !repo.test_of}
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
      <p class="warn" role="status">The container comes from an older jad. Stop and start it to use {saved}.</p>
    {:else if running}
      <p class="ok">The container runs with {running}.</p>
    {/if}
  </section>
  <section>
    <h3>Mode of new chats</h3>
    <p class="muted">A new Claude chat starts in this permission mode. The mode button under the message box changes the mode of one chat.</p>
    <fieldset>
      <legend class="muted">Mode</legend>
      {#each chatModes as m (m)}
        <label>
          <input type="radio" name="chatmode-{repo.id}" value={m} checked={chatMode === m} onchange={() => setChatMode(m)} />
          <span class="mode">{modeInfo[m]?.name ?? m}</span><span class="muted">{modeInfo[m]?.desc ?? ""}</span>
        </label>
      {/each}
    </fieldset>
  </section>
  <section>
    <h3>Host skills</h3>
    <p class="muted">
      The container reads <code>~/.claude/skills</code> and <code>~/.agents/skills</code> of the host, read-only, for Claude Code and
      Codex. It applies at the next start of the container.
    </p>
    <label>
      <input type="checkbox" checked={skills === "on"} onchange={(e) => setSkills(e.currentTarget.checked)} />
      <span>Mount the host skills</span>
    </label>
    {#if runSkills && runSkills !== skills}
      <p class="warn" role="status">The container runs with skills {runSkills}. Stop and start it to use {skills}.</p>
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
  {/if}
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
