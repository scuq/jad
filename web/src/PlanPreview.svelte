<script lang="ts">
  import { onMount } from "svelte";

  interface Props {
    /** The URL of the rendered plan on the preview origin. */
    src: string;
    /** True while Claude waits for the answer: the dialog then offers it. */
    open: boolean;
    onapprove: () => void;
    onkeep: () => void;
    onclose: () => void;
  }
  let { src, open, onapprove, onkeep, onclose }: Props = $props();

  let dlg: HTMLDialogElement;

  onMount(() => dlg.showModal());
</script>

<!-- Escape closes the dialog and answers nothing. The plan renders on the
     preview origin, in a sandbox without script. -->
<dialog bind:this={dlg} {onclose} aria-labelledby="plan-title">
  <div class="head">
    <h2 id="plan-title">Plan</h2>
    <span class="muted">A temporary preview. It ends after an hour.</span>
    <span class="spacer"></span>
    <button class="x" aria-label="Close the preview" onclick={() => dlg.close()}>×</button>
  </div>
  <iframe title="Preview of the plan" {src} sandbox="" referrerpolicy="no-referrer"></iframe>
  {#if open}
    <div class="row">
      <button class="allow" onclick={() => { onapprove(); dlg.close(); }}>Approve plan</button>
      <button onclick={() => { onkeep(); dlg.close(); }}>Keep planning</button>
    </div>
  {/if}
</dialog>

<style>
  dialog {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    width: min(960px, 94vw);
    height: 88vh;
    color: var(--fg);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-2);
  }
  dialog:not([open]) {
    display: none;
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 50%);
  }
  .head {
    display: flex;
    align-items: baseline;
    gap: var(--space-1);
  }
  h2 {
    margin: 0;
    font-size: 15px;
    color: var(--fg-bright);
  }
  .spacer {
    flex: 1;
  }
  .x {
    border: 0;
    background: none;
    font-size: 18px;
    line-height: 1;
    color: var(--fg-muted);
  }
  .x:hover {
    color: var(--fg-bright);
  }
  iframe {
    flex: 1;
    width: 100%;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: #1a1a1a;
  }
  .row {
    display: flex;
    gap: var(--space-1);
  }
  .allow {
    border-color: var(--accent);
    color: var(--fg-bright);
  }
</style>
