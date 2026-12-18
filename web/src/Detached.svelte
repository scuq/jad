<script lang="ts">
  import { onMount } from "svelte";
  import { TermSocket } from "./lib/term";
  import TermView from "./TermView.svelte";

  interface Props {
    repo: string;
    session: number;
  }
  let { repo, session }: Props = $props();

  let up = $state(false);
  const ts = new TermSocket(`wss://${location.host}/ws/term`, (u) => {
    up = u;
  });

  onMount(() => {
    document.title = `aditor: session ${session}`;
    ts.connect();
    return () => ts.close();
  });
</script>

<main class="detached">
  <TermView sock={ts} {repo} {session} active={true} />
  {#if !up}<p class="warn">The terminal connection is down. It connects again by itself.</p>{/if}
</main>

<style>
  .detached {
    display: flex;
    flex-direction: column;
    height: 100dvh;
    background: var(--terminal-bg);
  }
  .warn {
    margin: 0;
    padding: var(--space-1) var(--space-2);
    color: var(--attention);
    background: var(--chrome);
  }
</style>
