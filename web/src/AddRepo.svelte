<script lang="ts">
  import PixelIcon from "./PixelIcon.svelte";
  import Folder from "@lucide/svelte/icons/folder";
  import FolderGit2 from "@lucide/svelte/icons/folder-git-2";
  import Search from "@lucide/svelte/icons/search";
  import { errorText, send } from "./lib/auth";
  import { marks, positions, rank } from "./lib/fuzzy";
  import { crumbs, short, splitTyped } from "./lib/paths";

  interface Entry {
    name: string;
    path: string;
    git: boolean;
    hidden: boolean;
    repo?: string;
  }
  interface Listing {
    path: string;
    home: string;
    parent?: string;
    git: boolean;
    repo?: string;
    dirs: Entry[];
    truncated: boolean;
  }
  interface IndexEntry {
    p: string;
    g?: boolean;
    r?: string;
  }
  interface DirIndex {
    home: string;
    dirs: IndexEntry[];
    truncated: boolean;
  }
  /** One row of the list: a folder of the listing, or a search result. */
  interface Row {
    path: string;
    label: string;
    hits: number[];
    git: boolean;
    hidden: boolean;
    repo?: string;
    found: boolean;
  }
  /** A choice of a folder for another purpose than a new repo. */
  export interface Pick {
    title: string;
    verb: string;
    /** Returns an error text, or null when the dialog can close. */
    onpick: (path: string) => Promise<string | null>;
  }
  interface Props {
    onadded?: (id: string) => void;
    onclose: () => void;
    pick?: Pick;
  }
  let { onadded, onclose, pick }: Props = $props();

  // Search results below the home directory, after the rows of the folder.
  const maxFound = 60;

  let dlg: HTMLDialogElement;
  let input: HTMLInputElement | undefined;
  let list = $state<Listing | null>(null);
  let index = $state<DirIndex | null>(null);
  let indexing = $state(false);
  let error = $state("");
  let busy = $state(false);
  /** Add the repo as a host repo, without a container (ADR-014). */
  let host = $state(false);
  let showHidden = $state(false);
  let query = $state("");
  let sel = $state(0);
  // The folder of the last load, as typed, so a typed path that resolves
  // to another canonical path does not load again at each change.
  let requested = "";

  let typed = $derived(list ? splitTyped(list.home, query) : null);
  let filter = $derived(typed ? typed.rest : query.trim());
  let dirs = $derived(
    (list?.dirs ?? []).filter((d) => showHidden || !d.hidden || filter.startsWith(".")),
  );
  let rows = $derived.by((): Row[] => {
    const here: Row[] = (filter ? rank(filter, dirs, (d) => d.name, 2000) : dirs).map((d) => ({
      path: d.path,
      label: d.name,
      hits: positions(filter, d.name),
      git: d.git,
      hidden: d.hidden,
      repo: d.repo,
      found: false,
    }));
    if (typed || filter.length < 2 || !index || !list) {
      return here;
    }
    const shown = new Set(here.map((r) => r.path));
    const home = index.home;
    const found = rank(filter, index.dirs, (e) => e.p, maxFound + here.length, (e) =>
      e.g ? 1.5 : 0,
    )
      .map((e) => ({ e, path: `${home}/${e.p}` }))
      .filter((x) => !shown.has(x.path))
      .slice(0, maxFound)
      .map(({ e, path }) => ({
        path,
        label: `~/${e.p}`,
        hits: positions(filter, e.p).map((i) => i + 2),
        git: !!e.g,
        hidden: e.p.split("/").some((part) => part.startsWith(".")),
        repo: e.r,
        found: true,
      }));
    return [...here, ...found];
  });
  let firstFound = $derived(rows.findIndex((r) => r.found));

  async function load(path: string): Promise<boolean> {
    requested = path;
    const r = await fetch(`/api/v1/fs?path=${encodeURIComponent(path)}`);
    if (!r.ok) {
      error = await errorText(r);
      return false;
    }
    error = "";
    list = (await r.json()) as Listing;
    return true;
  }

  /** Shows a folder and clears the filter. */
  async function open(path: string): Promise<void> {
    if (await load(path)) {
      query = "";
      sel = 0;
    }
    input?.focus();
  }

  async function loadIndex(hidden: boolean): Promise<void> {
    indexing = true;
    const r = await fetch(`/api/v1/fs/index${hidden ? "?hidden=1" : ""}`);
    indexing = false;
    if (r.ok) {
      index = (await r.json()) as DirIndex;
    }
  }

  async function add(path: string): Promise<void> {
    busy = true;
    error = "";
    if (pick) {
      const e = await pick.onpick(path);
      busy = false;
      if (e) {
        error = e;
      } else {
        dlg.close();
      }
      return;
    }
    const r = await send("/api/v1/repos", "POST", host ? { path, host } : { path });
    busy = false;
    if (!r.ok) {
      error = await errorText(r);
      return;
    }
    onadded?.(((await r.json()) as { id: string }).id);
  }

  function canAdd(path: string, repo?: string): boolean {
    return !busy && !!list && path !== list.home && (!!pick || !repo);
  }

  function onkey(e: KeyboardEvent): void {
    const row = rows[sel];
    switch (e.key) {
      case "ArrowDown":
        sel = Math.min(sel + 1, rows.length - 1);
        break;
      case "ArrowUp":
        sel = Math.max(sel - 1, 0);
        break;
      case "PageDown":
        sel = Math.min(sel + 10, rows.length - 1);
        break;
      case "PageUp":
        sel = Math.max(sel - 10, 0);
        break;
      case "Enter":
        if (e.ctrlKey || e.metaKey) {
          const path = row?.path ?? list?.path;
          if (path && canAdd(path, row ? row.repo : list?.repo)) {
            void add(path);
          }
        } else if (row) {
          void open(row.path);
        }
        break;
      case "Tab":
        if (!row || !list || e.shiftKey) {
          return;
        }
        query = `${short(list.home, row.path)}/`;
        break;
      case "Escape":
        // The key would close the dialog: with text in the field, it
        // clears the field only.
        if (query === "") {
          return;
        }
        query = "";
        break;
      case "Backspace":
        if (query !== "" || !list?.parent) {
          return;
        }
        void open(list.parent);
        break;
      default:
        return;
    }
    e.preventDefault();
  }

  // Escape clears the filter first, and closes the dialog only when the
  // filter is empty.
  function oncancel(e: Event): void {
    if (query !== "") {
      e.preventDefault();
      query = "";
    }
  }

  $effect(() => {
    dlg.showModal();
    void load("");
    input?.focus();
  });

  $effect(() => {
    void loadIndex(showHidden);
  });

  // A typed path shows its folder as you type.
  $effect(() => {
    if (typed && typed.dir !== requested) {
      void load(typed.dir);
    }
  });

  $effect(() => {
    void filter;
    void list;
    sel = 0;
  });

  $effect(() => {
    dlg?.querySelector(`[data-row="${sel}"]`)?.scrollIntoView({ block: "nearest" });
  });
</script>

<dialog bind:this={dlg} {onclose} {oncancel} aria-label={pick?.title ?? "Add a repo"}>
  <h2>{pick?.title ?? "Add a repo"}</h2>
  {#if list}
    <nav class="crumbs" aria-label="Path">
      {#each crumbs(list.home, list.path) as c, i (c.path)}
        {#if i > 0}<span class="muted">/</span>{/if}
        <button class="link" onclick={() => open(c.path)}>{c.label}</button>
      {/each}
      {#if list.git}<span class="tag">git</span>{/if}
    </nav>
  {/if}
  <div class="find">
    <PixelIcon name="search" />
    <input
      bind:this={input}
      bind:value={query}
      onkeydown={onkey}
      placeholder="Type to filter, or a path such as ~/repos/"
      aria-label="Filter or path"
      autocomplete="off"
      spellcheck="false"
    />
    {#if indexing}<span class="muted small">reading folders</span>{/if}
  </div>
  <ul aria-label="Folders">
    {#if list?.parent && !filter}
      <li>
        <button class="row" tabindex="-1" onclick={() => list?.parent && open(list.parent)}>
          <span class="name">..</span>
        </button>
      </li>
    {/if}
    {#each rows as r, i (r.path)}
      {#if i === firstFound}
        <li class="section">Below the home directory</li>
      {/if}
      <li class:selected={i === sel} data-row={i}>
        <button
          class="row"
          tabindex="-1"
          onclick={() => open(r.path)}
          onmousemove={() => (sel = i)}
        >
          {#if r.git}
            <FolderGit2 size={15} class="ico git" aria-hidden="true" />
          {:else}
            <Folder size={15} class="ico" aria-hidden="true" />
          {/if}
          <span class="name" class:muted={r.hidden}>
            {#each marks(r.label, r.hits) as m}{#if m.hit}<b>{m.text}</b>{:else}{m.text}{/if}{/each}
          </span>
          {#if r.repo}<span class="tag ok">added</span>{:else if r.git}<span class="tag">git</span>{/if}
        </button>
        <button
          class="act"
          tabindex="-1"
          disabled={!canAdd(r.path, r.repo)}
          onclick={() => add(r.path)}
        >
          {pick ? pick.verb : r.repo ? "Added" : "Add"}
        </button>
      </li>
    {:else}
      <li class="muted pad">{filter ? "No folder matches." : "No subdirectory."}</li>
    {/each}
  </ul>
  {#if list?.truncated}<p class="muted small">The folder has more than 2000 subdirectories. The list shows the first 2000.</p>{/if}
  {#if index?.truncated && filter.length >= 2 && !typed}<p class="muted small">The search covers only part of the home directory: it stops at 20000 folders, depth 6, or 2 seconds.</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <p class="keys muted small">
    <kbd>↑</kbd><kbd>↓</kbd> select · <kbd>Enter</kbd> open · <kbd>Ctrl</kbd><kbd>Enter</kbd>
    {pick ? pick.verb.toLowerCase() : "add"} · <kbd>Tab</kbd> complete · <kbd>Backspace</kbd> up ·
    <kbd>Esc</kbd> clear
  </p>
  {#if !pick}
    <label class="hostopt">
      <input type="checkbox" bind:checked={host} />
      Run on the host, without a container
    </label>
    {#if host}
      <p class="hostwarn" role="note">
        No sandbox: agents, builds, git hooks and language servers in this repo run as your user, with all
        your files, your network and your own logins. Network rules and folder grants do not apply. The choice
        stays for the repo.
      </p>
    {/if}
  {/if}
  <div class="buttons">
    <label class="muted"><input type="checkbox" bind:checked={showHidden} /> Show hidden</label>
    <span class="spacer"></span>
    <button onclick={() => dlg.close()}>Cancel</button>
    <button
      class="primary"
      disabled={!list || !canAdd(list.path, list.repo)}
      onclick={() => list && add(list.path)}
    >
      {#if pick}{pick.verb} {list ? short(list.home, list.path) : ""}{:else if list?.repo}Added already{:else}{host ? "Add on the host" : "Add"} {list ? short(list.home, list.path) : ""}{/if}
    </button>
  </div>
</dialog>

<style>
  dialog {
    width: min(760px, 92vw);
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
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    font-family: var(--font-code);
  }
  .find {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin-top: var(--space-2);
    padding: 0 var(--space-2);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    color: var(--fg-muted);
  }
  .find:focus-within {
    border-color: var(--accent);
  }
  .find input {
    flex: 1;
    min-height: 32px;
    border: 0;
    outline: none;
    background: none;
    color: var(--fg-bright);
    font: inherit;
    font-family: var(--font-code);
  }
  ul {
    list-style: none;
    margin: var(--space-2) 0;
    padding: 0;
    height: 50vh;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
  }
  li {
    display: flex;
    align-items: center;
  }
  li.selected {
    background: var(--selection);
    box-shadow: inset 2px 0 0 var(--accent);
  }
  li.section {
    padding: 6px var(--space-2) 2px;
    font-size: 11px;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--fg-muted);
  }
  .row {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex: 1;
    min-width: 0;
    min-height: 26px;
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
    font-family: var(--font-code);
  }
  .name {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name b {
    color: var(--attention);
    font-weight: 600;
  }
  .row :global(.ico) {
    flex: none;
    color: var(--fg-muted);
  }
  .row :global(.ico.git) {
    color: var(--accent-soft);
  }
  .act {
    visibility: hidden;
    min-height: 20px;
    margin-right: var(--space-1);
    padding: 0 var(--space-2);
    font-size: 12px;
  }
  li.selected .act,
  li:hover .act {
    visibility: visible;
  }
  .small {
    font-size: 12px;
  }
  .keys {
    margin: 0;
  }
  .keys kbd {
    margin-right: 2px;
  }
  .tag {
    font-family: var(--font-ui);
    font-size: 12px;
    color: var(--sage);
  }
  .link {
    border: 0;
    background: none;
    padding: 0;
    min-height: 0;
    color: var(--fg-bright);
    font: inherit;
  }
  .buttons {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-2) 0;
  }
  .spacer {
    flex: 1;
  }
  button {
    font: inherit;
    color: var(--fg);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: var(--row);
    padding: 0 var(--space-2);
    cursor: pointer;
  }
  button:disabled {
    color: var(--fg-muted);
    cursor: default;
  }
  .primary:not(:disabled) {
    border-color: var(--success);
  }
  .pad {
    padding: var(--space-2);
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
  .hostopt {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: var(--space-1);
  }
  .hostwarn {
    margin: 4px 0 0;
    padding: 6px 8px;
    border: 1px solid var(--attention);
    border-radius: var(--radius);
    color: var(--fg);
    font-size: 12px;
  }
</style>
