<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import AddRepo from "./AddRepo.svelte";
  import Confirm from "./Confirm.svelte";
  import { errorText, send } from "./lib/auth";
  import { Realtime } from "./lib/realtime";
  import { TermSocket } from "./lib/term";
  import { type EgressRequest, type Kind, kinds, type Repo, type SecretRequest, type SessionInfo } from "./lib/types";
  import NetworkPanel from "./NetworkPanel.svelte";
  import RequestBar from "./RequestBar.svelte";
  import Editor from "./Editor.svelte";
  import Palette, { type Item } from "./Palette.svelte";
  import SearchDialog from "./SearchDialog.svelte";
  import FoldersPanel from "./FoldersPanel.svelte";
  import RepoSettings from "./RepoSettings.svelte";
  import SecretsPanel from "./SecretsPanel.svelte";
  import TermView from "./TermView.svelte";

  interface Props {
    user: string;
    onlogout: () => void;
    onexpired: () => void;
  }
  let { user, onlogout, onexpired }: Props = $props();

  let repos = $state<Repo[]>([]);
  let sessions = $state<Record<string, SessionInfo[]>>({});
  let selected = $state(localStorage.getItem("aditor.repo") ?? "");
  let activeSession = $state<Record<string, number>>({});
  // The terminals that exist. A terminal stays when its tab or repo is not
  // shown, so a switch keeps its screen and its scrollback.
  let opened = $state<{ repo: string; session: number }[]>([]);
  let eventsUp = $state(false);
  let termUp = $state(false);
  let notice = $state("");
  let busy = $state("");
  let kind = $state<Kind>("shell");
  let confirmStop = $state<Repo | null>(null);
  let confirmRemove = $state<Repo | null>(null);
  let removeVolumes = $state(false);
  let adding = $state(false);
  let requests = $state<EgressRequest[]>([]);
  let secretRequests = $state<SecretRequest[]>([]);
  let view = $state<"terminals" | "editor" | "network" | "secrets" | "folders" | "settings">("terminals");
  // The repos with an editor. An editor stays while its repo runs, so its
  // tabs keep their text and their changes across switches.
  let editors = $state<string[]>([]);
  let editorRefs = $state<Record<string, Editor>>({});
  let palette = $state<{ title: string; placeholder: string; items: Item[]; pick: (i: Item) => void } | null>(null);
  let searching = $state(false);

  const rt = new Realtime(`wss://${location.host}/ws`, (up) => {
    eventsUp = up;
    if (!up) {
      void recheck();
    }
  });
  const ts = new TermSocket(`wss://${location.host}/ws/term`, (up) => {
    termUp = up;
  });
  const sessionSubs = new Map<string, () => void>();

  async function recheck(): Promise<void> {
    const r = await fetch("/api/me");
    if (r.status === 401) {
      onexpired();
    }
  }

  // Each running repo has a subscription to its sessions.
  function syncSessionSubs(list: Repo[]): void {
    const running = new Set(
      list.filter((r) => r.state === "running").map((r) => r.id),
    );
    for (const [id, off] of sessionSubs) {
      if (!running.has(id)) {
        off();
        sessionSubs.delete(id);
        delete sessions[id];
        opened = opened.filter((o) => o.repo !== id);
      }
    }
    for (const id of running) {
      if (!sessionSubs.has(id)) {
        sessionSubs.set(
          id,
          rt.subscribe(`sessions/${id}`, (data) => {
            const list = (data as SessionInfo[]) ?? [];
            sessions[id] = list;
            const ids = new Set(list.map((s) => s.id));
            opened = opened.filter((o) => o.repo !== id || ids.has(o.session));
          }),
        );
      }
    }
  }

  onMount(() => {
    rt.subscribe("repos", (data) => {
      repos = (data as Repo[]) ?? [];
      syncSessionSubs(repos);
      if (!repos.some((r) => r.id === selected) && repos.length > 0) {
        select(repos[0]?.id ?? "");
      }
    });
    rt.subscribe("egress.requests", (data) => {
      requests = (data as EgressRequest[]) ?? [];
    });
    rt.subscribe("secrets.requests", (data) => {
      secretRequests = (data as SecretRequest[]) ?? [];
    });
    rt.connect();
    ts.connect();
    return () => {
      rt.close();
      ts.close();
    };
  });

  // An editor opens for the selected repo when it runs, and closes when its
  // container stops.
  $effect(() => {
    const ready = new Set(repos.filter((r) => r.state === "running" && r.guest.connected).map((r) => r.id));
    const keep = untrack(() => editors).filter((id) => ready.has(id));
    if (view === "editor" && ready.has(selected) && !keep.includes(selected)) {
      keep.push(selected);
    }
    if (keep.length !== untrack(() => editors).length || keep.some((id, i) => untrack(() => editors)[i] !== id)) {
      editors = keep;
    }
  });

  function select(id: string): void {
    selected = id;
    localStorage.setItem("aditor.repo", id);
  }

  function show(repo: string, session: number): void {
    activeSession[repo] = session;
    if (!opened.some((o) => o.repo === repo && o.session === session)) {
      opened.push({ repo, session });
    }
  }

  let repo = $derived(repos.find((r) => r.id === selected));
  let list = $derived(sessions[selected] ?? []);
  let current = $derived(
    list.some((s) => s.id === activeSession[selected])
      ? activeSession[selected]
      : list.at(-1)?.id,
  );

  // The tab that shows is a terminal: make sure that it exists.
  $effect(() => {
    const repoID = selected;
    const id = current;
    if (repoID && id !== undefined) {
      untrack(() => show(repoID, id));
    }
  });

  async function act(
    label: string,
    path: string,
    body?: unknown,
    method = "POST",
  ): Promise<Response | null> {
    busy = label;
    notice = "";
    try {
      const r = await send(path, method, body);
      if (!r.ok) {
        notice = `${label}: ${await errorText(r)}`;
        return null;
      }
      return r;
    } finally {
      busy = "";
    }
  }

  async function start(r: Repo): Promise<void> {
    await act(`Start ${r.name}`, `/api/v1/repos/${r.id}/start`);
  }

  async function stop(r: Repo): Promise<void> {
    confirmStop = null;
    await act(`Stop ${r.name}`, `/api/v1/repos/${r.id}/stop`);
  }

  async function remove(r: Repo, volumes: boolean): Promise<void> {
    confirmRemove = null;
    removeVolumes = false;
    await act(`Remove ${r.name}`, `/api/v1/repos/${r.id}${volumes ? "?volumes=true" : ""}`, undefined, "DELETE");
  }

  function added(id: string): void {
    adding = false;
    select(id);
  }

  async function newSession(k: Kind = kind): Promise<void> {
    const r = repo;
    if (!r) {
      return;
    }
    view = "terminals";
    const resp = await act(`New ${k} session`, `/api/v1/repos/${r.id}/sessions`, {
      kind: k,
      cols: 100,
      rows: 30,
    });
    if (resp) {
      const info = (await resp.json()) as SessionInfo;
      activeSession[r.id] = info.id;
    }
  }

  let ready = $derived(repo?.state === "running" && repo.guest.connected);

  /** Opens a file of the selected repo in the editor, at a line if given. */
  async function openInEditor(path: string, line?: number, col?: number): Promise<void> {
    view = "editor";
    // The editor of the repo mounts after the view switch.
    for (let i = 0; i < 3 && !editorRefs[selected]; i++) {
      await tick();
    }
    await editorRefs[selected]?.openAt(path, line, col);
  }

  async function quickOpen(): Promise<void> {
    const r = repo;
    if (!r || !ready) {
      return;
    }
    const resp = await fetch(`/api/v1/repos/${r.id}/files/all`);
    if (!resp.ok) {
      notice = `Quick open: ${await errorText(resp)}`;
      return;
    }
    const list = (await resp.json()) as { paths: string[] };
    palette = {
      title: `Open a file of ${r.name}`,
      placeholder: "File name",
      items: list.paths.map((p) => ({ id: p, label: p })),
      pick: (i) => {
        palette = null;
        void openInEditor(i.id);
      },
    };
  }

  function commandList(): (Item & { run: () => void })[] {
    const out: (Item & { run: () => void })[] = [];
    const add = (id: string, label: string, run: () => void, detail?: string) => out.push({ id, label, detail, run });
    for (const v of ["terminals", "editor", "network", "secrets", "folders", "settings"] as const) {
      add(`view.${v}`, `View: ${v[0]?.toUpperCase()}${v.slice(1)}`, () => (view = v));
    }
    for (const r of repos) {
      if (r.id !== selected) {
        add(`repo.${r.id}`, `Repo: ${r.name}`, () => select(r.id), r.path);
      }
    }
    const cur = repo;
    if (cur && ready) {
      add("file.open", "File: Quick open", () => void quickOpen(), "Ctrl-P in the editor");
      add("file.search", "File: Search in files", () => (searching = true), "Ctrl-Shift-F in the editor");
      for (const k of kinds) {
        add(`session.${k}`, `Session: New ${k}`, () => void newSession(k));
      }
    }
    if (cur?.state === "running") {
      add("repo.stop", `Container: Stop ${cur.name}`, () => (confirmStop = cur));
    } else if (cur) {
      add("repo.start", `Container: Start ${cur.name}`, () => void start(cur));
    }
    add("repo.add", "Repo: Add repo", () => (adding = true));
    add("logout", "Log out", onlogout);
    return out;
  }

  function commands(): void {
    const list = commandList();
    palette = {
      title: "Commands",
      placeholder: "Command",
      items: list,
      pick: (i) => {
        palette = null;
        list.find((c) => c.id === i.id)?.run();
      },
    };
  }

  // Ctrl-Shift-P works in each view. Ctrl-P and Ctrl-Shift-F work in the
  // editor only: in a terminal they belong to the shell.
  function onKey(e: KeyboardEvent): void {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || palette || searching) {
      return;
    }
    const k = e.key.toLowerCase();
    if (e.shiftKey && k === "p") {
      e.preventDefault();
      e.stopPropagation();
      commands();
    } else if (view === "editor" && !e.shiftKey && k === "p") {
      e.preventDefault();
      e.stopPropagation();
      void quickOpen();
    } else if (view === "editor" && e.shiftKey && k === "f" && ready) {
      e.preventDefault();
      e.stopPropagation();
      searching = true;
    }
  }

  function stateOf(r: Repo): { text: string; cls: string } {
    if (r.state !== "running") {
      return { text: r.state, cls: "muted" };
    }
    return r.guest.connected
      ? { text: "running", cls: "ok" }
      : { text: "starting", cls: "warn" };
  }
</script>

<div class="shell">
  <nav class="rail" aria-label="Repos">
    {#each repos as r (r.id)}
      {@const st = stateOf(r)}
      <button
        class="repo"
        class:selected={r.id === selected}
        onclick={() => select(r.id)}
        title={r.path}
      >
        <span class="name">{r.name}</span>
        <span class="state {st.cls}">{st.text}</span>
        {#if requests.some((q) => q.repo === r.id)}<span class="asks">asks for network access</span>{/if}
        {#if secretRequests.some((q) => q.repo === r.id)}<span class="asks">asks for a secret</span>{/if}
      </button>
    {:else}
      <p class="muted pad">No repo is registered.</p>
    {/each}
    <button class="add" onclick={() => (adding = true)}>Add repo</button>
  </nav>

  <section class="work">
    <RequestBar {requests} {secretRequests} {repos} />
    {#if repo}
      <div class="bar">
        <strong>{repo.name}</strong>
        <span class="muted path">{repo.path}</span>
        <span class="spacer"></span>
        <div class="views" role="tablist" aria-label="View">
          <button role="tab" aria-selected={view === "terminals"} class:on={view === "terminals"} onclick={() => (view = "terminals")}>Terminals</button>
          <button role="tab" aria-selected={view === "editor"} class:on={view === "editor"} onclick={() => (view = "editor")}>Editor</button>
          <button role="tab" aria-selected={view === "network"} class:on={view === "network"} onclick={() => (view = "network")}>Network</button>
          <button role="tab" aria-selected={view === "secrets"} class:on={view === "secrets"} onclick={() => (view = "secrets")}>Secrets</button>
          <button role="tab" aria-selected={view === "folders"} class:on={view === "folders"} onclick={() => (view = "folders")}>Folders</button>
          <button role="tab" aria-selected={view === "settings"} class:on={view === "settings"} onclick={() => (view = "settings")}>Settings</button>
        </div>
        <button title="Ctrl-Shift-P" onclick={commands}>Commands</button>
        {#if repo.state === "running"}
          <button disabled={busy !== ""} onclick={() => (confirmStop = repo ?? null)}>Stop</button>
        {:else}
          <button disabled={busy !== ""} onclick={() => (confirmRemove = repo ?? null)}>Remove</button>
          <button disabled={busy !== ""} onclick={() => repo && start(repo)}>Start</button>
        {/if}
      </div>
      {#if repo.state === "running" && view === "terminals"}
        <div class="bar tabs" role="tablist">
          {#each list as s (s.id)}
            <button
              role="tab"
              aria-selected={s.id === current}
              class="tab"
              class:selected={s.id === current}
              onclick={() => (activeSession[selected] = s.id)}
            >
              {s.id} {s.kind}
              {#if !s.running}<span class="muted">exited {s.exit_code}</span>{/if}
            </button>
          {/each}
          <span class="spacer"></span>
          <select bind:value={kind} aria-label="Session kind">
            {#each kinds as k (k)}<option value={k}>{k}</option>{/each}
          </select>
          <button disabled={busy !== "" || !repo.guest.connected} onclick={() => newSession()}>New session</button>
        </div>
      {/if}
    {/if}

    {#each editors as id (id)}
      {@const er = repos.find((x) => x.id === id)}
      {#if er}
        <div class="network" class:hidden={view !== "editor" || id !== selected}>
          <Editor bind:this={editorRefs[id]} {rt} repo={er} active={view === "editor" && id === selected} />
        </div>
      {/if}
    {/each}
    {#if repo && view === "editor" && !(repo.state === "running" && repo.guest.connected)}
      <p class="muted pad">The editor reads the files through the container. Start the container to edit.</p>
    {/if}
    {#if repo && view === "network"}
      <div class="network"><NetworkPanel {rt} {repo} /></div>
    {/if}
    {#if repo && view === "secrets"}
      <div class="network"><SecretsPanel {rt} {repo} {repos} /></div>
    {/if}
    {#if repo && view === "folders"}
      <div class="network"><FoldersPanel {rt} {repo} /></div>
    {/if}
    {#if repo && view === "settings"}
      <div class="network"><RepoSettings {repo} /></div>
    {/if}
    <div class="panes" class:hidden={view !== "terminals"}>
      {#each opened as o (`${o.repo}/${o.session}`)}
        <TermView
          sock={ts}
          repo={o.repo}
          session={o.session}
          active={view === "terminals" && o.repo === selected && o.session === current}
        />
      {/each}
      {#if !repo}
        <p class="muted pad">Select a repo.</p>
      {:else if repo.state !== "running"}
        <p class="muted pad">The container is stopped. Start it to open a session.</p>
      {:else if !repo.guest.connected}
        <p class="warn pad">The container runs, and its guest is not connected yet.</p>
      {:else if list.length === 0}
        <p class="muted pad">No session runs. Select a kind and click New session.</p>
      {/if}
    </div>
  </section>

  <footer class="status">
    <span class={eventsUp ? "ok" : "warn"}>events {eventsUp ? "connected" : "reconnecting"}</span>
    <span class={termUp ? "ok" : "warn"}>terminals {termUp ? "connected" : "reconnecting"}</span>
    {#if busy}<span class="muted">{busy}</span>{/if}
    {#if notice}<span class="error" role="alert">{notice}</span>{/if}
    <span class="spacer"></span>
    <span class="muted">{user}</span>
    <button onclick={onlogout}>Log out</button>
  </footer>
</div>

{#if confirmStop}
  {@const r = confirmStop}
  <Confirm
    title="Stop the container of {r.name}?"
    text="Each session in the container ends, with its processes and its output. Editor tabs of the repo close, also with changes that are not saved. The home volume and the scratch directory stay."
    action="Stop container"
    onconfirm={() => stop(r)}
    oncancel={() => (confirmStop = null)}
  />
{/if}

{#if confirmRemove}
  {@const r = confirmRemove}
  <Confirm
    title="Remove {r.name} from aditor?"
    text="The directory {r.path} and its files stay. aditor forgets the repo, its egress rules, its secret grants, and its agent logins."
    action={removeVolumes ? "Remove and delete data" : "Remove repo"}
    onconfirm={() => remove(r, removeVolumes)}
    oncancel={() => {
      confirmRemove = null;
      removeVolumes = false;
    }}
  >
    <label class="check">
      <input type="checkbox" bind:checked={removeVolumes} />
      Also delete the home volume aditor-home-{r.id} (the agent logins, shell history, and caches) and the scratch directory.
    </label>
  </Confirm>
{/if}

<svelte:window onkeydowncapture={onKey} />

{#if palette}
  {@const pl = palette}
  <Palette title={pl.title} placeholder={pl.placeholder} items={pl.items} onpick={pl.pick} onclose={() => (palette = null)} />
{/if}

{#if searching && repo}
  <SearchDialog
    {repo}
    onpick={(m) => {
      searching = false;
      void openInEditor(m.path, m.line, m.col);
    }}
    onclose={() => (searching = false)}
  />
{/if}

{#if adding}
  <AddRepo onadded={added} onclose={() => (adding = false)} />
{/if}

<style>
  .shell {
    display: grid;
    grid-template: "rail work" 1fr "status status" auto / 220px 1fr;
    height: 100dvh;
  }
  .rail {
    grid-area: rail;
    overflow-y: auto;
    background: var(--surface);
    border-right: 1px solid var(--border);
  }
  .repo {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    width: 100%;
    padding: var(--space-1) var(--space-2);
    border: 0;
    border-left: 2px solid transparent;
    background: none;
    color: var(--fg);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .repo:hover {
    background: var(--active-line);
  }
  .repo.selected {
    background: var(--selection);
    border-left-color: var(--accent);
  }
  .name {
    color: var(--fg-bright);
  }
  .state {
    font-size: 12px;
  }
  .add {
    margin: var(--space-2);
    width: calc(100% - 2 * var(--space-2));
  }
  .check {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
  }
  .asks {
    font-size: 12px;
    color: var(--attention);
  }
  .views {
    display: flex;
  }
  .views button {
    border-radius: 0;
  }
  .views button.on {
    background: var(--selection);
    color: var(--fg-bright);
  }
  .network {
    flex: 1;
    min-height: 0;
  }
  .hidden {
    display: none;
  }
  .work {
    grid-area: work;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-height: 36px;
    padding: 0 var(--space-2);
    background: var(--chrome);
    border-bottom: 1px solid var(--border);
  }
  .path {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tabs {
    background: var(--surface);
  }
  .tab {
    background: none;
    border-color: transparent;
  }
  .tab.selected {
    background: var(--terminal-bg);
    border-color: var(--border);
    color: var(--fg-bright);
  }
  .panes {
    flex: 1;
    min-height: 0;
    position: relative;
  }
  .status {
    grid-area: status;
    display: flex;
    align-items: center;
    gap: calc(var(--space-2) * 2);
    height: 28px;
    padding: 0 var(--space-2);
    background: var(--chrome);
    border-top: 1px solid var(--border);
    font-size: 12px;
  }
  .spacer {
    flex: 1;
  }
  .pad {
    padding: var(--space-2);
  }
  button,
  select {
    font: inherit;
    color: var(--fg);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: 24px;
    padding: 0 var(--space-2);
    cursor: pointer;
  }
  button:disabled {
    color: var(--fg-muted);
    cursor: default;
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
