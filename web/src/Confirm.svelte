<script lang="ts">
  import type { Snippet } from "svelte";

  interface Props {
    title: string;
    text: string;
    action: string;
    onconfirm: () => void;
    oncancel: () => void;
    children?: Snippet;
  }
  let { title, text, action, onconfirm, oncancel, children }: Props = $props();
  let dlg: HTMLDialogElement;

  $effect(() => {
    dlg.showModal();
  });
</script>

<!-- Escape closes the dialog: that is a cancel. Cancel has the focus first. -->
<dialog bind:this={dlg} onclose={oncancel}>
  <h2>{title}</h2>
  <p>{text}</p>
  {@render children?.()}
  <div class="buttons">
    <button onclick={() => dlg.close()}>Cancel</button>
    <button class="danger" onclick={onconfirm}>{action}</button>
  </div>
</dialog>

<style>
  dialog {
    max-width: 440px;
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
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin: var(--space-2) 0;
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
  .danger {
    border-color: var(--accent);
  }
</style>
