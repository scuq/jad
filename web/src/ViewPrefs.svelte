<script lang="ts">
  import { prefs, setTabLabels } from "./lib/prefs.svelte";
</script>

<section class="vp">
  <h3>View of this browser</h3>
  <label>
    <input type="checkbox" checked={prefs.tabLabels} onchange={(e) => setTabLabels(e.currentTarget.checked)} />
    Show the names of the view tabs
  </label>
  <p class="muted">Without the names, the tabs show only their icons. The name of a tab shows when the pointer is on it.</p>
</section>

<style>
  .vp {
    margin-bottom: var(--space-2);
  }
  h3 {
    margin: var(--space-1) 0;
    font-size: 13px;
    color: var(--fg-bright);
  }
  label {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  p {
    margin: 4px 0 0;
    font-size: 12px;
  }
</style>
