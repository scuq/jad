<script lang="ts">
  import { errorText, send } from "./lib/auth";
  import { remaining, target } from "./lib/egress";
  import { type EgressRequest, lifetimes, type Repo, type SecretRequest } from "./lib/types";

  interface Props {
    requests: EgressRequest[];
    secretRequests: SecretRequest[];
    repos: Repo[];
  }
  let { requests, secretRequests, repos }: Props = $props();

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

  async function answerSecret(q: SecretRequest, allow: boolean): Promise<void> {
    error = "";
    const r = await send(`/api/v1/secrets/requests/${q.id}`, "POST", {
      allow,
      for: allow ? (life[q.id] ?? "15m") : "",
    });
    if (!r.ok) {
      error = `${q.name}: ${await errorText(r)}`;
    }
  }

  // all allows with a rule for all repos (ADR-027): the waiting requests of
  // the other repos for the same target continue too.
  async function answer(q: EgressRequest, allow: boolean, all = false): Promise<void> {
    error = "";
    const r = await send(`/api/v1/egress/requests/${q.id}`, "POST", {
      allow,
      all,
      for: allow ? (life[q.id] ?? "15m") : "",
    });
    if (!r.ok) {
      error = `${target(q.host, q.port)}: ${await errorText(r)}`;
    }
  }
</script>

{#if requests.length > 0 || secretRequests.length > 0 || error}
  <section class="requests" aria-label="Requests that wait for an answer" aria-live="polite">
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
        <button class="allow" title="A rule for {name(q.repo)} only" onclick={() => answer(q, true)}>Allow</button>
        <button
          disabled={life[q.id] === "stop"}
          title={life[q.id] === "stop" ? "A rule for all repos has no stop: select another lifetime" : `A rule for each repo: ${target(q.host, q.port)} then needs no answer in any repo`}
          onclick={() => answer(q, true, true)}>Allow all repos</button>
        <button onclick={() => answer(q, false)}>Deny</button>
      </div>
    {/each}
    {#each secretRequests as q (q.id)}
      <div class="req">
        <strong>{name(q.repo)}</strong>
        <span>asks for the secret</span>
        <code>{q.name}</code>
        {#if !q.known}<span class="error-text">not in the store: add it in Secrets first</span>{/if}
        <span class="muted">{q.count} waiting, refused in {remaining(q.deadline, now)} s</span>
        <span class="spacer"></span>
        <select bind:value={life[q.id]} aria-label="Lifetime of the grant">
          {#each lifetimes as l (l)}<option value={l} selected={l === "15m"}>{l}</option>{/each}
        </select>
        <button class="allow" disabled={!q.known} onclick={() => answerSecret(q, true)}>Allow</button>
        <button onclick={() => answerSecret(q, false)}>Deny</button>
      </div>
    {/each}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
{/if}

<style>
  .req {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-1) var(--space-2);
    margin-bottom: var(--space-1);
    background: var(--chrome);
    border-left: 2px solid var(--attention);
  }
  code {
    font-family: var(--font-code);
    color: var(--fg-bright);
  }
  .allow {
    border-color: var(--attention);
    color: var(--fg-bright);
  }
  .spacer {
    flex: 1;
  }
  .muted {
    color: var(--fg-muted);
  }
  .error-text {
    color: var(--error);
  }
  .error {
    margin: 0;
    padding: var(--space-1) var(--space-2);
    color: var(--error);
  }
</style>
