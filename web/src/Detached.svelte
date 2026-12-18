<script lang="ts">
  import { onMount } from "svelte";
  import ChatView from "./ChatView.svelte";
  import { TermSocket } from "./lib/term";
  import type { SessionInfo } from "./lib/types";
  import TermView from "./TermView.svelte";

  interface Props {
    repo: string;
    session: number;
  }
  let { repo, session }: Props = $props();

  let up = $state(false);
  // The kind decides the view; until it is known, nothing attaches.
  let kind = $state("");
  const ts = new TermSocket(`wss://${location.host}/ws/term`, (u) => {
    up = u;
  });

  onMount(() => {
    document.title = `aditor: session ${session}`;
    ts.connect();
    void fetch(`/api/v1/repos/${repo}/sessions`)
      .then((r) => (r.ok ? (r.json() as Promise<SessionInfo[]>) : []))
      .then((list) => {
        kind = list.find((s) => s.id === session)?.kind ?? "shell";
      })
      .catch(() => {
        kind = "shell";
      });
    return () => ts.close();
  });
</script>

<main class="detached">
  {#if kind === "chat"}
    <ChatView sock={ts} {repo} {session} active={true} />
  {:else if kind}
    <TermView sock={ts} {repo} {session} active={true} />
  {/if}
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
