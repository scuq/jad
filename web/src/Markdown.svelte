<script lang="ts">
  import CodeBlock from "./CodeBlock.svelte";
  import { type Block, type FileRef, type Inline, parseMarkdown } from "./lib/markdown";

  interface Props {
    text: string;
    /** The working directory of the chat: absolute paths under it are files of the workspace. */
    cwd?: string;
    /** Opens a file of the workspace in the editor. Without it, file names are text. */
    onfile?: (f: FileRef) => void;
  }
  let { text, cwd = "", onfile }: Props = $props();

  let doc = $derived(parseMarkdown(text, cwd));

  function where(f: FileRef): string {
    return `Open ${f.path}${f.line ? ` at line ${f.line}` : ""} in the editor`;
  }
</script>

{#snippet inl(list: Inline[])}{#each list as n, i (i)}{#if n.t === "text"}{n.v}{:else if n.t === "br"}<br />{:else if n.t === "code"}{#if n.file && onfile}{@const f = n.file}<button class="file code" title={where(f)} onclick={() => onfile(f)}>{n.v}</button>{:else}<code>{n.v}</code>{/if}{:else if n.t === "strong"}<strong>{@render inl(n.c)}</strong>{:else if n.t === "em"}<em>{@render inl(n.c)}</em>{:else if n.t === "del"}<del>{@render inl(n.c)}</del>{:else if n.t === "link"}<a href={n.href} target="_blank" rel="noopener noreferrer nofollow" title={n.href}>{@render inl(n.c)}</a>{:else if n.t === "file"}{#if onfile}{@const f = n.ref}<button class="file" title={where(f)} onclick={() => onfile(f)}>{@render inl(n.c)}</button>{:else}{@render inl(n.c)}{/if}{/if}{/each}{/snippet}

{#snippet blocks(list: Block[])}
  {#each list as b, i (i)}
    {#if b.t === "p"}
      <p>{@render inl(b.c)}</p>
    {:else if b.t === "h"}
      <svelte:element this={`h${Math.min(b.level + 2, 6)}`} class="h{b.level}">{@render inl(b.c)}</svelte:element>
    {:else if b.t === "code"}
      <CodeBlock code={b.v} lang={b.lang} />
    {:else if b.t === "list"}
      {#if b.ordered}
        <ol start={b.start}>{#each b.items as it, j (j)}<li>{@render blocks(it)}</li>{/each}</ol>
      {:else}
        <ul>{#each b.items as it, j (j)}<li>{@render blocks(it)}</li>{/each}</ul>
      {/if}
    {:else if b.t === "quote"}
      <blockquote>{@render blocks(b.c)}</blockquote>
    {:else if b.t === "table"}
      <div class="table">
        <table>
          <thead>
            <tr>{#each b.head as c, j (j)}<th style:text-align={b.align[j] || null}>{@render inl(c)}</th>{/each}</tr>
          </thead>
          <tbody>
            {#each b.rows as r, k (k)}
              <tr>{#each r as c, j (j)}<td style:text-align={b.align[j] || null}>{@render inl(c)}</td>{/each}</tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else if b.t === "hr"}
      <hr />
    {/if}
  {/each}
{/snippet}

<div class="md">{@render blocks(doc)}</div>

<style>
  .md {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .md :global(:is(p, ul, ol, blockquote, .table, h3, h4, h5, h6)) {
    margin: 0 0 12px;
  }
  .md :global(:is(p, ul, ol, blockquote, .table, h3, h4, h5, h6):last-child) {
    margin-bottom: 0;
  }
  .md :global(p) {
    white-space: pre-line;
  }
  /* Prose keeps a readable line length; code and tables use the full width. */
  .md > :global(:is(p, ul, ol, blockquote, h3, h4, h5, h6)) {
    max-width: 100ch;
  }
  .md :global(:is(h3, h4, h5, h6)) {
    color: var(--fg-bright);
    line-height: 1.35;
    font-weight: 600;
  }
  .md :global(.h1) {
    font-size: 18px;
  }
  .md :global(.h2) {
    font-size: 16px;
  }
  .md :global(:is(.h3, .h4, .h5, .h6)) {
    font-size: 14px;
  }
  .md :global(:is(h3, h4):not(:first-child)) {
    margin-top: 20px;
  }
  .md :global(strong) {
    color: var(--fg-bright);
    font-weight: 600;
  }
  .md :global(:is(ul, ol)) {
    padding-left: 22px;
  }
  .md :global(li) {
    margin: 2px 0;
  }
  .md :global(li > :is(p, ul, ol)) {
    margin-bottom: 4px;
  }
  .md :global(li::marker) {
    color: var(--text-secondary);
  }
  .md :global(:not(pre) > code),
  .md :global(.file.code) {
    padding: 1px 5px;
    font: 12.5px var(--font-code);
    background: var(--inline-code-bg);
    border-radius: 4px;
    color: var(--fg-bright);
  }
  .md :global(blockquote) {
    padding-left: 12px;
    border-left: 2px solid var(--border);
    color: var(--text-secondary);
  }
  .md :global(hr) {
    margin: 16px 0;
    border: 0;
    border-top: 1px solid var(--border);
  }
  .md :global(a) {
    color: var(--fg-bright);
    text-decoration: underline;
    text-decoration-color: var(--text-secondary);
    text-underline-offset: 2px;
  }
  .md :global(a:hover) {
    text-decoration-color: var(--fg-bright);
  }
  .md :global(.file) {
    display: inline;
    min-height: 0;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    color: var(--fg-bright);
    text-decoration: underline dotted var(--text-secondary);
    text-underline-offset: 2px;
    cursor: pointer;
  }
  .md :global(.file:hover) {
    text-decoration: underline solid var(--fg-bright);
  }
  .md :global(.file.code) {
    text-decoration: none;
    box-shadow: inset 0 -1px 0 var(--text-secondary);
  }
  .md :global(.table) {
    overflow-x: auto;
  }
  .md :global(table) {
    border-collapse: collapse;
    font-size: 13px;
  }
  .md :global(:is(th, td)) {
    padding: 4px 10px;
    border-bottom: 1px solid var(--border);
    text-align: left;
    vertical-align: top;
  }
  .md :global(th) {
    color: var(--fg-bright);
    font-weight: 600;
  }
</style>
