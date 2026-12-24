<script lang="ts">
  import PixelIcon, { type PixelName } from "./PixelIcon.svelte";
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
  import Terminal from "@lucide/svelte/icons/terminal";
  import { errorPreview, msText, type ToolItem, toolHead, toolSummary } from "./lib/chat";
  import { type FileRef, fileRef } from "./lib/markdown";

  interface Props {
    item: ToolItem;
    cwd?: string;
    onfile?: (f: FileRef) => void;
  }
  let { item, cwd = "", onfile }: Props = $props();

  const icons: Record<string, typeof Terminal> = {
    Read: FileText,
    Write: FilePlus,
    Edit: FilePen,
    MultiEdit: FilePen,
    NotebookEdit: FilePen,
    Glob: FolderSearch,
    WebFetch: Globe,
    WebSearch: Globe,
    TodoWrite: ListTodo,
    ExitPlanMode: MapIcon,
  };

  /** The pixel icon of a tool: the generic tool icon unless a lucide icon fits better. */
  const pixel: Record<string, PixelName> = { Agent: "subagent", Task: "subagent", Bash: "command", BashOutput: "command", KillShell: "command", Grep: "search" };
  let px = $derived<PixelName | undefined>(pixel[item.name] ?? (icons[item.name] ? undefined : "tool"));
  let Icon = $derived(icons[item.name]);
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
  let head = $derived(toolHead(item.name, short));
  let phase = $derived(item.result === null ? "running" : item.error ? "failed" : "done");
  let open = $state(false);
  /** The first lines of the error that a collapsed failed row shows. */
  let peek = $derived(phase === "failed" ? errorPreview(item.result ?? "") : null);

  function json(v: unknown): string {
    try {
      return JSON.stringify(v, null, 2) ?? "";
    } catch {
      return String(v);
    }
  }
</script>

<details class="tool s-{phase}" bind:open>
  <summary title={short}>
    {#if head.icon}<span class="ico">{#if px}<span class="sub" class:run={px === "subagent" && phase === "running"}><PixelIcon name={px} /></span>{:else if Icon}<Icon size={13} />{/if}</span>{/if}
    {#if head.label}<span class="name">{head.label}</span>{/if}
    <span class="cmd" class:code={head.code}>{short === item.name ? "" : short}</span>
    {#if item.ms !== undefined}<span class="meta">{msText(item.ms)}</span>{/if}
    {#if item.exit !== undefined && item.exit !== 0}<span class="meta bad">exit {item.exit}</span>{/if}
    {#if phase === "running"}<span class="st spin" title="Running" aria-label="Running"><Loader size={12} /></span>{:else if phase === "failed"}<span class="st" title="Failed" aria-label="Failed"><CircleX size={12} /></span>{/if}
    <span class="chev" aria-hidden="true"><ChevronRight size={12} /></span>
  </summary>
  <div class="body">
    <div class="facts">
      <span>{item.name}</span>
      <span>{phase}</span>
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
{#if peek && peek.text && !open}
  <button class="peek" title="Show all of the output" onclick={() => (open = true)}>{peek.text}{peek.more ? "\n…" : ""}</button>
{/if}

<style>
  /* A collapsed row is a quiet note in the conversation: muted text, no
     state icon when it is done, one chevron at the end. */
  .tool {
    border-radius: var(--radius);
  }
  summary {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 24px;
    padding: 0 6px 0 8px;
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
    margin-left: auto;
    opacity: 0.4;
    transition:
      transform var(--ease),
      opacity var(--ease);
  }
  summary:hover .chev,
  summary:focus-visible .chev,
  .tool[open] .chev {
    opacity: 0.9;
  }
  .tool[open] .chev {
    transform: rotate(90deg);
  }
  .ico {
    display: inline-flex;
    flex: none;
    opacity: 0.8;
  }
  .name {
    flex: none;
  }
  .cmd {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .cmd.code {
    font: 12px var(--font-code);
  }
  .meta {
    flex: none;
    font-size: 11px;
    opacity: 0.8;
  }
  .st {
    display: inline-flex;
    flex: none;
  }
  .s-running .st {
    color: var(--attention);
    opacity: 0.8;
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
    animation: spin 1.2s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .peek {
    display: block;
    width: 100%;
    margin: 0;
    padding: 2px 8px 4px 22px;
    background: none;
    border: none;
    border-radius: var(--radius);
    color: var(--error);
    font: 12px / 1.5 var(--font-code);
    text-align: left;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    cursor: pointer;
    opacity: 0.85;
  }
  .peek:hover {
    background: var(--tool-bg);
    opacity: 1;
  }
  .body {
    padding: 2px 8px 8px;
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
  .sub {
    display: inline-flex;
  }
  .sub.run {
    color: var(--success);
  }
</style>
