<script lang="ts">
  import Check from "@lucide/svelte/icons/check";
  import Copy from "@lucide/svelte/icons/copy";
  import { highlight, sessionCommands, sessionLines } from "./lib/markdown";

  interface Props {
    code: string;
    lang?: string;
  }
  let { code, lang = "" }: Props = $props();

  // A terminal session shows its prompts and output, and copies only the
  // commands, so a paste into a shell runs them.
  let session = $derived(sessionLines(code, lang));
  let tokens = $derived(session ? [] : highlight(code, lang));
  let copied = $state(false);
  let timer = 0;

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(session ? sessionCommands(session) : code);
      copied = true;
      clearTimeout(timer);
      timer = window.setTimeout(() => (copied = false), 1500);
    } catch {
      copied = false;
    }
  }
</script>

<div class="code">
  <div class="bar">
    <span class="lang">{lang}</span>
    <button class="icon copy" title={copied ? "Copied" : session ? "Copy the commands" : "Copy the code"} aria-label={session ? "Copy the commands" : "Copy the code"} onclick={copy}>
      {#if copied}<Check size={13} />{:else}<Copy size={13} />{/if}
    </button>
  </div>
  {#if session}
    <pre><code>{#each session as line, n (n)}{#if n > 0}{"\n"}{/if}{#if line.output}<span class="out">{line.text}</span>{:else}{#if line.prompt}<span class="prompt" aria-hidden="true">{line.prompt}</span>{/if}{#each highlight(line.text, "sh") as t, i (i)}{#if t.c}<span class="t-{t.c}">{t.v}</span>{:else}{t.v}{/if}{/each}{/if}{/each}</code></pre>
  {:else}
    <pre><code>{#each tokens as t, i (i)}{#if t.c}<span class="t-{t.c}">{t.v}</span>{:else}{t.v}{/if}{/each}</code></pre>
  {/if}
</div>

<style>
  .code {
    position: relative;
    margin: 0 0 12px;
    background: var(--tool-bg);
    border-radius: var(--radius);
    overflow: hidden;
  }
  .code:last-child {
    margin-bottom: 0;
  }
  .bar {
    display: flex;
    align-items: center;
    height: 24px;
    padding: 0 4px 0 10px;
    font-size: 11px;
    color: var(--text-secondary);
  }
  .lang {
    flex: 1;
    font-family: var(--font-code);
  }
  .copy {
    min-width: 22px;
    min-height: 22px;
    opacity: 0.6;
  }
  .code:hover .copy,
  .copy:focus-visible {
    opacity: 1;
  }
  pre {
    margin: 0;
    padding: 0 10px 8px;
    max-height: 480px;
    overflow: auto;
    font: 12.5px / 1.55 var(--font-code);
    white-space: pre;
    color: var(--text-primary);
  }
  /* A selection by hand also skips the prompts. */
  .prompt {
    color: var(--text-secondary);
    user-select: none;
  }
  .out {
    color: var(--text-secondary);
  }
  .t-kw {
    color: var(--fg-bright);
    font-weight: 600;
  }
  .t-str {
    color: var(--success);
  }
  .t-num {
    color: var(--attention);
  }
  .t-com {
    color: var(--comment);
    font-style: italic;
  }
  .t-add {
    color: var(--success);
  }
  .t-del {
    color: var(--error);
  }
  .t-meta {
    color: var(--text-secondary);
  }
</style>
