<script lang="ts">
  import ShieldIcon from "@lucide/svelte/icons/shield";
  import X from "@lucide/svelte/icons/x";
  import { errorText, send } from "./lib/auth";
  import { endText, rulePath, ruleScope, target } from "./lib/egress";
  import type { Realtime } from "./lib/realtime";
  import type { EgressRequest, FolderGrant, Grant, Repo, Rule, SecretRequest } from "./lib/types";
  import RequestBar from "./RequestBar.svelte";

  interface Props {
    rt: Realtime;
    repo: Repo | undefined;
    repos: Repo[];
    requests: EgressRequest[];
    secretRequests: SecretRequest[];
    onclose: () => void;
  }
  let { rt, repo, repos, requests, secretRequests, onclose }: Props = $props();

  interface Row {
    key: string;
    kind: string;
    what: string;
    end: { until?: string; until_stop?: boolean };
    url: string;
  }

  // While a request waits, the grants are those of the repo of the oldest
  // request, so the answer has the grants of that repo beside it.
  let asking = $derived.by((): Repo | undefined => {
    const all = [...requests, ...secretRequests].sort((a, b) => a.deadline.localeCompare(b.deadline));
    const first = all[0];
    return first ? repos.find((r) => r.id === first.repo) : undefined;
  });
  let grantRepo = $derived(asking ?? repo);

  let rules = $state<Rule[]>([]);
  let secrets = $state<Grant[]>([]);
  let folders = $state<FolderGrant[]>([]);
  let now = $state(Date.now());
  let error = $state("");
  // The grants with no end need no action: they collapse into one row.
  let showPermanent = $state(false);

  $effect(() => {
    const id = grantRepo?.id;
    rules = [];
    secrets = [];
    folders = [];
    if (!id) {
      return;
    }
    const offs = [
      rt.subscribe(`egress.rules/${id}`, (d) => {
        rules = (d as Rule[]) ?? [];
      }),
      rt.subscribe(`secrets.grants/${id}`, (d) => {
        secrets = (d as Grant[]) ?? [];
      }),
      rt.subscribe(`folders/${id}`, (d) => {
        folders = (d as FolderGrant[]) ?? [];
      }),
    ];
    return () => {
      for (const off of offs) {
        off();
      }
    };
  });

  $effect(() => {
    const t = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(t);
  });

  // The default rules come from egress-default.txt and have no revoke.
  let rows = $derived.by((): Row[] => {
    const id = grantRepo?.id ?? "";
    return [
      ...rules
        .filter((r) => r.source !== "default")
        .map((r) => ({
          key: `e${r.id}`,
          kind: ruleScope(r) === "all" ? "Network, all repos" : "Network",
          what: target(r.host, r.port),
          end: r,
          url: rulePath(id, r),
        })),
      ...secrets.map((g) => ({ key: `s${g.id}`, kind: "Secret", what: g.name, end: g, url: `/api/v1/repos/${id}/secrets/${g.id}` })),
      ...folders.map((g) => ({
        key: `f${g.id}`,
        kind: g.write ? "Folder, read-write" : "Folder, read-only",
        what: g.path,
        end: g,
        url: `/api/v1/repos/${id}/folders/${g.id}`,
      })),
    ];
  });

  let permanent = $derived(rows.filter((r) => !r.end.until && !r.end.until_stop));
  let shown = $derived(showPermanent ? rows : rows.filter((r) => r.end.until || r.end.until_stop));

  async function revoke(r: Row): Promise<void> {
    error = "";
    const resp = await send(r.url, "DELETE");
    if (!resp.ok) {
      error = `Revoke ${r.what}: ${await errorText(resp)}`;
    }
  }
</script>

<section class="drawer" aria-label="Host control">
  <header>
    <ShieldIcon size={16} />
    <strong>HOST CONTROL</strong>
    <span class="muted">The daemon on the host decides. Nothing here runs in a container.</span>
    <span class="spacer"></span>
    <button class="icon" title="Close host control" aria-label="Close host control" onclick={onclose}><X size={16} /></button>
  </header>
  <div class="body">
    <div class="col">
      <h4 class:warn={requests.length + secretRequests.length > 0}>Pending requests, all repos</h4>
      {#if requests.length + secretRequests.length === 0}
        <p class="muted">No request waits.</p>
      {/if}
      <RequestBar {requests} {secretRequests} {repos} />
    </div>
    <div class="col">
      <h4>
        Active grants{grantRepo ? ` of ${grantRepo.name}` : ""}{#if asking && asking.id !== repo?.id}<span class="muted">, the repo of the oldest request</span>{/if}
      </h4>
      {#if rows.length === 0}
        <p class="muted">No grant. The default network rules show in Network.</p>
      {:else}
        <table>
          <tbody>
            {#each shown as r (r.key)}
              <tr>
                <td class="muted">{r.kind}</td>
                <td><code>{r.what}</code></td>
                <td class:warn={!r.end.until && !r.end.until_stop}>{endText(r.end, now)}</td>
                <td class="act"><button onclick={() => revoke(r)}>Revoke</button></td>
              </tr>
            {/each}
            {#if permanent.length > 0}
              <tr>
                <td class="muted" colspan="2">{permanent.length} {permanent.length === 1 ? "grant" : "grants"} with no end{showPermanent ? ", in the list above" : ""}</td>
                <td class="warn">no end</td>
                <td class="act">
                  <button aria-expanded={showPermanent} onclick={() => (showPermanent = !showPermanent)}>{showPermanent ? "Hide" : "Show"}</button>
                </td>
              </tr>
            {/if}
          </tbody>
        </table>
      {/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
    </div>
  </div>
</section>

<style>
  .drawer {
    display: flex;
    flex-direction: column;
    max-height: 40vh;
    min-height: 120px;
    background: var(--surface);
    border-top: 2px solid var(--attention);
  }
  header {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    height: 32px;
    padding: 0 var(--space-1) 0 var(--space-2);
    color: var(--attention);
    background: var(--chrome);
    border-bottom: 1px solid var(--border);
  }
  header strong {
    font-size: 12px;
    letter-spacing: 0.05em;
  }
  header .muted {
    font-size: 12px;
  }
  .body {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-2);
    padding: var(--space-2);
    overflow: auto;
  }
  .col {
    min-width: 0;
  }
  h4 {
    margin: 0 0 var(--space-1);
    font-size: 12px;
    font-weight: 600;
    color: var(--fg-muted);
  }
  p {
    margin: var(--space-1) 0;
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  td {
    padding: 2px var(--space-2);
    height: 28px;
    border-bottom: 1px solid var(--border);
  }
  .act {
    text-align: right;
  }
  code {
    font-family: var(--font-code);
    color: var(--fg-bright);
  }
  .spacer {
    flex: 1;
  }
  .muted {
    color: var(--fg-muted);
  }
  .warn {
    color: var(--attention);
  }
  .error {
    color: var(--error);
  }
</style>
