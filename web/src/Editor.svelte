<script lang="ts">
  import PixelIcon from "./PixelIcon.svelte";
  import { onMount, untrack } from "svelte";
  import Confirm from "./Confirm.svelte";
  import { errorText, send } from "./lib/auth";
  import {
    changedSince,
    dirsToRefresh,
    type FileChanges,
    type FileSort,
    fileSorts,
    join,
    reverseSort,
    sortEntries,
  } from "./lib/editor";
  import { prefs, reverseFileSort, setFileSort } from "./lib/prefs.svelte";
  import { changedDirs, codeClass, codes, type GitStatus } from "./lib/git";
  import * as lsp from "./lib/lsp";
  import { previewKind, previewURL } from "./lib/preview";
  import type { Realtime } from "./lib/realtime";
  import type { Repo } from "./lib/types";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import FileSearch from "@lucide/svelte/icons/file-search";
  import GitCompare from "@lucide/svelte/icons/git-compare";
  import TextSearch from "@lucide/svelte/icons/text-search";
  import Search from "@lucide/svelte/icons/search";
  import SortName from "@lucide/svelte/icons/arrow-down-a-z";
  import SortNameDesc from "@lucide/svelte/icons/arrow-down-z-a";
  import SortOldest from "@lucide/svelte/icons/calendar-arrow-down";
  import SortNewest from "@lucide/svelte/icons/calendar-arrow-up";


  type M = typeof import("./lib/monaco");
  type Model = import("monaco-editor/editor/editor.api.js").editor.ITextModel;
  type Ed = import("monaco-editor/editor/editor.api.js").editor.IStandaloneCodeEditor;
  type DiffEd = import("monaco-editor/editor/editor.api.js").editor.IStandaloneDiffEditor;
  type ViewState = import("monaco-editor/editor/editor.api.js").editor.ICodeEditorViewState;

  interface Props {
    rt: Realtime;
    repo: Repo;
    active: boolean;
    explorerOpen: boolean;
    explorerWidth: number;
    maximized: boolean;
    /** Changes the explorer of the layout of the repo. */
    onexplorer: (open: boolean, width?: number) => void;
    onmaximize: () => void;
    onsearch: () => void;
    /** Opens the quick open list of the files of the repo. */
    onquickopen?: () => void;
    /** Shows the agent panel and focuses its session. */
    onfocusagent?: () => void;
  }
  let {
    rt,
    repo,
    active,
    explorerOpen,
    explorerWidth,
    maximized,
    onexplorer,
    onmaximize,
    onsearch,
    onquickopen,
    onfocusagent,
  }: Props = $props();
  // The modifier key of the shortcuts, as the platform names it.
  const mod = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl";

  function reviewChanges(): void {
    if (!explorerOpen) {
      onexplorer(true);
    }
    showChanges = true;
  }
  let editorEl = $state<HTMLDivElement>();

  // The splitter keeps the explorer between 160 px and 520 px.
  function dragExplorer(e: PointerEvent): void {
    const bar = e.currentTarget as HTMLElement;
    bar.setPointerCapture(e.pointerId);
    let w = explorerWidth;
    const move = (m: PointerEvent): void => {
      const left = editorEl?.getBoundingClientRect().left ?? 0;
      w = Math.round(Math.min(Math.max(m.clientX - left, 160), 520));
      onexplorer(true, w);
    };
    const up = (): void => {
      bar.removeEventListener("pointermove", move);
      bar.removeEventListener("pointerup", up);
    };
    bar.addEventListener("pointermove", move);
    bar.addEventListener("pointerup", up);
  }

  /** Reads each open directory and the git status again. */
  function refresh(): void {
    for (const d of Object.keys(dirs).filter((d) => d === "." || expanded[d])) {
      void loadDir(d);
    }
    void loadGit();
  }

  function collapseAll(): void {
    expanded = { ".": true };
  }

  interface Entry {
    name: string;
    dir?: boolean;
    size: number;
    symlink?: boolean;
    mtime?: number;
  }
  const sortNames: Record<FileSort, string> = {
    name: "by name, A to Z",
    "name-desc": "by name, Z to A",
    oldest: "oldest first",
    newest: "newest first",
  };
  // A click on the sort button turns the direction. A long press or a right
  // click opens the menu of all sort orders.
  let sortOpen = $state(false);
  let sortTimer: ReturnType<typeof setTimeout> | undefined;
  let sortLong = false;
  function sortDown(e: PointerEvent): void {
    if (e.button !== 0) return;
    sortLong = false;
    sortTimer = setTimeout(() => {
      sortLong = true;
      sortOpen = true;
    }, 450);
  }
  function sortUp(): void {
    clearTimeout(sortTimer);
  }
  function sortClick(): void {
    if (sortLong) {
      sortLong = false;
      return;
    }
    if (sortOpen) {
      sortOpen = false;
      return;
    }
    reverseFileSort();
  }
  function pickSort(s: FileSort): void {
    setFileSort(s);
    sortOpen = false;
  }
  function closeSort(e: Event): void {
    if (sortOpen && !(e.target instanceof Element && e.target.closest(".sort"))) {
      sortOpen = false;
    }
  }
  interface Tab {
    path: string;
    hash: string; // of the text on disk at the last read or save
    gen: number; // the generation of files/ID at that time
    saved: number; // the version of the model at that time
    dirty: boolean;
    stale: boolean; // changed on disk while the tab has changes
  }

  // Monaco and the models are not state: Svelte must not proxy them.
  let m: M | null = null;
  let ed: Ed | null = null;
  const models = new Map<string, Model>();
  const views = new Map<string, ViewState | null>();
  let host = $state<HTMLDivElement>();
  let diffHost = $state<HTMLDivElement>();
  let diffEd: DiffEd | null = null;
  let headModel: Model | null = null;
  let emptyModel: Model | null = null;
  let diffing = $state(false);
  let git = $state<GitStatus>({ repo: false, files: [] });
  let showChanges = $state(false);
  let gitCodes = $derived(codes(git.files));
  let gitDirs = $derived(changedDirs(git.files));
  let gitTimer: ReturnType<typeof setTimeout> | undefined;
  let unbindLsp: (() => void) | undefined;
  let previewPath = $state<string | null>(null);
  let previewSrc = $state("");
  let previewVersion = 0;

  let dirs = $state<Record<string, Entry[]>>({});
  let expanded = $state<Record<string, boolean>>({ ".": true });
  let tabs = $state<Tab[]>([]);
  let current = $state<string | null>(null);
  let error = $state("");
  let notice = $state("");
  let loading = $state(false);
  let conflict = $state<{ path: string; current: string } | null>(null);
  let closing = $state<Tab | null>(null);
  let fc: FileChanges = { gen: 0, reset: 0, paths: {} };
  let treeGen = 0;

  const api = (kind: "file" | "files", path: string) =>
    `/api/v1/repos/${repo.id}/${kind}?path=${encodeURIComponent(path)}`;

  function tab(path: string | null): Tab | undefined {
    return tabs.find((t) => t.path === path);
  }

  async function loadDir(p: string): Promise<void> {
    const r = await fetch(api("files", p));
    if (!r.ok) {
      error = `${p}: ${await errorText(r)}`;
      return;
    }
    const list = (await r.json()) as { entries: Entry[] };
    dirs[p] = list.entries.filter((e) => e.name !== ".git");
  }

  function toggle(p: string): void {
    expanded[p] = !expanded[p];
    if (expanded[p] && !dirs[p]) {
      void loadDir(p);
    }
  }

  async function loadGit(): Promise<void> {
    const r = await fetch(`/api/v1/repos/${repo.id}/git/status`);
    if (r.ok) {
      git = (await r.json()) as GitStatus;
    }
  }

  // A burst of file changes, as from a build, reads the status once.
  function gitSoon(): void {
    clearTimeout(gitTimer);
    gitTimer = setTimeout(() => void loadGit(), 400);
  }

  onMount(() => {
    void loadDir(".");
    void loadGit();
    const off = rt.subscribe(`files/${repo.id}`, (d) => onChanges(d as FileChanges));
    return () => {
      off();
      clearTimeout(gitTimer);
      lsp.closeRepo(repo.id);
      unbindLsp?.();
      ed?.dispose();
      diffEd?.dispose();
      headModel?.dispose();
      emptyModel?.dispose();
      for (const model of models.values()) {
        model.dispose();
      }
    };
  });

  $effect(() => {
    if (active) {
      // A commit changes no file that the watch sees.
      void untrack(() => loadGit());
    }
    if (active && ed) {
      requestAnimationFrame(() => {
        ed?.layout();
        ed?.focus();
      });
    }
  });

  function onChanges(next: FileChanges): void {
    fc = next;
    for (const t of tabs) {
      if (changedSince(t.path, t.gen, fc)) {
        if (t.dirty) {
          t.stale = true;
          t.gen = fc.gen;
        } else {
          void reload(t, false);
        }
      }
    }
    const loaded = Object.keys(dirs).filter((d) => d === "." || expanded[d]);
    for (const d of dirsToRefresh(loaded, treeGen, fc)) {
      void loadDir(d);
    }
    treeGen = fc.gen;
    gitSoon();
    if (previewPath && changedSince(previewPath, previewGen, fc)) {
      void showPreview(previewPath);
    }
    previewGen = fc.gen;
  }

  let previewGen = 0;

  /** Shows the preview of a file beside the editor, from the preview origin. */
  async function showPreview(path: string): Promise<void> {
    try {
      previewVersion++;
      previewSrc = await previewURL(repo.id, path, previewVersion);
      previewPath = path;
    } catch (e) {
      error = `Preview ${path}: ${(e as Error).message}`;
    }
  }

  function togglePreview(): void {
    if (previewPath && previewPath === current) {
      previewPath = null;
    } else if (current) {
      void showPreview(current);
    }
  }

  /** Opens a file: an image in the preview, each other file in a tab. */
  function openEntry(path: string): void {
    if (previewKind(path) === "image") {
      void showPreview(path);
    } else {
      void openFile(path);
    }
  }

  async function monacoReady(): Promise<M> {
    if (!m) {
      loading = true;
      m = await import("./lib/monaco");
      loading = false;
      if (!host) {
        throw new Error("no editor element");
      }
      ed = m.create(host);
      unbindLsp = lsp.bind(
        m.monaco,
        repo.id,
        (text) => {
          notice = text;
        },
        (path, line, col) => void openAt(path, line, col),
      );
      // Ctrl-S and Cmd-S.
      ed.addCommand(m.monaco.KeyMod.CtrlCmd | m.monaco.KeyCode.KeyS, () => void save());
      ed.onDidChangeModelContent(() => {
        const t = tab(current);
        const model = current ? models.get(current) : undefined;
        if (t && model) {
          t.dirty = model.getAlternativeVersionId() !== t.saved;
        }
      });
    }
    return m;
  }

  /** Opens a file, and moves the cursor to line and column if given. */
  export async function openAt(path: string, line?: number, col?: number): Promise<void> {
    await openFile(path);
    if (ed && current === path && line) {
      ed.setPosition({ lineNumber: line, column: col ?? 1 });
      ed.revealLineInCenter(line);
      ed.focus();
    }
  }

  async function openFile(path: string): Promise<void> {
    error = "";
    const mm = await monacoReady();
    if (!models.has(path)) {
      const gen = fc.gen;
      const r = await fetch(api("file", path));
      if (!r.ok) {
        error = `${path}: ${await errorText(r)}`;
        return;
      }
      const f = (await r.json()) as { content: string; hash: string };
      const model = mm.createModel(repo.id, path, f.content);
      lsp.attach(mm.monaco, model);
      models.set(path, model);
      tabs.push({ path, hash: f.hash, gen, saved: model.getAlternativeVersionId(), dirty: false, stale: false });
    }
    show(path);
  }

  function show(path: string): void {
    if (!ed) {
      return;
    }
    if (current && !diffing) {
      views.set(current, ed.saveViewState());
    }
    diffing = false;
    ed.setModel(models.get(path) ?? null);
    const v = views.get(path);
    if (v) {
      ed.restoreViewState(v);
    }
    current = path;
    ed.focus();
  }

  // reload reads the file again. A tab without changes takes the new text
  // as an edit, so Undo goes back to the old text.
  async function reload(t: Tab, force: boolean): Promise<void> {
    const gen = fc.gen;
    const r = await fetch(api("file", t.path));
    const model = models.get(t.path);
    if (!model) {
      return;
    }
    if (!r.ok) {
      t.stale = true;
      t.gen = gen;
      return;
    }
    const f = (await r.json()) as { content: string; hash: string };
    if (f.hash !== t.hash || force) {
      model.pushEditOperations([], [{ range: model.getFullModelRange(), text: f.content }], () => null);
      model.pushStackElement();
    }
    t.hash = f.hash;
    t.saved = model.getAlternativeVersionId();
    t.dirty = false;
    t.stale = false;
    t.gen = gen;
  }

  async function save(base?: string): Promise<void> {
    const t = tab(current);
    const model = current ? models.get(current) : undefined;
    if (!t || !model) {
      return;
    }
    error = "";
    notice = "";
    const version = model.getAlternativeVersionId();
    const gen = fc.gen;
    const r = await send(api("file", t.path), "PUT", { content: model.getValue(), base_hash: base ?? t.hash });
    if (r.status === 409) {
      const b = (await r.json()) as { current?: string };
      conflict = { path: t.path, current: b.current ?? "" };
      return;
    }
    if (!r.ok) {
      error = `Save ${t.path}: ${await errorText(r)}`;
      return;
    }
    const res = (await r.json()) as { hash: string };
    t.hash = res.hash;
    t.saved = version;
    t.dirty = model.getAlternativeVersionId() !== version;
    t.stale = false;
    t.gen = gen;
    notice = `Saved ${t.path}.`;
    gitSoon();
    if (m) {
      lsp.saved(m.monaco, model);
    }
    if (previewPath === t.path) {
      void showPreview(t.path);
    }
  }

  async function resolve(choice: "reload" | "overwrite"): Promise<void> {
    const c = conflict;
    conflict = null;
    const t = c ? tab(c.path) : undefined;
    if (!c || !t) {
      return;
    }
    if (choice === "reload") {
      await reload(t, true);
      notice = `Loaded ${t.path} from disk. Undo brings your text back.`;
    } else {
      show(t.path);
      await save(c.current);
    }
  }

  function close(t: Tab, force = false): void {
    if (t.dirty && !force) {
      closing = t;
      return;
    }
    closing = null;
    const i = tabs.indexOf(t);
    tabs.splice(i, 1);
    models.get(t.path)?.dispose();
    models.delete(t.path);
    views.delete(t.path);
    if (current === t.path) {
      current = null;
      ed?.setModel(null);
      const next = tabs[Math.min(i, tabs.length - 1)];
      if (next) {
        show(next.path);
      }
    }
  }

  /**
   * Shows a file against HEAD side by side. The right side is the model of
   * the tab, so an edit there is an edit of the file, and Ctrl-S saves it.
   */
  async function openDiff(path: string, gone = false): Promise<void> {
    error = "";
    const mm = await monacoReady();
    if (!gone) {
      await openFile(path);
      if (current !== path) {
        return;
      }
    }
    const r = await fetch(`/api/v1/repos/${repo.id}/git/head?path=${encodeURIComponent(path)}`);
    if (!r.ok) {
      error = `Diff ${path}: ${await errorText(r)}`;
      return;
    }
    const h = (await r.json()) as { content: string; new?: boolean };
    if (!diffHost) {
      return;
    }
    if (!diffEd) {
      diffEd = mm.createDiff(diffHost);
      diffEd.getModifiedEditor().addCommand(mm.monaco.KeyMod.CtrlCmd | mm.monaco.KeyCode.KeyS, () => void save());
    }
    const old = headModel;
    headModel = mm.createHeadModel(repo.id, path, h.content);
    let modified = models.get(path);
    if (gone || !modified) {
      emptyModel?.dispose();
      emptyModel = mm.createHeadModel(`${repo.id}.gone`, path, "");
      modified = emptyModel;
    }
    diffEd.setModel({ original: headModel, modified });
    old?.dispose();
    if (current && !diffing) {
      views.set(current, ed?.saveViewState() ?? null);
    }
    diffing = true;
    notice = h.new ? `${path} is not in HEAD.` : gone ? `${path} is removed in the work tree.` : "";
  }

  function toggleDiff(): void {
    if (diffing && current) {
      show(current);
    } else if (current) {
      void openDiff(current);
    }
  }

  function base(path: string): string {
    return path.slice(path.lastIndexOf("/") + 1);
  }
</script>

<svelte:window
  onpointerdown={closeSort}
  onkeydown={(e) => {
    if (e.key === "Escape" && sortOpen) {
      sortOpen = false;
    }
  }}
/>

{#snippet tree(p: string)}
  <ul>
    {#each sortEntries(dirs[p] ?? [], prefs.fileSort) as e (e.name)}
      {@const full = join(p, e.name)}
      <li>
        {#if e.dir}
          <button class="row" onclick={() => toggle(full)} title={full} aria-expanded={!!expanded[full]}>
            <span class="twisty">{#if expanded[full]}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}</span>
            <span class="ic">{#if expanded[full]}<PixelIcon name="folder-open" />{:else}<PixelIcon name="folders" />{/if}</span>
            <span class="label">{e.name}{#if e.symlink}<span class="muted"> →</span>{/if}</span>
            {#if gitDirs.has(full)}<span class="git changed" title="Holds changes">•</span>{/if}
          </button>
          {#if expanded[full]}{@render tree(full)}{/if}
        {:else}
          <button class="row file" class:current={full === current} class:modified={!!gitCodes[full]} onclick={() => openEntry(full)} title={full}>
            <span class="ic"><PixelIcon name="file" /></span>
            <span class="label">{e.name}{#if e.symlink}<span class="muted"> →</span>{/if}</span>
            {#if gitCodes[full]}<span class="git {codeClass(gitCodes[full] ?? '')}">{gitCodes[full]}</span>{/if}
          </button>
        {/if}
      </li>
    {/each}
  </ul>
{/snippet}

<div class="editor" bind:this={editorEl} style:grid-template-columns={explorerOpen ? `${explorerWidth}px 1px 1fr` : "32px 1fr"}>
  {#if !explorerOpen}
    <div class="strip">
      <button class="icon" title="Show the explorer" aria-label="Show the explorer" onclick={() => onexplorer(true)}><PixelIcon name="sidebar-toggle" flip /></button>
      <button class="icon" title="Search in files (Ctrl-Shift-F)" aria-label="Search in files" onclick={onsearch}><PixelIcon name="search" /></button>
    </div>
  {/if}
  <nav class="tree" class:hidden={!explorerOpen} aria-label="Files of {repo.name}">
    <div class="treehead">
      <button class:on={!showChanges} onclick={() => (showChanges = false)}>Files</button>
      {#if git.repo}
        <button class:on={showChanges} onclick={() => (showChanges = true)}>Changes {git.files.length}</button>
      {/if}
      <span class="spacer"></span>
      <button class="icon" title="Search in files (Ctrl-Shift-F)" aria-label="Search in files" onclick={onsearch}><PixelIcon name="search" /></button>
      {#snippet sortIcon(s: FileSort)}
        {#if s === "oldest"}<SortOldest size={14} />{:else if s === "newest"}<SortNewest size={14} />{:else if s === "name-desc"}<SortNameDesc size={14} />{:else}<SortName size={14} />{/if}
      {/snippet}
      <span class="sort">
        <button
          class="icon sortbtn"
          title="Sorted {sortNames[prefs.fileSort]}. Click to sort {sortNames[reverseSort(prefs.fileSort)]}. Hold or right-click for all sort orders."
          aria-label="Sort the files {sortNames[reverseSort(prefs.fileSort)]}"
          aria-haspopup="menu"
          aria-expanded={sortOpen}
          onpointerdown={sortDown}
          onpointerup={sortUp}
          onpointerleave={sortUp}
          onpointercancel={sortUp}
          onclick={sortClick}
          oncontextmenu={(e) => {
            e.preventDefault();
            clearTimeout(sortTimer);
            sortOpen = true;
          }}>{@render sortIcon(prefs.fileSort)}</button>
        {#if sortOpen}
          <div class="sortmenu" role="menu" aria-label="Sort the files">
            {#each fileSorts as s (s)}
              <button role="menuitemradio" aria-checked={prefs.fileSort === s} onclick={() => pickSort(s)}>
                <span class="check">{prefs.fileSort === s ? "✓" : ""}</span>
                {@render sortIcon(s)}
                {sortNames[s].charAt(0).toUpperCase() + sortNames[s].slice(1)}
              </button>
            {/each}
          </div>
        {/if}
      </span>
      <button class="icon" title="Refresh" aria-label="Refresh the files" onclick={refresh}><PixelIcon name="refresh" /></button>
      <button class="icon" title="Collapse all folders" aria-label="Collapse all folders" onclick={collapseAll}><PixelIcon name="collapse-all" /></button>
      <button class="icon" title="Hide the explorer" aria-label="Hide the explorer" onclick={() => onexplorer(false)}><PixelIcon name="sidebar-toggle" /></button>
    </div>
    {#if git.repo && git.branch}<div class="branch muted" title="Branch">{git.branch}</div>{/if}
    {#if showChanges}
      <ul>
        {#each git.files as f (f.path)}
          <li>
            <button class="row" class:current={f.path === current} title={f.orig ? `${f.orig} → ${f.path}` : f.path} onclick={() => openDiff(f.path, f.code === "D")}>
              <span class="git {codeClass(f.code)}">{f.code}</span> {f.path}
            </button>
          </li>
        {:else}
          <li class="muted pad">No change against HEAD.</li>
        {/each}
      </ul>
    {:else}
      {@render tree(".")}
    {/if}
  </nav>
  {#if explorerOpen}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="split" title="Drag to resize" onpointerdown={dragExplorer}></div>
  {/if}
  <section class="main">
    <div class="tabs" role="tablist">
      {#each tabs as t (t.path)}
        <span class="tab" class:on={t.path === current}>
          <button
            role="tab"
            aria-selected={t.path === current}
            class="name"
            title="{t.path}. Middle-click to close."
            onclick={() => show(t.path)}
            onmousedown={(e) => {
              if (e.button === 1) e.preventDefault();
            }}
            onauxclick={(e) => {
              if (e.button !== 1) return;
              e.preventDefault();
              close(t);
            }}
          >
            {base(t.path)}{#if t.dirty}<span class="dot" title="Not saved" aria-label="not saved"> ●</span>{/if}
            {#if t.stale}<span class="warn" title="The file changed on disk"> changed on disk</span>{/if}
          </button>
          <button class="x" aria-label="Close {t.path}" onclick={() => close(t)}>×</button>
        </span>
      {/each}
      <span class="spacer"></span>
      {#if current && previewKind(current) === "markdown"}
        <button class="difft" class:on={previewPath === current} onclick={togglePreview} title="Show the rendered file beside the text">Preview</button>
      {/if}
      {#if current && git.repo}
        <button class="difft" class:on={diffing} onclick={toggleDiff} title="Compare the file with HEAD">{diffing ? "Edit" : "Diff"}</button>
      {/if}
      <button class="icon" title={maximized ? "Restore the layout" : "Maximize the editor"} aria-label={maximized ? "Restore the layout" : "Maximize the editor"} onclick={onmaximize}>
        {#if maximized}<PixelIcon name="panel-restore" />{:else}<PixelIcon name="panel-expand" />{/if}
      </button>
    </div>
    <div class="crumbs" aria-label="Path">
      {#if current}
        {#each current.split("/") as part, i (i)}
          {#if i > 0}<ChevronRight size={12} />{/if}<span class:last={i === current.split("/").length - 1}>{part}</span>
        {/each}
      {/if}
      <span class="spacer"></span>
      {#if loading}<span class="muted">Loading the editor…</span>{/if}
      {#if notice}<span class="ok">{notice}</span>{/if}
      {#if error}<span class="error" role="alert">{error}</span>{/if}
    </div>
    <div class="body">
      <div class="host" class:hidden={diffing} bind:this={host}></div>
      <div class="host" class:hidden={!diffing} bind:this={diffHost}></div>
      {#if previewPath}
        <aside class="preview" aria-label="Preview of {previewPath}">
          <div class="phead">
            <span class="muted" title={previewPath}>Preview: {previewPath}</span>
            <span class="spacer"></span>
            <button class="x" aria-label="Close the preview" onclick={() => (previewPath = null)}>×</button>
          </div>
          <iframe title="Preview of {previewPath}" src={previewSrc} sandbox="" referrerpolicy="no-referrer"></iframe>
        </aside>
      {/if}
    </div>
    {#if tabs.length === 0}
      <div class="empty">
        <svg class="mascot" viewBox="0 0 16 16" width="56" height="56" shape-rendering="crispEdges" aria-hidden="true">
          <path fill="currentColor" d="M6 1h4v1H6z M5 2h6v1H5z M4 3h8v1H4z M3 4h10v1H3z M2 5h2v1H2z M6 5h8v1H6z M1 6h4v1H1z M7 6h8v1H7z M1 7h5v1H1z M8 7h7v1H8z M1 8h4v1H1z M7 8h8v1H7z M1 9h3v1H1z M6 9h3v1H6z M12 9h3v1H12z M1 10h8v1H1z M12 10h3v1H12z M2 11h12v1H2z M3 12h10v1H3z M4 13h2v1H4z M10 13h2v1H10z M4 14h2v1H4z M10 14h2v1H10z" />
        </svg>
        <div class="actions">
          {#if onquickopen}
            <button onclick={onquickopen}><FileSearch size={14} /><span>Open file</span><kbd>{mod}+P</kbd></button>
          {/if}
          <button onclick={onsearch}><TextSearch size={14} /><span>Search the workspace</span><kbd>{mod}+Shift+F</kbd></button>
          {#if git.repo}
            <button onclick={reviewChanges} disabled={git.files.length === 0}><GitCompare size={14} /><span>Review changes</span><span class="count">{git.files.length}</span></button>
          {/if}
          {#if onfocusagent}
            <button class="focusagent" onclick={onfocusagent}><PixelIcon name="agent-focus" /><span>Focus the agent</span></button>
          {/if}
        </div>
        <p class="tip">{mod}+S saves · F1 lists the commands of the editor</p>
      </div>
    {/if}
  </section>
</div>

{#if conflict}
  {@const c = conflict}
  <Confirm
    title="{c.path} changed on disk"
    text={c.current
      ? "A process changed the file after you opened it. Load the file from disk (Undo brings your text back), or overwrite it with your text."
      : "A process removed the file after you opened it. Write your text as a new file?"}
    action={c.current ? "Overwrite" : "Write file"}
    onconfirm={() => resolve("overwrite")}
    oncancel={() => (conflict = null)}
  >
    {#if c.current}
      <p><button onclick={() => resolve("reload")}>Load from disk</button></p>
    {/if}
  </Confirm>
{/if}

{#if closing}
  {@const t = closing}
  <Confirm
    title="Close {t.path}?"
    text="The tab has changes that are not saved. Close discards them."
    action="Discard changes"
    onconfirm={() => close(t, true)}
    oncancel={() => (closing = null)}
  />
{/if}

<style>
  .editor {
    display: grid;
    height: 100%;
    min-height: 0;
    background: var(--bg);
  }
  .strip {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-1);
    padding-top: var(--space-1);
    background: var(--explorer);
    border-right: 1px solid var(--border);
  }
  .tree {
    overflow: auto;
    background: var(--explorer);
    padding-bottom: var(--space-1);
  }
  /* A 1px line with a 7px grab area. */
  .split {
    position: relative;
    z-index: 1;
    cursor: col-resize;
    background: var(--border);
    transition: background-color var(--ease);
  }
  .split::after {
    content: "";
    position: absolute;
    inset: 0 -3px;
  }
  .split:hover {
    background: var(--accent);
  }
  ul {
    list-style: none;
    margin: 0 0 0 15px;
    padding: 0 0 0 4px;
    border-left: 1px solid transparent;
  }
  .tree:hover ul ul {
    border-left-color: var(--border);
  }
  .tree > ul {
    margin-left: var(--space-1);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 4px;
    width: 100%;
    height: 24px;
    padding: 0 var(--space-1);
    border: 0;
    border-radius: 0;
    background: none;
    color: var(--fg);
    text-align: left;
    white-space: nowrap;
  }
  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .ic {
    display: inline-flex;
    color: var(--icon);
  }
  .row.modified .label {
    color: var(--attention);
  }
  .row:hover {
    background: var(--hover);
  }
  .row.current {
    background: var(--selection);
    box-shadow: inset 2px 0 var(--accent);
    color: var(--fg-bright);
  }
  .file {
    padding-left: 22px;
  }
  .twisty {
    display: inline-flex;
    width: 14px;
    color: var(--fg-muted);
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 2px;
    height: 24px;
    padding: 0 var(--space-2) 0 12px;
    font-size: 12px;
    color: var(--fg-muted);
    background: var(--bg);
    white-space: nowrap;
    overflow: hidden;
  }
  .crumbs .last {
    color: var(--fg);
  }
  .main {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    position: relative;
  }
  .tabs {
    display: flex;
    align-items: stretch;
    gap: 0;
    min-height: 34px;
    padding: 0 var(--space-1) 0 0;
    background: var(--chrome);
    border-bottom: 1px solid var(--border);
    overflow-x: auto;
    white-space: nowrap;
  }
  .tab {
    display: inline-flex;
    align-items: center;
    border-right: 1px solid var(--border);
    border-bottom: 2px solid transparent;
    color: var(--fg-muted);
  }
  .tab:hover {
    background: var(--hover);
  }
  .tab.on {
    background: var(--bg);
    border-bottom-color: var(--accent);
  }
  .tabs > .difft,
  .tabs > .icon {
    align-self: center;
  }
  .tab .name {
    color: var(--fg-muted);
  }
  .tab button {
    border: 0;
    background: none;
  }
  .tab.on .name {
    color: var(--fg-bright);
    font-weight: 500;
  }
  .x {
    color: var(--fg-muted);
  }
  .dot {
    color: var(--attention);
  }
  .hidden {
    display: none;
  }
  .treehead {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    align-items: center;
    gap: 0;
    height: 34px;
    padding: 0 var(--space-1);
    background: var(--explorer);
    border-bottom: 1px solid var(--border);
    margin-bottom: var(--space-1);
  }
  .treehead button {
    white-space: nowrap;
    border: 0;
    background: none;
    color: var(--fg-muted);
  }
  .sort {
    position: relative;
  }
  .sortbtn {
    user-select: none;
    -webkit-touch-callout: none;
  }
  .sortmenu {
    position: absolute;
    right: 0;
    top: 100%;
    z-index: 20;
    display: flex;
    flex-direction: column;
    min-width: 170px;
    margin-top: 4px;
    padding: var(--space-1);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 6px 18px rgb(0 0 0 / 40%);
  }
  .treehead .sortmenu button {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    height: 28px;
    text-align: left;
    color: var(--fg);
  }
  .sortmenu button:hover {
    background: var(--hover);
  }
  .check {
    width: 1em;
  }
  .treehead button.on {
    color: var(--fg-bright);
  }
  .branch {
    padding: 0 var(--space-2) var(--space-1);
    font-size: 12px;
  }
  .git {
    margin-left: auto;
    padding-right: var(--space-1);
    font-family: var(--font-code);
    font-size: 12px;
  }
  .git.changed {
    color: var(--attention);
  }
  .git.new {
    color: var(--success);
  }
  .git.gone,
  .git.conflict {
    color: var(--error);
  }
  .difft.on {
    background: var(--selection);
    color: var(--fg-bright);
  }
  .pad {
    padding: var(--space-1) var(--space-2);
  }
  .body {
    flex: 1;
    display: flex;
    min-height: 0;
  }
  .host {
    flex: 1;
    min-height: 0;
    min-width: 0;
  }
  .preview {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
    border-left: 1px solid var(--border);
  }
  .phead {
    display: flex;
    align-items: center;
    padding: 0 var(--space-1) 0 var(--space-2);
    height: var(--row);
    border-bottom: 1px solid var(--border);
  }
  .phead .spacer {
    flex: 1;
  }
  iframe {
    flex: 1;
    border: 0;
    background: var(--bg);
  }
  /* The editor without a file: the mascot and four actions, nothing else. */
  .empty {
    position: absolute;
    inset: 64px 0 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 16px;
    padding: 0 8px;
    overflow: hidden;
    background: var(--bg);
    pointer-events: none;
    container-type: inline-size;
  }
  .empty > * {
    pointer-events: auto;
  }
  .mascot {
    color: color-mix(in srgb, var(--accent) 55%, var(--bg));
  }
  .actions {
    display: flex;
    flex-direction: column;
    gap: 2px;
    width: min(300px, 100%);
  }
  .actions button {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 28px;
    padding: 0 8px;
    border: 0;
    background: none;
    color: var(--fg-muted);
  }
  .actions button:hover:not(:disabled),
  .actions button:focus-visible {
    background: var(--hover);
    color: var(--fg-bright);
  }
  .actions button span:first-of-type {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-align: left;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .actions button :global(svg),
  .actions kbd,
  .count {
    flex-shrink: 0;
  }
  /* A narrow column keeps the names of the actions, not their keys. */
  @container (max-width: 220px) {
    .actions kbd,
    .tip {
      display: none;
    }
  }
  .actions kbd,
  .count {
    font-size: 11px;
  }
  .count {
    min-width: 18px;
    padding: 0 5px;
    border-radius: 9px;
    background: var(--chrome);
    color: var(--fg);
    text-align: center;
  }
  .tip {
    margin: 0;
    text-align: center;
    font-size: 11px;
    color: var(--line-number);
  }
  .spacer {
    flex: 1;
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
  .focusagent:is(:hover, :focus-visible) :global(.pixel) {
    color: var(--claude);
  }
</style>
