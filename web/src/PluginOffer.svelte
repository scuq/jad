<script lang="ts">
  import PixelIcon from "./PixelIcon.svelte";
  import type { PluginOffer } from "./lib/chat";

  interface Props {
    offer: PluginOffer;
    /** The last install of this plugin: installing, installed or failed; "" for none. */
    status: string;
    error: string;
    oninstall: () => void;
    /** never: do not offer this plugin again for the repo. */
    ondismiss: (never: boolean) => void;
  }
  let { offer, status, error, oninstall, ondismiss }: Props = $props();
</script>

<section class="offer" aria-label="Plugin offer">
  <span class="ico" class:busy={status === "installing"} aria-hidden="true"><PixelIcon name="plugin" /></span>
  <div class="text">
    <div>
      Install the plugin <strong>{offer.name}</strong>? Claude then gets the diagnostics and the code navigation of the
      language server for {offer.language}.
    </div>
    {#if offer.description}<div class="meta">{offer.description}</div>{/if}
    {#if status === "failed"}<div class="err" role="alert">The install failed: {error}</div>{/if}
  </div>
  <div class="row">
    <button class="go" disabled={status === "installing"} onclick={oninstall}>
      {status === "installing" ? "Installing…" : status === "failed" ? "Try again" : "Install"}
    </button>
    <button disabled={status === "installing"} onclick={() => ondismiss(false)}>Not now</button>
    <button disabled={status === "installing"} onclick={() => ondismiss(true)}>Never for this repo</button>
  </div>
</section>

<style>
  .offer {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    flex-wrap: wrap;
    margin: 0 0 10px;
    padding: 8px 10px;
    background: var(--tool-bg);
    border-radius: var(--radius);
  }
  .ico {
    color: var(--claude);
    display: inline-flex;
    padding-top: 2px;
  }
  .text {
    flex: 1;
    min-width: 200px;
  }
  .meta {
    color: var(--fg-muted);
  }
  .err {
    color: var(--error);
  }
  .row {
    display: flex;
    gap: 6px;
  }
  button {
    font: inherit;
    color: var(--fg);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-height: 26px;
    padding: 0 10px;
    cursor: pointer;
  }
  button.go {
    border-color: var(--border);
    color: var(--fg-bright);
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .ico.busy {
    color: var(--attention);
  }
</style>
