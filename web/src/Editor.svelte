<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Confirm from "./Confirm.svelte";
  import { errorText, send } from "./lib/auth";
  import { changedSince, dirsToRefresh, type FileChanges, join } from "./lib/editor";
  import { changedDirs, codeClass, codes, type GitStatus } from "./lib/git";
  import * as lsp from "./lib/lsp";
  import { previewKind, previewURL } from "./lib/preview";
  import type { Realtime } from "./lib/realtime";
  import type { Repo } from "./lib/types";

  type M = typeof import("./lib/monaco");
  type Model = import("monaco-editor/editor/editor.api.js").editor.ITextModel;
  type Ed = import("monaco-editor/editor/editor.api.js").editor.IStandaloneCodeEditor;
  type DiffEd = import("monaco-editor/editor/editor.api.js").editor.IStandaloneDiffEditor;
  type ViewState = import("monaco-editor/editor/editor.api.js").editor.ICodeEditorViewState;

  interface Props {
    rt: Realtime;
    repo: Repo;
    active: boolean;
  }
  let { rt, repo, active }: Props = $props();

  interface Entry {
    name: string;
    dir?: boolean;
    size: number;
    symlink?: boolean;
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

{#snippet tree(p: string)}
  <ul>
    {#each dirs[p] ?? [] as e (e.name)}
      {@const full = join(p, e.name)}
      <li>
        {#if e.dir}
          <button class="row" onclick={() => toggle(full)} title={full}>
            <span class="twisty">{expanded[full] ? "▾" : "▸"}</span>{e.name}{#if e.symlink}<span class="muted"> →</span>{/if}
            {#if gitDirs.has(full)}<span class="git changed" title="Holds changes">•</span>{/if}
          </button>
          {#if expanded[full]}{@render tree(full)}{/if}
        {:else}
          <button class="row file" class:current={full === current} onclick={() => openEntry(full)} title={full}>
            {e.name}{#if e.symlink}<span class="muted"> →</span>{/if}
            {#if gitCodes[full]}<span class="git {codeClass(gitCodes[full] ?? '')}">{gitCodes[full]}</span>{/if}
          </button>
        {/if}
      </li>
    {/each}
  </ul>
{/snippet}

<div class="editor">
  <nav class="tree" aria-label="Files of {repo.name}">
    <div class="treehead">
      <button class:on={!showChanges} onclick={() => (showChanges = false)}>Files</button>
      {#if git.repo}
        <button class:on={showChanges} onclick={() => (showChanges = true)}>Changes {git.files.length}</button>
        <span class="muted branch" title="Branch">{git.branch}</span>
      {/if}
    </div>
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
  <section class="main">
    <div class="tabs" role="tablist">
      {#each tabs as t (t.path)}
        <span class="tab" class:on={t.path === current}>
          <button role="tab" aria-selected={t.path === current} class="name" title={t.path} onclick={() => show(t.path)}>
            {base(t.path)}{#if t.dirty}<span class="dot" title="Not saved"> ●</span>{/if}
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
      <p class="muted hint">Select a file. Ctrl-S saves. F1 lists the commands of the editor.</p>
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
    grid-template-columns: 240px 1fr;
    height: 100%;
    min-height: 0;
  }
  .tree {
    overflow: auto;
    border-right: 1px solid var(--border);
    background: var(--surface);
    padding: var(--space-1) 0;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0 0 0 12px;
  }
  .tree > ul {
    padding-left: var(--space-1);
  }
  .row {
    display: block;
    width: 100%;
    min-height: 22px;
    padding: 0 var(--space-1);
    border: 0;
    border-radius: 0;
    background: none;
    color: var(--fg);
    text-align: left;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .row:hover {
    background: var(--active-line);
  }
  .row.current {
    background: var(--selection);
    box-shadow: inset 2px 0 var(--accent);
    color: var(--fg-bright);
  }
  .file {
    padding-left: 18px;
  }
  .twisty {
    display: inline-block;
    width: 14px;
    color: var(--fg-muted);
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
    align-items: center;
    gap: 2px;
    min-height: 32px;
    padding: 0 var(--space-2);
    background: var(--surface);
    border-bottom: 1px solid var(--border);
    overflow-x: auto;
    white-space: nowrap;
  }
  .tab {
    display: inline-flex;
    align-items: center;
    border: 1px solid transparent;
    border-radius: var(--radius);
  }
  .tab.on {
    background: var(--terminal-bg);
    border-radius: 0;
    border-bottom-color: var(--accent);
  }
  .tab button {
    border: 0;
    background: none;
  }
  .tab.on .name {
    color: var(--fg-bright);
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
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 0 var(--space-1) var(--space-1);
    border-bottom: 1px solid var(--border);
    margin-bottom: var(--space-1);
  }
  .treehead button {
    border: 0;
    background: none;
    color: var(--fg-muted);
  }
  .treehead button.on {
    color: var(--fg-bright);
  }
  .branch {
    margin-left: auto;
    font-size: 12px;
  }
  .git {
    float: right;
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
  .hint {
    position: absolute;
    top: 48px;
    left: var(--space-2);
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
</style>
