<script lang="ts">
  import { rank } from "./lib/fuzzy";

  export interface Item {
    id: string;
    label: string;
    detail?: string;
  }

  interface Props {
    title: string;
    placeholder: string;
    items: Item[];
    empty?: string;
    onpick: (item: Item) => void;
    onclose: () => void;
  }
  let { title, placeholder, items, empty = "No match.", onpick, onclose }: Props = $props();

  let query = $state("");
  let index = $state(0);
  let dlg: HTMLDialogElement;
  let input: HTMLInputElement;
  let shown = $derived(rank(query, items, (i) => i.label, 50));

  $effect(() => {
    dlg.showModal();
    input.focus();
  });

  $effect(() => {
    void query;
    index = 0;
  });

  function key(e: KeyboardEvent): void {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      index = Math.min(index + 1, shown.length - 1);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      index = Math.max(index - 1, 0);
    } else if (e.key === "Enter") {
      e.preventDefault();
      const item = shown[index];
      if (item) {
        onpick(item);
      }
    }
  }
</script>

<!-- Escape closes the dialog. -->
<dialog bind:this={dlg} onclose={onclose} aria-label={title}>
  <input bind:this={input} bind:value={query} {placeholder} onkeydown={key} aria-label={title} spellcheck="false" autocomplete="off" />
  <ul role="listbox">
    {#each shown as item, i (item.id)}
      <li role="option" aria-selected={i === index}>
        <button class:on={i === index} onclick={() => onpick(item)} onmousemove={() => (index = i)}>
          <span>{item.label}</span>
          {#if item.detail}<span class="muted">{item.detail}</span>{/if}
        </button>
      </li>
    {:else}
      <li class="muted none">{empty}</li>
    {/each}
  </ul>
</dialog>

<style>
  dialog {
    width: min(640px, 90vw);
    margin-top: 10vh;
    padding: 0;
    background: var(--chrome);
    color: var(--fg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 40%);
  }
  input {
    width: 100%;
    box-sizing: border-box;
    padding: var(--space-2);
    border: 0;
    border-bottom: 1px solid var(--border);
    border-radius: 0;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: var(--space-1) 0;
    max-height: 50vh;
    overflow-y: auto;
  }
  button {
    display: flex;
    gap: var(--space-2);
    width: 100%;
    padding: 2px var(--space-2);
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
    white-space: nowrap;
  }
  button.on {
    background: var(--selection);
    color: var(--fg-bright);
  }
  .muted {
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .none {
    padding: var(--space-1) var(--space-2);
  }
</style>
