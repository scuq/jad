<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { remaining, target } from "./lib/egress";
  import { type EgressRequest, lifetimes, type Repo } from "./lib/types";

  interface Props {
    requests: EgressRequest[];
    repos: Repo[];
  }
  let { requests, repos }: Props = $props();

  let now = $state(Date.now());
  let life = $state<Record<string, string>>({});
  let error = $state("");

  $effect(() => {
    const t = setInterval(() => {
      now = Date.now();
    }, 250);
    return () => clearInterval(t);
  });

  function name(id: string): string {
    return repos.find((r) => r.id === id)?.name ?? id;
  }

  async function answer(q: EgressRequest, allow: boolean): Promise<void> {
    error = "";
    const r = await send(`/api/v1/egress/requests/${q.id}`, "POST", {
      allow,
      for: allow ? (life[q.id] ?? "15m") : "",
    });
    if (!r.ok) {
      error = `${target(q.host, q.port)}: ${await errorText(r)}`;
    }
  }
</script>

{#if requests.length > 0 || error}
  <section class="requests" aria-label="Connections that wait for an answer" aria-live="polite">
    {#each requests as q (q.id)}
      <div class="req">
        <strong>{name(q.repo)}</strong>
        <span>asks for</span>
        <code>{target(q.host, q.port)}</code>
        <span class="muted">{q.count} waiting, refused in {remaining(q.deadline, now)} s</span>
        <span class="spacer"></span>
        <select bind:value={life[q.id]} aria-label="Lifetime of the rule">
          {#each lifetimes as l (l)}<option value={l} selected={l === "15m"}>{l}</option>{/each}
        </select>
        <button class="allow" onclick={() => answer(q, true)}>Allow</button>
        <button onclick={() => answer(q, false)}>Deny</button>
      </div>
    {/each}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
{/if}

<style>
  .requests {
    border-bottom: 1px solid var(--attention);
    background: var(--chrome);
  }
  .req {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-1) var(--space-2);
    border-left: 3px solid var(--attention);
  }
  code {
    font-family: var(--font-code);
    color: var(--fg-bright);
  }
  .allow {
    border-color: var(--success);
  }
  .spacer {
    flex: 1;
  }
  .muted {
    color: var(--fg-muted);
  }
  .error {
    margin: 0;
    padding: var(--space-1) var(--space-2);
    color: var(--error);
  }
</style>
