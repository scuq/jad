<script lang="ts">
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import CircleHelp from "@lucide/svelte/icons/circle-question-mark";
  import { answerText, type PermItem, questionsOf, recommended } from "./lib/chat";

  interface Props {
    /** The permission request of the question; null for a past question without one. */
    item: PermItem | null;
    /** The input of the AskUserQuestion call. */
    input: unknown;
    /** The tool result that Claude got, or null. */
    result?: string | null;
    /** Sends the answers. Returns false when the send failed. */
    onanswer?: (answers: Record<string, string>) => Promise<boolean>;
    /** Tells Claude that the user did not answer. */
    onskip?: () => void;
  }
  let { item, input, result = null, onanswer, onskip }: Props = $props();

  let questions = $derived(questionsOf(input));
  let open = $derived(item !== null && item.answer === "");
  // By question index: the picked labels, the own text and the option whose preview shows.
  let picked = $state<string[][]>([]);
  let other = $state<string[]>([]);
  let shown = $state<number[]>([]);
  let sending = $state(false);
  const uid = Math.random().toString(36).slice(2);

  function pickedOf(i: number): string[] {
    return picked[i] ?? [];
  }

  function toggle(i: number, label: string, multi: boolean): void {
    const cur = pickedOf(i);
    picked[i] = multi ? (cur.includes(label) ? cur.filter((l) => l !== label) : [...cur, label]) : [label];
    if (!multi) {
      other[i] = "";
    }
  }

  function typed(i: number, v: string, multi: boolean): void {
    other[i] = v;
    // A single choice is either an option or the own text.
    if (!multi && v.trim()) {
      picked[i] = [];
    }
  }

  let answers = $derived(
    Object.fromEntries(questions.map((q, i) => [q.question, answerText(q, pickedOf(i), other[i] ?? "")])),
  );
  let complete = $derived(questions.length > 0 && Object.values(answers).every((a) => a !== ""));

  async function submit(): Promise<void> {
    if (!complete || sending || !onanswer) {
      return;
    }
    sending = true;
    try {
      await onanswer(answers);
    } finally {
      sending = false;
    }
  }

  /** The answer that the summary shows for question i. */
  function given(q: string): string {
    return item?.answers?.[q] ?? "";
  }

  let outcome = $derived(
    item?.answer === "deny"
      ? "Skipped"
      : item?.answer === "gone"
        ? "No longer asked"
        : item?.answers
          ? ""
          : result !== null
            ? "Answered"
            : "Not answered",
  );
  let first = $derived(questions[0]?.question ?? "Claude asked a question.");
</script>

{#if open}
  <section class="q open" aria-label="Question of Claude">
    {#each questions as q, i (i)}
      {@const multi = q.multiSelect}
      {@const withPreview = q.options.some((o) => o.preview)}
      <fieldset>
        <legend>
          <span class="ico"><CircleHelp size={14} /></span>
          <span class="text">{q.question}</span>
          {#if q.header}<span class="tag">{q.header}</span>{/if}
        </legend>
        {#if multi}<div class="hint">Pick one or more</div>{/if}
        <div class:split={withPreview}>
          <div class="options">
            {#each q.options as o, j (j)}
              {@const r = recommended(o.label)}
              <label class="opt" class:on={pickedOf(i).includes(o.label)} onmouseenter={() => (shown[i] = j)}>
                <input
                  type={multi ? "checkbox" : "radio"}
                  name="q-{uid}-{i}"
                  checked={pickedOf(i).includes(o.label)}
                  onchange={() => toggle(i, o.label, multi)}
                  onfocus={() => (shown[i] = j)}
                />
                <span class="otext">
                  <span class="label">{r.text}{#if r.rec}<span class="rec">Recommended</span>{/if}</span>
                  {#if o.description}<span class="desc">{o.description}</span>{/if}
                </span>
              </label>
            {/each}
            <label class="opt other">
              <span class="label">Other</span>
              <input
                type="text"
                placeholder="Type your own answer"
                value={other[i] ?? ""}
                oninput={(e) => typed(i, e.currentTarget.value, multi)}
                onkeydown={(e) => {
                  if (e.key === "Enter" && !e.isComposing) {
                    e.preventDefault();
                    void submit();
                  }
                }}
              />
            </label>
          </div>
          {#if withPreview}
            {@const p = q.options[shown[i] ?? 0]?.preview ?? ""}
            <pre class="preview" aria-label="Preview of the option">{p || "No preview for this option."}</pre>
          {/if}
        </div>
      </fieldset>
    {/each}
    {#if questions.length === 0}
      <p class="hint">The request has no questions that can be shown.</p>
    {/if}
    <div class="row">
      <button class="allow" disabled={!complete || sending} onclick={submit} title={complete ? "" : "Answer each question first"}>Answer</button>
      <button disabled={sending} onclick={() => onskip?.()}>Skip</button>
    </div>
  </section>
{:else}
  <details class="q done">
    <summary>
      <span class="chev"><ChevronRight size={12} /></span>
      <span class="ico"><CircleHelp size={13} /></span>
      <span class="sq">{first}{questions.length > 1 ? ` (+${questions.length - 1})` : ""}</span>
      {#if questions.length === 1 && given(first)}
        <span class="arrow">→</span><span class="sa">{given(first)}</span>
      {:else if outcome}
        <span class="sa muted">{outcome}</span>
      {/if}
    </summary>
    <div class="body">
      {#each questions as q, i (i)}
        <div class="past">
          <div class="text">{q.question}</div>
          <ul>
            {#each q.options as o, j (j)}
              {@const r = recommended(o.label)}
              {@const chosen = given(q.question).split(", ").includes(o.label)}
              <li class:chosen>{r.text}{#if r.rec}<span class="rec">Recommended</span>{/if}</li>
            {/each}
          </ul>
          {#if given(q.question)}<div class="ans">Answer: {given(q.question)}</div>{/if}
        </div>
      {/each}
      {#if result}
        <div class="lbl">Sent to Claude</div>
        <pre>{result}</pre>
      {/if}
    </div>
  </details>
{/if}

<style>
  .q.open {
    padding: 10px 12px;
    background: var(--tool-bg);
    border-radius: var(--radius);
    box-shadow: inset 2px 0 0 var(--attention);
  }
  fieldset {
    margin: 0 0 12px;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  legend {
    display: flex;
    align-items: baseline;
    gap: 8px;
    padding: 0;
    margin-bottom: 8px;
    width: 100%;
  }
  .ico {
    display: inline-flex;
    flex: none;
    align-self: center;
    color: var(--attention);
  }
  .text {
    flex: 1;
    min-width: 0;
    color: var(--fg-bright);
    font-weight: 500;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  .tag {
    flex: none;
    font-size: 11px;
    color: var(--text-secondary);
  }
  .hint {
    margin: -4px 0 6px;
    font-size: 11px;
    color: var(--text-secondary);
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 8px;
  }
  .options {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .opt {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    padding: 6px 8px;
    border-radius: 4px;
    cursor: pointer;
  }
  .opt:hover,
  .opt:focus-within {
    background: var(--interactive-bg);
  }
  .opt.on {
    background: var(--interactive-bg);
    box-shadow: inset 2px 0 0 var(--fg-bright);
  }
  .opt input[type="radio"],
  .opt input[type="checkbox"] {
    margin-top: 4px;
    min-height: 0;
    accent-color: var(--fg-bright);
  }
  .otext {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .label {
    color: var(--text-primary);
  }
  .rec {
    margin-left: 8px;
    padding: 0 5px;
    border-radius: 4px;
    font-size: 11px;
    color: var(--success);
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--success) 50%, transparent);
  }
  .desc {
    color: var(--text-secondary);
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .other {
    align-items: center;
    cursor: text;
  }
  .other .label {
    color: var(--text-secondary);
  }
  .other input {
    flex: 1;
    min-width: 0;
    background: var(--chat-bg);
  }
  .preview,
  pre {
    margin: 0;
    padding: 6px 8px;
    max-height: 320px;
    overflow: auto;
    background: var(--chat-bg);
    border-radius: 4px;
    font: 12px / 1.5 var(--font-code);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .row {
    display: flex;
    gap: var(--space-1);
  }
  .allow {
    border-color: var(--accent);
    color: var(--fg-bright);
  }
  .done summary {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 26px;
    padding: 0 6px;
    border-radius: var(--radius);
    font-size: 12px;
    color: var(--text-secondary);
    cursor: pointer;
    list-style: none;
  }
  .done summary::-webkit-details-marker {
    display: none;
  }
  .done summary:hover,
  .done[open] {
    background: var(--tool-bg);
    border-radius: var(--radius);
  }
  .done .ico {
    color: var(--text-secondary);
  }
  .chev {
    display: inline-flex;
    opacity: 0.6;
    transition: transform var(--ease);
  }
  .done[open] .chev {
    transform: rotate(90deg);
  }
  .sq {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-primary);
  }
  .arrow {
    flex: none;
  }
  .sa {
    flex: none;
    max-width: 40%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-bright);
  }
  .sa.muted {
    color: var(--text-secondary);
  }
  .body {
    padding: 4px 8px 8px 26px;
  }
  .past {
    margin-bottom: 8px;
  }
  .past .text {
    font-size: 13px;
  }
  .past ul {
    margin: 4px 0;
    padding-left: 18px;
    font-size: 12px;
    color: var(--text-secondary);
  }
  .past li.chosen {
    color: var(--fg-bright);
  }
  .past li.chosen::marker {
    content: "✓ ";
    color: var(--success);
  }
  .ans,
  .lbl {
    font-size: 11px;
    color: var(--text-secondary);
  }
</style>
