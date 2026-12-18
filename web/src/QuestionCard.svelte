<script lang="ts">
  import { answerText, type PermItem, questionsOf } from "./lib/chat";

  interface Props {
    item: PermItem;
    /** Sends the answers. Returns false when the send failed. */
    onanswer: (answers: Record<string, string>) => Promise<boolean>;
    /** Tells Claude that the user did not answer. */
    onskip: () => void;
  }
  let { item, onanswer, onskip }: Props = $props();

  let questions = $derived(questionsOf(item.input));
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
    if (!complete || sending) {
      return;
    }
    sending = true;
    try {
      await onanswer(answers);
    } finally {
      sending = false;
    }
  }
</script>

<div class="perm" class:open={item.answer === ""}>
  <div><strong>Question</strong>: Claude asks {questions.length === 1 ? "a question" : `${questions.length} questions`}.</div>
  {#if item.answer === ""}
    {#each questions as q, i (i)}
      {@const multi = q.multiSelect}
      {@const withPreview = q.options.some((o) => o.preview)}
      <fieldset>
        <legend>
          {#if q.header}<span class="chip">{q.header}</span>{/if}
          <span class="q">{q.question}</span>
          {#if multi}<span class="muted">(pick one or more)</span>{/if}
        </legend>
        <div class:split={withPreview}>
          <div class="options">
            {#each q.options as o, j (j)}
              <label class="opt" class:on={pickedOf(i).includes(o.label)} onmouseenter={() => (shown[i] = j)}>
                <input
                  type={multi ? "checkbox" : "radio"}
                  name="q-{uid}-{i}"
                  checked={pickedOf(i).includes(o.label)}
                  onchange={() => toggle(i, o.label, multi)}
                  onfocus={() => (shown[i] = j)}
                />
                <span>
                  <span class="label">{o.label}</span>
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
      <p class="muted">The request has no questions that can be shown.</p>
    {/if}
    <div class="row">
      <button class="allow" disabled={!complete || sending} onclick={submit} title={complete ? "" : "Answer each question first"}>Answer</button>
      <button disabled={sending} onclick={onskip}>Skip</button>
    </div>
  {:else if item.answer === "allow" && item.answers}
    <dl>
      {#each Object.entries(item.answers) as [q, a] (q)}
        <dt>{q}</dt>
        <dd>{a}</dd>
      {/each}
    </dl>
  {:else}
    <div class="muted">{item.answer === "deny" ? "Skipped" : "Answered"}</div>
  {/if}
</div>

<style>
  .perm {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 6px 10px;
    background: var(--chrome);
  }
  .perm.open {
    border-color: var(--attention);
  }
  fieldset {
    margin: 8px 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  legend {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 6px;
    padding: 0;
    margin-bottom: 4px;
  }
  .chip {
    padding: 0 6px;
    border: 1px solid var(--border);
    border-radius: 9px;
    font-size: 11px;
    color: var(--fg-muted);
  }
  .q {
    color: var(--fg-bright);
    overflow-wrap: anywhere;
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 8px;
  }
  .options {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .opt {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    padding: 5px 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    cursor: pointer;
  }
  .opt:hover,
  .opt:focus-within {
    border-color: var(--fg-muted);
  }
  .opt.on {
    border-color: var(--accent);
  }
  .opt input[type="radio"],
  .opt input[type="checkbox"] {
    margin-top: 3px;
  }
  .opt > span {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .label {
    color: var(--fg-bright);
  }
  .desc {
    color: var(--fg-muted);
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .other {
    align-items: center;
    cursor: text;
  }
  .other input {
    flex: 1;
    min-width: 0;
  }
  .preview {
    margin: 0;
    padding: 6px 8px;
    max-height: 320px;
    overflow: auto;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    font-size: 12px;
  }
  .row {
    display: flex;
    gap: var(--space-1);
  }
  .allow {
    border-color: var(--accent);
    color: var(--fg-bright);
  }
  dl {
    margin: 6px 0 0;
  }
  dt {
    color: var(--fg-muted);
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  dd {
    margin: 0 0 4px 12px;
    color: var(--fg-bright);
    overflow-wrap: anywhere;
  }
</style>
