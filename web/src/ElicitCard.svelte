<script lang="ts">
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import PixelIcon from "./PixelIcon.svelte";
  import { type ElicitItem, elicitContent } from "./lib/chat";

  interface Props {
    item: ElicitItem;
    /** Sends the answer. Returns false when the send failed. */
    onanswer: (action: "accept" | "decline" | "cancel", content?: Record<string, unknown>) => Promise<boolean>;
  }
  let { item, onanswer }: Props = $props();

  // By field name: the value as the form holds it.
  let values = $state<Record<string, string>>({});
  let problem = $state("");
  let sending = $state(false);
  const uid = Math.random().toString(36).slice(2);

  let open = $derived(item.answer === "");
  let blocked = $derived(item.fields.some((f) => f.type === "unsupported"));
  let outcome = $derived(
    { accept: "Sent", decline: "Declined", cancel: "Cancelled", gone: "No longer asked", "": "" }[item.answer],
  );

  function value(name: string, initial: string): string {
    return values[name] ?? initial;
  }

  function toggleMulti(name: string, initial: string, v: string): void {
    const cur = value(name, initial).split("\n").filter((x) => x !== "");
    values[name] = (cur.includes(v) ? cur.filter((x) => x !== v) : [...cur, v]).join("\n");
  }

  async function answer(action: "accept" | "decline" | "cancel"): Promise<void> {
    problem = "";
    let content: Record<string, unknown> | undefined;
    if (action === "accept" && item.mode === "form") {
      const c = elicitContent(item.fields, values);
      if (typeof c === "string") {
        problem = c;
        return;
      }
      content = c;
    }
    sending = true;
    try {
      await onanswer(action, content);
    } finally {
      sending = false;
    }
  }
</script>

{#if open}
  <section class="e open" aria-label="Request of the MCP server {item.server}">
    <div class="eh">
      <span class="ico"><PixelIcon name="mcp" /></span>
      <strong>{item.server}</strong>
      <span class="meta">asks for input</span>
    </div>
    {#if item.message}<p class="msg">{item.message}</p>{/if}
    {#if item.mode === "url"}
      {#if item.url.startsWith("https://")}
        <p><a href={item.url} target="_blank" rel="noopener noreferrer">Open the page of the server</a>, then click Done.</p>
      {:else}
        <p class="meta">The server sent no https address.</p>
      {/if}
    {:else}
      {#each item.fields as f (f.name)}
        <div class="field">
          <label for="e-{uid}-{f.name}">{f.title}{#if f.required}<span class="req" title="Necessary">*</span>{/if}</label>
          {#if f.description}<div class="desc">{f.description}</div>{/if}
          {#if f.type === "boolean"}
            <input
              id="e-{uid}-{f.name}"
              type="checkbox"
              checked={value(f.name, f.initial) === "true"}
              onchange={(e) => (values[f.name] = e.currentTarget.checked ? "true" : "false")}
            />
          {:else if f.type === "enum"}
            <select id="e-{uid}-{f.name}" value={value(f.name, f.initial)} onchange={(e) => (values[f.name] = e.currentTarget.value)}>
              <option value="">Select</option>
              {#each f.options as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
            </select>
          {:else if f.type === "multi"}
            <div id="e-{uid}-{f.name}" class="multi">
              {#each f.options as o (o.value)}
                <label class="opt">
                  <input
                    type="checkbox"
                    checked={value(f.name, f.initial).split("\n").includes(o.value)}
                    onchange={() => toggleMulti(f.name, f.initial, o.value)}
                  />{o.label}
                </label>
              {/each}
            </div>
          {:else if f.type === "unsupported"}
            <div class="meta">This form cannot show this field.</div>
          {:else}
            <input
              id="e-{uid}-{f.name}"
              type={f.type === "string" ? "text" : "number"}
              step={f.type === "integer" ? 1 : "any"}
              value={value(f.name, f.initial)}
              oninput={(e) => (values[f.name] = e.currentTarget.value)}
            />
          {/if}
        </div>
      {/each}
    {/if}
    {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
    <div class="row">
      <button class="allow" disabled={sending || blocked} onclick={() => answer("accept")}>
        {item.mode === "url" ? "Done" : "Send"}
      </button>
      <button disabled={sending} onclick={() => answer("decline")}>Decline</button>
      <button disabled={sending} onclick={() => answer("cancel")}>Cancel</button>
    </div>
  </section>
{:else}
  <details class="e done">
    <summary>
      <span class="chev"><ChevronRight size={12} /></span>
      <span class="ico"><PixelIcon name="mcp" /></span>
      <span class="sq">{item.server}: {item.message || "asked for input"}</span>
      <span class="sa">{outcome}</span>
    </summary>
    <div class="body">
      {#each item.fields as f (f.name)}<div>{f.title}</div>{/each}
    </div>
  </details>
{/if}

<style>
  .e.open {
    padding: 10px 12px;
    background: var(--tool-bg);
    border-radius: var(--radius);
    box-shadow: inset 2px 0 0 var(--attention);
  }
  .eh {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .ico {
    color: var(--attention);
    align-self: center;
    display: inline-flex;
  }
  .msg {
    margin: 8px 0;
    color: var(--fg-bright);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: 0 0 10px;
  }
  .field label {
    color: var(--fg);
  }
  .field input[type="checkbox"] {
    align-self: flex-start;
  }
  .req {
    color: var(--attention);
    margin-left: 2px;
  }
  .desc,
  .meta {
    color: var(--fg-muted);
  }
  .multi {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
  }
  .opt {
    display: inline-flex;
    gap: 6px;
    align-items: center;
  }
  input[type="text"],
  input[type="number"],
  select {
    font: inherit;
    color: var(--fg);
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 3px 6px;
    max-width: 420px;
  }
  a {
    color: var(--claude);
  }
  .problem {
    color: var(--error);
  }
  .row {
    display: flex;
    gap: 8px;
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
  button.allow {
    border-color: var(--attention);
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .e.done summary {
    display: flex;
    gap: 6px;
    align-items: center;
    cursor: pointer;
    color: var(--fg-muted);
    list-style: none;
  }
  .e.done summary::-webkit-details-marker {
    display: none;
  }
  .e.done[open] .chev {
    transform: rotate(90deg);
  }
  .sq {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sa {
    margin-left: auto;
    flex: none;
  }
  .body {
    padding: 4px 0 4px 32px;
    color: var(--fg-muted);
  }
</style>
