<script lang="ts">
  import { prefs, setTabLabels } from "./lib/prefs.svelte";
  import { type Kind, kinds } from "./lib/types";

  interface Props {
    claudeChat: boolean;
    onclaudechat: (on: boolean) => void;
    plusKind: Kind;
    onpluskind: (k: Kind) => void;
    kindLabel: (k: Kind) => string;
  }
  let { claudeChat, onclaudechat, plusKind, onpluskind, kindLabel }: Props = $props();
</script>

<section class="vp" aria-labelledby="vp-head">
  <h2 id="vp-head">Your settings</h2>
  <p class="muted">These settings apply to all repos. This browser keeps them.</p>
  <label>
    <input type="checkbox" checked={prefs.tabLabels} onchange={(e) => setTabLabels(e.currentTarget.checked)} />
    Show the names of the view tabs
  </label>
  <p class="muted sub">Without the names, the tabs show only their icons. The name of a tab shows when the pointer is on it.</p>
  <label>
    <input type="checkbox" checked={claudeChat} onchange={(e) => onclaudechat(e.currentTarget.checked)} />
    Open Claude as a chat
  </label>
  <p class="muted sub">A chat has messages, tool cards, and permission prompts. Without it, Claude opens in its terminal UI.</p>
  <label>
    The + button starts a
    <select value={plusKind} onchange={(e) => onpluskind(e.currentTarget.value as Kind)}>
      {#each kinds as k (k)}<option value={k}>{kindLabel(k)}</option>{/each}
    </select>
  </label>
</section>

<style>
  .vp {
    padding-bottom: var(--space-2);
    margin-bottom: var(--space-2);
    border-bottom: 1px solid var(--border);
  }
  h2 {
    margin: 0 0 4px;
    font-size: 14px;
    color: var(--fg-bright);
  }
  label {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: var(--space-1);
  }
  p {
    margin: 0;
    font-size: 12px;
  }
  .sub {
    margin-left: 22px;
  }
</style>
