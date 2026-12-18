<script lang="ts">
  import { onMount, tick } from "svelte";
  import Bot from "@lucide/svelte/icons/bot";
  import Check from "@lucide/svelte/icons/check";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import Clock from "@lucide/svelte/icons/clock";
  import FileText from "@lucide/svelte/icons/file-text";
  import ImageIcon from "@lucide/svelte/icons/image";
  import Paperclip from "@lucide/svelte/icons/paperclip";
  import X from "@lucide/svelte/icons/x";
  import { errorText, send } from "./lib/auth";
  import { docPreviewURL } from "./lib/preview";
  import PlanPreview from "./PlanPreview.svelte";
  import QuestionCard from "./QuestionCard.svelte";
  import {
    agentModel,
    agentUsage,
    cacheState,
    cacheText,
    endAgents,
    exitText,
    headerLine,
    applyLine,
    applySettings,
    type ChatCmd,
    type ChatInfo,
    type ChatModel,
    type ChatState,
    chatModes,
    checkFiles,
    classify,
    currentModel,
    effortNames,
    efforts,
    filesBytesMax,
    imageTypes,
    kb,
    LineReader,
    modeInfo,
    newChat,
    nextMode,
    type PermItem,
    parts,
    planAuto,
    safeName,
    sendMax,
    sendSize,
    textMax,
    toBase64,
    toolSummary,
    turnText,
    workVerb,
  } from "./lib/chat";
  import { prefs, toggleUsage } from "./lib/prefs.svelte";
  import type { TermSocket } from "./lib/term";

  interface Props {
    sock: TermSocket;
    repo: string;
    session: number;
    active: boolean;
    /** Takes the keyboard when the chat shows. */
    focus?: boolean;
    /** Opens the list of past chats. */
    onHistory?: () => void;
  }
  let { sock, repo, session, active, focus = true, onHistory }: Props = $props();

  /** A file to send with the next message. */
  interface Attached {
    name: string;
    mediaType: string;
    bytes: Uint8Array;
  }

  let chat = $state<ChatState>(newChat());
  let info = $state<ChatInfo | null>(null);
  let exited = $state<number | null>(null);
  let error = $state("");
  let text = $state("");
  let files = $state<Attached[]>([]);
  let menu = $state<"" | "mode" | "model">("");
  // The agent map shows while agents run, and when the user opens it.
  let agentsOpen = $state(false);
  // The clock of the cache timer.
  let now = $state(Date.now());
  const cache = $derived(cacheState(chat.cache, chat.compacted, now));
  // Each turn gets a new word for the working line.
  let verb = $state(workVerb());
  let wasBusy = false;
  $effect(() => {
    if (chat.busy && !wasBusy) {
      verb = workVerb(Math.random(), chat.verbs);
    }
    wasBusy = chat.busy;
  });
  const running = $derived(chat.agents.filter((a) => a.status === "running").length);
  const statusNames: Record<string, string> = {
    running: "running",
    completed: "done",
    failed: "failed",
    stopped: "stopped",
    killed: "stopped",
    ended: "ended",
  };
  let moreModels = $state(false);
  let effortNote = $state("");
  let dragging = $state(false);
  let pane: HTMLDivElement;
  let log: HTMLDivElement;
  let input: HTMLTextAreaElement;
  let picker: HTMLInputElement;
  let modeButton = $state<HTMLButtonElement>();
  let modelButton = $state<HTMLButtonElement>();
  let effortInput = $state<HTMLInputElement>();
  let stick = true; // follow new output while the view is at the bottom

  let models = $derived<ChatModel[]>(info?.models ?? []);
  let model = $derived(currentModel(chat, models));
  let modelLabel = $derived(model?.display_name || chat.model || "Model");
  let effortAt = $derived((efforts as readonly string[]).indexOf(chat.effort));
  let noEffort = $derived(model !== null && !model.supports_effort);
  let noAuto = $derived(model !== null && !model.supports_auto_mode);

  // A mode that Shift+Tab or Alt+P asked for and the guest did not confirm
  // yet: a second key press goes on from it.
  let want: string | null = null;
  let wantTimer = 0;
  let lastMode = "";
  $effect(() => {
    if (chat.mode !== lastMode) {
      lastMode = chat.mode;
      want = null;
    }
  });

  // Lines come in bursts: apply them in one update per frame.
  let queue: string[] = [];
  let frame = 0;
  function flush(): void {
    frame = 0;
    let state = false;
    let effortRefused = false;
    for (const l of queue) {
      applyLine(chat, l);
      state ||= l.includes('"jad_state"');
      effortRefused ||= l.includes('"jad_error"') && l.includes('"effort"');
    }
    if (effortRefused) {
      syncEffort();
    }
    queue = [];
    if (state && models.length === 0) {
      void loadInfo();
    }
    if (stick) {
      void tick().then(() => log?.scrollTo({ top: log.scrollHeight }));
    }
  }

  let loading = false;
  /** Gets the settings and the models of the chat from the guest. */
  async function loadInfo(): Promise<void> {
    if (loading) {
      return;
    }
    loading = true;
    try {
      const r = await send(`/api/v1/repos/${repo}/sessions/${session}/chat`, "GET");
      if (r.ok) {
        const v = (await r.json()) as ChatInfo;
        v.models ??= [];
        info = v;
        applySettings(chat, v);
      }
    } catch {
      // The next jad_state line tries again.
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    const lines = new LineReader();
    const chan = sock.open(repo, session, {
      data: (b) => {
        queue.push(...lines.push(b));
        frame ||= requestAnimationFrame(flush);
      },
      reset: () => {
        // The whole buffer of the daemon follows.
        lines.reset();
        queue = [];
        chat = newChat();
        exited = null;
        error = "";
        stick = true;
        void loadInfo();
      },
      exit: (code) => {
        exited = code;
        // No agent outlives the process of Claude.
        endAgents(chat, true, "stopped");
      },
      error: (t) => {
        error = t;
      },
    });
    void loadInfo();
    const clock = setInterval(() => (now = Date.now()), 15_000);
    return () => {
      clearInterval(clock);
      cancelAnimationFrame(frame);
      clearTimeout(wantTimer);
      chan.close();
    };
  });

  $effect(() => {
    if (active && focus) {
      requestAnimationFrame(() => input?.focus());
    }
  });

  function onScroll(): void {
    stick = log.scrollHeight - log.scrollTop - log.clientHeight < 40;
  }

  async function cmd(c: ChatCmd): Promise<boolean> {
    error = "";
    try {
      const r = await send(`/api/v1/repos/${repo}/sessions/${session}/chat`, "POST", c);
      if (!r.ok) {
        error = await errorText(r);
        return false;
      }
      return true;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async function submit(): Promise<void> {
    const t = text.trim();
    if (exited !== null || (!t && files.length === 0)) {
      return;
    }
    if (new TextEncoder().encode(t).length > textMax) {
      error = "The message is longer than 256 KB.";
      return;
    }
    if (sendSize(t, files.map((f) => f.bytes.length)) > sendMax) {
      error = "The message and its files are too large together. Send less text or fewer files.";
      return;
    }
    const sent = [...files];
    stick = true;
    const ok = await cmd({
      op: "send",
      text: t,
      ...(sent.length > 0
        ? { files: sent.map((f) => ({ name: f.name, media_type: f.mediaType, data: toBase64(f.bytes) })) }
        : {}),
    });
    if (ok) {
      text = "";
      files = files.filter((f) => !sent.includes(f));
      void tick().then(grow);
    }
  }

  function setMode(m: string): void {
    menu = "";
    void cmd({ op: "mode", mode: m });
  }

  /** Sends a mode that a key asked for, and keeps it until the guest confirms it. */
  function keyMode(m: string): void {
    want = m;
    clearTimeout(wantTimer);
    wantTimer = window.setTimeout(() => (want = null), 3000);
    void cmd({ op: "mode", mode: m });
  }

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Tab" && e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) {
      e.preventDefault();
      let m = nextMode(want ?? chat.mode);
      if (m === "auto" && noAuto) {
        m = nextMode(m);
      }
      keyMode(m);
    } else if (e.altKey && e.code === "KeyP" && !e.ctrlKey && !e.metaKey) {
      e.preventDefault();
      keyMode(planAuto(want ?? chat.mode));
    } else if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      void submit();
    } else if (e.key === "Escape" && chat.busy && menu === "") {
      e.preventDefault();
      void cmd({ op: "interrupt" });
    }
  }

  /** Lets the message field grow with its text, up to 40% of the pane. */
  function grow(): void {
    if (!input) {
      return;
    }
    input.style.height = "auto";
    const max = Math.max(80, (pane?.clientHeight ?? 400) * 0.4);
    input.style.height = `${Math.min(input.scrollHeight + 2, max)}px`;
  }

  async function answer(p: PermItem, allow: boolean, message?: string): Promise<void> {
    if (await cmd({ op: "perm", request: p.request, allow, ...(message ? { message } : {}) })) {
      p.answer = allow ? "allow" : "deny";
    }
  }

  /** Answers an AskUserQuestion request with the picks of the user. */
  async function answerQuestions(p: PermItem, answers: Record<string, string>): Promise<boolean> {
    if (await cmd({ op: "perm", request: p.request, allow: true, answers })) {
      p.answer = "allow";
      p.answers = answers;
      return true;
    }
    return false;
  }

  // The plan in the preview dialog: its item and the URL of the rendered text.
  let planView = $state<{ item: PermItem; src: string } | null>(null);

  async function previewPlan(p: PermItem): Promise<void> {
    error = "";
    try {
      planView = { item: p, src: await docPreviewURL(repo, "Plan", planOf(p.input)) };
    } catch (e) {
      error = `Plan preview: ${e instanceof Error ? e.message : String(e)}`;
    }
  }

  function json(v: unknown): string {
    try {
      return JSON.stringify(v, null, 2) ?? "";
    } catch {
      return String(v);
    }
  }

  function planOf(v: unknown): string {
    const p = v !== null && typeof v === "object" ? (v as Record<string, unknown>).plan : "";
    return typeof p === "string" ? p : "";
  }

  // Menus.

  function openMenu(m: "mode" | "model"): void {
    menu = menu === m ? "" : m;
    effortNote = "";
    if (menu === "model" && models.length === 0) {
      void loadInfo();
    }
    if (menu) {
      void tick().then(() => {
        const box = pane.querySelector<HTMLElement>(".popup");
        (box?.querySelector<HTMLElement>('[aria-checked="true"]') ??
          box?.querySelector<HTMLElement>("button:not(:disabled)"))?.focus();
      });
    }
  }

  function closeMenu(): void {
    const b = menu === "model" ? modelButton : modeButton;
    menu = "";
    b?.focus();
  }

  /** Moves the focus in an open menu with the arrow keys. Escape closes it. */
  function onMenuKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      closeMenu();
      return;
    }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") {
      return;
    }
    if (e.target instanceof HTMLInputElement && e.target.type === "range") {
      return;
    }
    const box = e.currentTarget as HTMLElement;
    const items = [...box.querySelectorAll<HTMLElement>("[role^=menuitem]:not(:disabled)")];
    if (items.length === 0) {
      return;
    }
    e.preventDefault();
    const at = items.indexOf(document.activeElement as HTMLElement);
    const next = e.key === "ArrowDown" ? at + 1 : at - 1;
    items[(next + items.length) % items.length]?.focus();
  }

  /** Puts the effort slider back on the level that the guest knows. */
  function syncEffort(): void {
    if (effortInput) {
      effortInput.value = String(effortAt >= 0 ? effortAt : 1);
    }
  }

  async function sendEffort(at: number): Promise<void> {
    const level = efforts[at] ?? "medium";
    const levels = model?.effort_levels;
    if (levels && !levels.includes(level)) {
      effortNote = `${effortNames[level]} is not available for this model.`;
      syncEffort();
      return;
    }
    effortNote = "";
    if (!(await cmd({ op: "effort", effort: level }))) {
      syncEffort();
    }
  }

  function setEffort(e: Event & { currentTarget: HTMLInputElement }): void {
    void sendEffort(Number(e.currentTarget.value));
  }

  /**
   * While the effort is unknown the thumb rests on Medium, and a click on it
   * fires no change event: the click sends Medium.
   */
  function clickEffort(e: MouseEvent & { currentTarget: HTMLInputElement }): void {
    if (effortAt < 0 && e.currentTarget.value === "1") {
      void sendEffort(1);
    }
  }

  function setModel(m: ChatModel): void {
    menu = "";
    void cmd({ op: "model", model: m.value });
  }

  // Attachments.

  let used = $derived(files.reduce((n, f) => n + f.bytes.length, 0));

  /** Encodes an image as JPEG in steps of size and quality until it fits in room. */
  async function shrink(f: Blob, room: number): Promise<Uint8Array | null> {
    let img: ImageBitmap;
    try {
      img = await createImageBitmap(f);
    } catch {
      return null;
    }
    try {
      for (const [side, q] of [
        [1568, 0.85],
        [1568, 0.7],
        [1024, 0.7],
      ] as const) {
        const scale = Math.min(1, side / Math.max(img.width, img.height));
        const c = document.createElement("canvas");
        c.width = Math.max(1, Math.round(img.width * scale));
        c.height = Math.max(1, Math.round(img.height * scale));
        const g = c.getContext("2d");
        if (!g) {
          return null;
        }
        g.fillStyle = "#fff"; // JPEG has no transparency
        g.fillRect(0, 0, c.width, c.height);
        g.drawImage(img, 0, 0, c.width, c.height);
        const b = await new Promise<Blob | null>((ok) => c.toBlob(ok, "image/jpeg", q));
        if (b && b.size > 0 && b.size <= room) {
          return new Uint8Array(await b.arrayBuffer());
        }
      }
      return null;
    } finally {
      img.close();
    }
  }

  async function addFiles(list: File[]): Promise<void> {
    error = "";
    for (const f of list) {
      let bytes: Uint8Array = new Uint8Array(await f.arrayBuffer());
      let type = classify(f.name, f.type, bytes);
      if (type === null) {
        error = `${f.name}: Only images, PDF and text files can be attached.`;
        return;
      }
      const room = filesBytesMax - used;
      if (imageTypes.includes(type) && bytes.length > room) {
        const small = await shrink(f, room);
        if (!small) {
          error = `${f.name}: The image does not fit in 512 KB, also when it is scaled down.`;
          return;
        }
        bytes = small;
        type = "image/jpeg";
      }
      const why = checkFiles([...files.map((x) => x.bytes.length), bytes.length]);
      if (why) {
        error = `${f.name}: ${why}`;
        return;
      }
      files.push({ name: safeName(f.name), mediaType: type, bytes });
    }
  }

  function onPick(e: Event & { currentTarget: HTMLInputElement }): void {
    const list = [...(e.currentTarget.files ?? [])];
    e.currentTarget.value = "";
    void addFiles(list);
  }

  function onPaste(e: ClipboardEvent): void {
    // Office apps put the text and a picture of it on the clipboard: the
    // text wins.
    if (e.clipboardData?.getData("text/plain")) {
      return;
    }
    const list = [...(e.clipboardData?.files ?? [])];
    if (list.length > 0) {
      e.preventDefault();
      void addFiles(list);
    }
  }

  function hasFiles(e: DragEvent): boolean {
    return e.dataTransfer?.types.includes("Files") ?? false;
  }

  function onDragOver(e: DragEvent): void {
    if (hasFiles(e) && exited === null) {
      e.preventDefault();
      dragging = true;
    }
  }

  function onDragLeave(e: DragEvent): void {
    if (!(e.relatedTarget instanceof Node && pane.contains(e.relatedTarget))) {
      dragging = false;
    }
  }

  function onDrop(e: DragEvent): void {
    dragging = false;
    if (!hasFiles(e) || exited !== null) {
      return;
    }
    e.preventDefault();
    void addFiles([...(e.dataTransfer?.files ?? [])]);
  }

  function onWindowClick(e: MouseEvent): void {
    if (menu && !(e.target instanceof Element && pane.contains(e.target) && e.target.closest(".pop, .badge"))) {
      menu = "";
    }
  }

  let warnMode = $derived(chat.mode === "auto" || chat.mode === "acceptEdits");
</script>

<svelte:window onclick={onWindowClick} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="pane"
  class:hidden={!active}
  class:dragging
  bind:this={pane}
  ondragover={onDragOver}
  ondragleave={onDragLeave}
  ondrop={onDrop}
>
  <div class="log" bind:this={log} onscroll={onScroll} role="log" aria-live="polite">
    <header class="welcome">
      <strong>Claude Code{chat.version ? ` v${chat.version}` : ""}</strong>
      {#if headerLine(chat, model)}<span class="muted">{headerLine(chat, model)}</span>{/if}
      {#if chat.cwd}<span class="muted">{chat.cwd}</span>{/if}
    </header>
    {#if chat.items.length === 0}
      <p class="muted empty">Write a message below.</p>
    {/if}
    {#each chat.items as it, i (i)}
      {#if it.kind === "user"}
        <div class="user">
          {#if it.text}<div class="utext">{it.text}</div>{/if}
          {#if it.files}
            <div class="chips">
              {#each it.files as f, j (j)}
                <span class="chip" title="{f.name} ({f.mediaType})">
                  {#if f.kind === "image"}<ImageIcon size={12} />{:else}<FileText size={12} />{/if}
                  <span class="cname">{f.name}</span>
                  {#if f.size > 0}<span class="muted">{kb(f.size)}</span>{/if}
                </span>
              {/each}
            </div>
          {/if}
        </div>
      {:else if it.kind === "text"}
        <div class="text" class:live={it.live}>
          {#each parts(it.text) as p, j (j)}
            {#if p.code}<pre>{p.text}</pre>{:else}<p>{p.text}</p>{/if}
          {/each}
        </div>
      {:else if it.kind === "tool"}
        <details class="tool" class:err={it.error}>
          <summary>
            <span class="tname">{it.name}</span>
            <span class="targ">{toolSummary(it.name, it.input)}</span>
            {#if it.result === null}<span class="muted">running</span>{:else if it.error}<span class="bad">error</span>{/if}
          </summary>
          <pre>{json(it.input)}</pre>
          {#if it.result !== null}<pre class="result">{it.result}</pre>{/if}
        </details>
      {:else if it.kind === "perm" && it.name === "ExitPlanMode"}
        <div class="perm" class:open={it.answer === ""}>
          <div><strong>Plan</strong>: Claude asks to leave plan mode and start the work.</div>
          <div class="plan">
            {#each parts(planOf(it.input)) as p, j (j)}
              {#if p.code}<pre>{p.text}</pre>{:else}<p>{p.text}</p>{/if}
            {/each}
          </div>
          {#if it.answer === ""}
            <div class="row">
              <button class="allow" onclick={() => answer(it, true)}>Approve plan</button>
              <button onclick={() => answer(it, false, "The user wants to keep planning.")}>Keep planning</button>
              <span class="spacer"></span>
              <button onclick={() => previewPlan(it)} title="Show the plan rendered as Markdown">Open preview</button>
            </div>
          {:else}
            <div class="row">
              <span class="muted">{it.answer === "allow" ? "Approved" : it.answer === "deny" ? "Kept planning" : "Answered"}</span>
              <span class="spacer"></span>
              <button onclick={() => previewPlan(it)} title="Show the plan rendered as Markdown">Open preview</button>
            </div>
          {/if}
        </div>
      {:else if it.kind === "perm" && it.name === "AskUserQuestion"}
        <QuestionCard
          item={it}
          onanswer={(a) => answerQuestions(it, a)}
          onskip={() =>
            answer(
              it,
              false,
              "The user skipped the questions. Ask in the chat or go on with your best judgment, and say which choice you made.",
            )}
        />
      {:else if it.kind === "perm"}
        <div class="perm" class:open={it.answer === ""}>
          <div><strong>{it.tool}</strong> asks for permission{it.description ? `: ${it.description}` : ""}</div>
          <pre>{json(it.input)}</pre>
          {#if it.answer === ""}
            <div class="row">
              <button class="allow" onclick={() => answer(it, true)}>Allow</button>
              <button onclick={() => answer(it, false)}>Deny</button>
            </div>
          {:else}
            <div class="muted">{it.answer === "allow" ? "Allowed" : it.answer === "deny" ? "Denied" : "Answered"}</div>
          {/if}
        </div>
      {:else}
        {#if it.usage}
          <button class="note usage" title={prefs.usage === "tokens" ? "Show the cost" : "Show the tokens"} onclick={toggleUsage}>{turnText(it.usage, prefs.usage)}</button>
        {:else}
          <div class="note" class:bad={it.error}>{it.text}</div>
        {/if}
      {/if}
    {/each}
    {#if chat.busy && !chat.live}<div class="muted working" title="Claude is working">{verb}…</div>{/if}
  </div>
  {#if exited !== null}
    <div class="banner" class:bad={exited !== 0} role={exited !== 0 ? "alert" : undefined}>
      <p>{exitText(exited, chat.stderr)}</p>
      {#if chat.stderr.length > 0}<pre class="stderr">{chat.stderr.join("\n")}</pre>{/if}
    </div>
  {/if}
  {#if planView}
    {@const pv = planView}
    <PlanPreview
      src={pv.src}
      open={pv.item.answer === ""}
      onapprove={() => answer(pv.item, true)}
      onkeep={() => answer(pv.item, false, "The user wants to keep planning.")}
      onclose={() => (planView = null)}
    />
  {/if}
  {#if error}
    <p class="banner bad" role="alert">{error}</p>
  {/if}
  {#if chat.agents.length > 0 && (agentsOpen || running > 0)}
    <section class="agents" aria-label="Agents">
      <div class="ahead">
        <strong>Agents</strong>
        <span class="muted">{running} running · {chat.agents.length} in this chat</span>
        <span class="spacer"></span>
        {#if agentsOpen}<button class="icon" aria-label="Close the agent map" title="Close" onclick={() => (agentsOpen = false)}><X size={12} /></button>{/if}
      </div>
      <ul>
        {#each chat.agents as a, i (i)}
          <li class="agent s-{statusNames[a.status] ?? 'other'}">
            <span class="dot" aria-hidden="true"></span>
            <span class="astat">{statusNames[a.status] ?? a.status}</span>
            <span class="adesc" title={a.description}>{a.description || (a.workflow ? "Workflow" : "Agent")}</span>
            {#if a.agentType}<span class="muted">{a.agentType}</span>{/if}
            {#if a.workflow}<span class="tag">workflow</span>{/if}
            {#if a.background}<span class="tag">background</span>{/if}
            {#if agentModel(a, chat.model)}<span class="amodel" title="Model">{agentModel(a, chat.model)}</span>{/if}
            {#if agentUsage(a)}<span class="muted">{agentUsage(a)}</span>{/if}
            {#if a.summary}<span class="asum muted" title={a.summary}>{a.summary}</span>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
  <div class="compose">
    <textarea
      bind:this={input}
      bind:value={text}
      onkeydown={onKey}
      oninput={grow}
      onpaste={onPaste}
      rows="2"
      placeholder="Message Claude. Enter sends, Shift+Enter adds a line, Shift+Tab switches the mode."
      aria-label="Message to Claude"
      disabled={exited !== null}
    ></textarea>
    {#if files.length > 0}
      <div class="chips attached">
        {#each files as f, j (j)}
          <span class="chip" title="{f.name} ({f.mediaType})">
            {#if f.mediaType.startsWith("image/")}<ImageIcon size={12} />{:else}<FileText size={12} />{/if}
            <span class="cname">{f.name}</span>
            <span class="muted">{kb(f.bytes.length)}</span>
            <button class="x" aria-label="Remove {f.name}" title="Remove {f.name}" onclick={() => files.splice(j, 1)}><X size={12} /></button>
          </span>
        {/each}
      </div>
    {/if}
    <div class="bar">
      <span class="pop">
        <button
          bind:this={modeButton}
          class="pick"
          class:warn={warnMode}
          aria-haspopup="menu"
          aria-expanded={menu === "mode"}
          title="Mode, effort and Ultracode. Shift+Tab switches the mode, Alt+P switches Plan and Auto."
          disabled={exited !== null}
          onclick={() => openMenu("mode")}
        >
          {modeInfo[chat.mode]?.name ?? chat.mode}<ChevronDown size={12} />
        </button>
        {#if menu === "mode"}
          <div class="popup" role="menu" aria-label="Mode" tabindex="-1" onkeydown={onMenuKey}>
            <div class="head">Mode</div>
            {#each chatModes as m (m)}
              {@const off = m === "auto" && noAuto}
              <button
                role="menuitemradio"
                aria-checked={chat.mode === m}
                class="entry"
                disabled={off}
                title={off ? "This model has no auto mode" : ""}
                onclick={() => setMode(m)}
              >
                <span class="tick">{#if chat.mode === m}<Check size={14} />{/if}</span>
                <span class="etext">
                  <strong>{modeInfo[m]?.name}</strong>
                  <span class="muted">{modeInfo[m]?.desc}</span>
                </span>
              </button>
            {/each}
            <div class="hint muted">Shift+Tab to switch · Alt+P Plan/Auto</div>
            <div class="sep"></div>
            <label class="effort">
              <span>Effort{effortAt >= 0 ? ` (${effortNames[chat.effort]})` : ""}</span>
              <input
                type="range"
                min="0"
                max="4"
                step="1"
                value={effortAt >= 0 ? effortAt : 1}
                class:unknown={effortAt < 0}
                disabled={noEffort}
                aria-valuetext={effortAt >= 0 ? effortNames[chat.effort] : "unknown"}
                bind:this={effortInput}
                onchange={setEffort}
                onclick={clickEffort}
              />
            </label>
            <div class="ticks muted" aria-hidden="true">
              {#each efforts as e (e)}<span>{effortNames[e]}</span>{/each}
            </div>
            {#if noEffort}
              <div class="hint muted">This model has no effort setting</div>
            {:else if effortNote}
              <div class="hint bad" role="alert">{effortNote}</div>
            {/if}
            <div class="sep"></div>
            <div class="ultra">
              <span class="etext">
                <strong>Ultracode</strong>
                <span class="muted">Standing multi-agent workflows on every task. Uses many more tokens.</span>
              </span>
              <button
                role="switch"
                aria-checked={chat.ultracode}
                aria-label="Ultracode"
                class="switch"
                class:on={chat.ultracode}
                disabled={!chat.ultracodeAvailable}
                title={chat.ultracodeAvailable ? "" : "Ultracode is not available"}
                onclick={() => void cmd({ op: "ultracode", on: !chat.ultracode })}
              ><span></span></button>
            </div>
          </div>
        {/if}
      </span>
      <span class="pop">
        <button
          bind:this={modelButton}
          class="pick"
          aria-haspopup="menu"
          aria-expanded={menu === "model"}
          title="The model: {chat.model || 'not known yet'}"
          disabled={exited !== null}
          onclick={() => openMenu("model")}
        >
          {modelLabel}<ChevronDown size={12} />
        </button>
        {#if menu === "model"}
          <div class="popup" role="menu" aria-label="Model" tabindex="-1" onkeydown={onMenuKey}>
            <div class="head">Model</div>
            {#if models.length === 0}
              <button role="menuitem" class="entry" disabled>Loading models…</button>
            {/if}
            {#each models.filter((m) => moreModels || !m.overflow) as m (m.value)}
              <button role="menuitemradio" aria-checked={model?.value === m.value} class="entry" onclick={() => setModel(m)}>
                <span class="tick">{#if model?.value === m.value}<Check size={14} />{/if}</span>
                <span class="etext">
                  <strong>{m.display_name || m.value}</strong>
                  {#if m.description}<span class="muted">{m.description}</span>{/if}
                </span>
              </button>
            {/each}
            {#if models.some((m) => m.overflow)}
              <button role="menuitem" class="entry more" onclick={() => (moreModels = !moreModels)}>
                <span class="tick"></span>{moreModels ? "Fewer models" : "More models"}
              </button>
            {/if}
          </div>
        {/if}
      </span>
      {#if chat.ultracode}
        <button class="badge" title="Ultracode is on: it uses many more tokens" onclick={() => openMenu("mode")}>Ultracode</button>
      {/if}
      <button class="icon" title="Attach files: images, PDF and text, 512 KB in total" aria-label="Attach files" disabled={exited !== null} onclick={() => picker.click()}><Paperclip size={14} /></button>
      <input bind:this={picker} type="file" multiple hidden onchange={onPick} />
      {#if onHistory}
        <button class="icon" title="Past chats" aria-label="Past chats" onclick={onHistory}><Clock size={14} /></button>
      {/if}
      {#if chat.agents.length > 0}
        <button
          class="pick"
          class:live={running > 0}
          aria-expanded={agentsOpen || running > 0}
          title="The agent map: the agents of this chat and their models"
          onclick={() => (agentsOpen = !agentsOpen)}
        ><Bot size={14} />{running > 0 ? `${running} running` : chat.agents.length === 1 ? "1 agent" : `${chat.agents.length} agents`}</button>
      {/if}
      <span class="spacer"></span>
      {#if cache.kind !== "unknown" && exited === null}
        <span class="cache" class:cold={cache.kind === "cold"} title={cacheText(cache)}>
          {cache.kind === "warm" ? `Cache ${cache.minutesLeft} min` : "Cache cold"}
        </span>
      {/if}
      {#if chat.busy}<button onclick={() => cmd({ op: "interrupt" })} disabled={exited !== null}>Stop</button>{/if}
      <button class="send" onclick={submit} disabled={exited !== null || (text.trim() === "" && files.length === 0)}>Send</button>
    </div>
  </div>
</div>

<style>
  .agents {
    border-top: 1px solid var(--border);
    background: var(--chrome);
    padding: 4px var(--space-2);
    max-height: 30%;
    overflow-y: auto;
    font-size: 12px;
  }
  .ahead {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .agents ul {
    list-style: none;
    margin: 4px 0 0;
    padding: 0;
  }
  .agent {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
    padding: 2px 0;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex: none;
    align-self: center;
    background: var(--fg-muted);
  }
  .s-running .dot {
    background: var(--attention);
  }
  .s-done .dot {
    background: var(--success);
  }
  .s-failed .dot {
    background: var(--error);
  }
  .astat {
    width: 4.5em;
    flex: none;
    color: var(--fg-muted);
  }
  .s-failed .astat {
    color: var(--error);
  }
  .adesc {
    color: var(--fg-bright);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 40%;
  }
  .amodel {
    font-family: var(--font-code);
    color: var(--claude);
  }
  .asum {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tag {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 0 4px;
    color: var(--fg-muted);
  }
  .pick.live {
    border-color: var(--attention);
  }
  .cache {
    font-size: 12px;
    color: var(--success);
    white-space: nowrap;
  }
  .cache.cold {
    color: var(--fg-muted);
  }
  .pane {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--terminal-bg);
    color: var(--fg);
  }
  .hidden {
    display: none;
  }
  .log {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: var(--space-2) var(--space-2) var(--space-1);
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .empty {
    margin: auto;
  }
  .pane.dragging {
    outline: 2px dashed var(--claude);
    outline-offset: -4px;
  }
  .user {
    align-self: flex-end;
    max-width: 85%;
    padding: 6px 10px;
    border-radius: var(--radius);
    background: var(--surface);
    border: 1px solid var(--border);
  }
  .utext {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
  }
  .utext + .chips {
    margin-top: 6px;
  }
  .chips.attached {
    margin-top: 4px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    max-width: 260px;
    height: 22px;
    padding: 0 6px;
    font-size: 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--chrome);
  }
  .cname {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .x {
    display: inline-flex;
    align-items: center;
    padding: 0;
    border: 0;
    background: none;
    color: var(--fg-muted);
    cursor: pointer;
  }
  .x:hover {
    color: var(--fg-bright);
  }
  .plan {
    margin: 6px 0;
    padding: 6px 8px;
    max-height: 360px;
    overflow: auto;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .plan p {
    margin: 0 0 6px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .text p {
    margin: 0 0 6px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .live {
    border-left: 2px solid var(--claude);
    padding-left: 8px;
  }
  pre {
    margin: 4px 0;
    padding: 6px 8px;
    max-height: 320px;
    overflow: auto;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    font: var(--font-size-code) / var(--line-height-code) var(--font-code);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .tool {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 4px 8px;
    background: var(--chrome);
  }
  .tool summary {
    display: flex;
    gap: 8px;
    align-items: baseline;
    cursor: pointer;
    min-width: 0;
  }
  .tname {
    color: var(--claude);
    font-weight: 500;
  }
  .targ {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--font-code);
    color: var(--fg-muted);
  }
  .tool.err {
    border-color: var(--error);
  }
  .result {
    color: var(--fg-muted);
  }
  .perm {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 6px 10px;
    background: var(--chrome);
  }
  .perm.open {
    border-color: var(--attention);
  }
  .row {
    display: flex;
    gap: var(--space-1);
  }
  .allow,
  .send {
    border-color: var(--accent);
    color: var(--fg-bright);
  }
  .note {
    color: var(--fg-muted);
    font-size: 12px;
  }
  /* The usage line of a turn switches between tokens and cost on a click. */
  .usage {
    align-self: flex-start;
    padding: 0;
    border: 0;
    background: none;
    text-align: left;
  }
  .usage:hover {
    color: var(--fg);
  }
  .working {
    font-size: 12px;
  }
  .bad {
    color: var(--error);
  }
  .banner {
    margin: 0;
    padding: var(--space-1) var(--space-2);
    background: var(--chrome);
    border-top: 1px solid var(--border);
    color: var(--fg-muted);
  }
  .banner.bad {
    color: var(--error);
  }
  .welcome {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-bottom: var(--space-2);
    padding: var(--space-1) var(--space-2);
    border: 1px solid var(--border);
    border-radius: var(--radius, 4px);
    font-family: var(--font-mono, monospace);
  }
  .banner p {
    margin: 0;
  }
  .stderr {
    margin: var(--space-1) 0 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-family: var(--font-mono, monospace);
    color: var(--fg-muted);
  }
  .compose {
    border-top: 1px solid var(--border);
    padding: var(--space-1) var(--space-2);
    background: var(--chrome);
  }
  textarea {
    width: 100%;
    box-sizing: border-box;
    resize: none;
    min-height: 3em;
    overflow-y: auto;
    font: inherit;
    color: var(--fg);
    background: var(--terminal-bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 6px 8px;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin-top: 4px;
  }
  .spacer {
    flex: 1;
  }
  .pop {
    position: relative;
    display: inline-flex;
  }
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    max-width: 220px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .pick.warn,
  .badge {
    color: var(--attention);
  }
  .badge {
    height: 22px;
    padding: 0 6px;
    font-size: 12px;
    border: 1px solid var(--attention);
    border-radius: var(--radius);
    background: none;
    cursor: pointer;
  }
  .icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  .popup {
    position: absolute;
    bottom: calc(100% + 6px);
    left: 0;
    z-index: 20;
    display: flex;
    flex-direction: column;
    width: 320px;
    max-height: 70vh;
    overflow-y: auto;
    padding: var(--space-1);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 6px 18px rgb(0 0 0 / 40%);
  }
  .head {
    padding: 4px 8px;
    font-size: 12px;
    color: var(--fg-muted);
  }
  .entry {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    padding: 6px 8px;
    border: 0;
    border-radius: var(--radius);
    background: none;
    text-align: left;
    color: var(--fg);
    cursor: pointer;
  }
  .entry:hover:not(:disabled),
  .entry:focus-visible {
    background: var(--hover);
  }
  .entry:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .entry.more {
    align-items: center;
    color: var(--fg-muted);
  }
  .tick {
    flex: none;
    width: 14px;
    color: var(--claude);
  }
  .etext {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .etext .muted {
    font-size: 12px;
  }
  .hint {
    padding: 4px 8px;
    font-size: 12px;
  }
  .sep {
    margin: 4px 0;
    border-top: 1px solid var(--border);
  }
  .effort {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 4px 8px 0;
  }
  .effort input {
    width: 100%;
    accent-color: var(--claude);
  }
  .effort input.unknown {
    opacity: 0.5;
  }
  .ticks {
    display: flex;
    justify-content: space-between;
    padding: 0 8px 4px;
    font-size: 11px;
  }
  .ultra {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: 4px 8px 6px;
  }
  .switch {
    flex: none;
    position: relative;
    width: 32px;
    height: 18px;
    min-height: 0;
    padding: 0;
    margin-left: auto;
    border: 1px solid var(--border);
    border-radius: 9px;
    background: var(--bg);
    cursor: pointer;
  }
  .switch span {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--fg-muted);
    transition: left var(--ease);
  }
  .switch.on {
    border-color: var(--attention);
  }
  .switch.on span {
    left: 16px;
    background: var(--attention);
  }
  .switch:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
