<script lang="ts">
  import Bot from "@lucide/svelte/icons/bot";
  import Check from "@lucide/svelte/icons/check";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import CircleX from "@lucide/svelte/icons/circle-x";
  import FilePen from "@lucide/svelte/icons/file-pen";
  import FilePlus from "@lucide/svelte/icons/file-plus";
  import FileText from "@lucide/svelte/icons/file-text";
  import FolderSearch from "@lucide/svelte/icons/folder-search";
  import Globe from "@lucide/svelte/icons/globe";
  import ListTodo from "@lucide/svelte/icons/list-todo";
  import Loader from "@lucide/svelte/icons/loader";
  import MapIcon from "@lucide/svelte/icons/map";
  import Search from "@lucide/svelte/icons/search";
  import Terminal from "@lucide/svelte/icons/terminal";
  import Wrench from "@lucide/svelte/icons/wrench";
  import { msText, type ToolItem, toolLabel, toolSummary } from "./lib/chat";
  import { type FileRef, fileRef } from "./lib/markdown";

  interface Props {
    item: ToolItem;
    cwd?: string;
    onfile?: (f: FileRef) => void;
  }
  let { item, cwd = "", onfile }: Props = $props();

  const icons: Record<string, typeof Terminal> = {
    Bash: Terminal,
    BashOutput: Terminal,
    KillShell: Terminal,
    Read: FileText,
    Write: FilePlus,
    Edit: FilePen,
    MultiEdit: FilePen,
    NotebookEdit: FilePen,
    Glob: FolderSearch,
    Grep: Search,
    WebFetch: Globe,
    WebSearch: Globe,
    Agent: Bot,
    Task: Bot,
    TodoWrite: ListTodo,
    ExitPlanMode: MapIcon,
  };

  let Icon = $derived(icons[item.name] ?? Wrench);
  let root = $derived(cwd.replace(/\/+$/, ""));
  /** The summary with the working directory cut off its paths. */
  let short = $derived.by(() => {
    const s = toolSummary(item.name, item.input);
    return root ? s.split(`${root}/`).join("") : s;
  });
  let file = $derived.by(() => {
    const o = item.input !== null && typeof item.input === "object" ? (item.input as Record<string, unknown>) : {};
    const p = typeof o.file_path === "string" ? o.file_path : typeof o.notebook_path === "string" ? o.notebook_path : "";
    return p ? fileRef(p, cwd) : null;
  });
  let state = $derived(item.result === null ? "running" : item.error ? "failed" : "done");

  function json(v: unknown): string {
    try {
      return JSON.stringify(v, null, 2) ?? "";
    } catch {
      return String(v);
    }
  }
</script>

<details class="tool s-{state}" open={item.error}>
  <summary title={short}>
    <span class="chev"><ChevronRight size={12} /></span>
    <span class="ico"><Icon size={13} /></span>
    <span class="name">{toolLabel(item.name)}</span>
    <span class="cmd">{short === item.name ? "" : short}</span>
    {#if item.ms !== undefined}<span class="meta">{msText(item.ms)}</span>{/if}
    {#if item.exit !== undefined && item.exit !== 0}<span class="meta bad">exit {item.exit}</span>{/if}
    <span class="st" title={state}>
      {#if state === "running"}<span class="spin"><Loader size={12} /></span>{:else if state === "failed"}<CircleX size={12} />{:else}<Check size={12} />{/if}
    </span>
  </summary>
  <div class="body">
    <div class="facts">
      <span>{item.name}</span>
      <span>{state}</span>
      {#if item.ms !== undefined}<span>{msText(item.ms)}</span>{/if}
      {#if item.exit !== undefined}<span>exit code {item.exit}</span>{/if}
      {#if file && onfile}{@const f = file}<button class="open" onclick={() => onfile(f)}>Open {f.path}</button>{/if}
    </div>
    <div class="lbl">Arguments</div>
    <pre>{json(item.input)}</pre>
    {#if item.result !== null}
      <div class="lbl">Output</div>
      <pre class:bad={item.error}>{item.result || "(no output)"}</pre>
    {/if}
  </div>
</details>

<style>
  .tool {
    border-radius: var(--radius);
  }
  summary {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 26px;
    padding: 0 6px;
    border-radius: var(--radius);
    color: var(--text-secondary);
    font-size: 12px;
    cursor: pointer;
    list-style: none;
    user-select: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary:hover {
    background: var(--tool-bg);
  }
  .tool[open] {
    background: var(--tool-bg);
  }
  .chev {
    display: inline-flex;
    flex: none;
    color: var(--text-secondary);
    opacity: 0.6;
    transition: transform var(--ease);
  }
  .tool[open] .chev {
    transform: rotate(90deg);
  }
  .ico {
    display: inline-flex;
    flex: none;
  }
  .name {
    flex: none;
    color: var(--text-primary);
  }
  .cmd {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font: 12px var(--font-code);
  }
  .meta {
    flex: none;
    font-size: 11px;
  }
  .st {
    display: inline-flex;
    flex: none;
  }
  .s-done .st {
    color: var(--success);
  }
  .s-running .st,
  .s-running .ico {
    color: var(--attention);
  }
  .s-failed .st,
  .s-failed .ico,
  .bad {
    color: var(--error);
  }
  .s-failed > summary {
    box-shadow: inset 2px 0 0 var(--error);
  }
  .spin {
    display: inline-flex;
    animation: spin 1.2s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .body {
    padding: 2px 8px 8px 26px;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 12px;
    font-size: 11px;
    color: var(--text-secondary);
  }
  .open {
    min-height: 20px;
    padding: 0 6px;
    font-size: 11px;
    background: var(--interactive-bg);
  }
  .lbl {
    margin-top: 6px;
    font-size: 11px;
    color: var(--text-secondary);
  }
  pre {
    margin: 2px 0 0;
    padding: 6px 8px;
    max-height: 320px;
    overflow: auto;
    background: var(--chat-bg);
    border-radius: 4px;
    font: 12px / 1.5 var(--font-code);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--text-primary);
  }
</style>
