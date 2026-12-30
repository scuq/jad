<script lang="ts">
  import { onMount, tick } from "svelte";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowDownToLine from "@lucide/svelte/icons/arrow-down-to-line";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import Asterisk from "@lucide/svelte/icons/asterisk";
  import Check from "@lucide/svelte/icons/check";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Clock from "@lucide/svelte/icons/clock";
  import Copy from "@lucide/svelte/icons/copy";
  import MapIcon from "@lucide/svelte/icons/map";
  import ShieldQuestion from "@lucide/svelte/icons/shield-question-mark";
  import FileText from "@lucide/svelte/icons/file-text";
  import ImageIcon from "@lucide/svelte/icons/image";
  import X from "@lucide/svelte/icons/x";
  import { errorText, send } from "./lib/auth";
  import { docPreviewURL } from "./lib/preview";
  import PlanPreview from "./PlanPreview.svelte";
  import ElicitCard from "./ElicitCard.svelte";
  import McpPanel from "./McpPanel.svelte";
  import PluginOffer from "./PluginOffer.svelte";
  import PixelIcon from "./PixelIcon.svelte";
  import Markdown from "./Markdown.svelte";
  import QuestionCard from "./QuestionCard.svelte";
  import ToolRow from "./ToolRow.svelte";
  import type { FileRef } from "./lib/markdown";
  import {
    agentModel,
    agentUsage,
    cacheState,
    cacheText,
    endAgents,
    exitText,
    headerParts,
    applyLine,
    applySettings,
    type ChatCmd,
    type ChatInfo,
    type ChatModel,
    type ChatState,
    type ElicitItem,
    loadedSkills,
    turnSkills,
    mcpLevel,
    chatModes,
    chatRows,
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
    msText,
    nextMode,
    type PermItem,
    planAuto,
    safeName,
    sendMax,
    sendSize,
    textMax,
    toBase64,
    type ToolItem,
    toolLabel,
    toolOf,
    toolSummary,
    turnStats,
    turnTitle,
    workVerb,
    btwQuestion,
    type PendingSend,
    stillPending,
    userCount,
  } from "./lib/chat";
  import type { ChatActivity } from "./lib/sessions";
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
    /** Opens a file of the repo in the editor, at a line if given. */
    onOpenFile?: (path: string, line?: number, col?: number) => void;
    /** Gets the state of the chat for the session tab, on each change. */
    onstate?: (s: ChatActivity) => void;
    /** The repo runs a jad-guest of an older build. */
    guestOld?: boolean;
  }
  let { sock, repo, session, active, focus = true, onHistory, onOpenFile, onstate, guestOld = false }: Props = $props();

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
  // The messages that the guest took and Claude did not show yet: Claude
  // shows a message when it reads it, so it waits while a turn runs.
  let pending = $state<PendingSend[]>([]);
  $effect(() => {
    const next = stillPending(pending, chat.items);
    if (next !== pending) {
      pending = next;
    }
  });
  // Side questions (/btw) open a tab each. The tabs live in this view only:
  // a closed tab stays closed, and 0 selects the chat.
  let sideTab = $state(0);
  let sideClosed = $state<number[]>([]);
  let sideWant = 0; // the side questions before the last /btw, to select the new one
  const sideTabs = $derived(chat.side.filter((s) => !sideClosed.includes(s.id)));
  const sideNow = $derived(sideTabs.find((s) => s.id === sideTab) ?? null);
  $effect(() => {
    if (sideWant > 0 && chat.side.length >= sideWant) {
      const s = chat.side[sideWant - 1];
      sideWant = 0;
      if (s) {
        sideTab = s.id;
      }
    }
  });
  function closeSide(id: number): void {
    sideClosed = [...sideClosed, id];
    if (sideTab === id) {
      sideTab = 0;
    }
  }
  // The agent map shows while agents run, and when the user opens it.
  // Opened by the user, it lists all agents of the chat. Opened by itself,
  // it lists only the running agents, so that a finished agent goes away.
  let agentsOpen = $state(false);
  // The user hid the map while agents run. It shows again when a new agent starts.
  let agentsHidden = $state(false);
  let lastRunning = 0;
  // The list of the loaded skills under the header.
  let skillsOpen = $state(false);
  const skills = $derived(loadedSkills(chat.items));
  // The loaded skills first, then the others that the session can use.
  const skillRows = $derived([...skills, ...(chat.skills ?? []).filter((k) => !skills.includes(k))]);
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
  const runningAgents = $derived(chat.agents.filter((a) => a.status === "running"));
  const running = $derived(runningAgents.length);
  $effect(() => {
    if (running > lastRunning) {
      agentsHidden = false;
    }
    lastRunning = running;
  });
  const agentRows = $derived(agentsOpen ? chat.agents : runningAgents);
  const agentsShown = $derived(chat.agents.length > 0 && (agentsOpen || (running > 0 && !agentsHidden)));
  function toggleAgents(): void {
    if (agentsShown) {
      hideAgents();
    } else {
      agentsOpen = true;
    }
  }
  function hideAgents(): void {
    agentsOpen = false;
    agentsHidden = true;
  }
  // A skill is in use while the turn that loaded it runs.
  const activeSkills = $derived(chat.busy ? turnSkills(chat.items) : []);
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
  // Follow new output only while the view is near the bottom. New output
  // below a view that the user scrolled up shows the Jump to latest button.
  let stick = $state(true);
  let unseen = $state(false);
  // The scroll position of this chat, kept while another session shows.
  let lastTop = 0;
  // The daemon replays its buffer after each reset: that is not new output.
  let resetAt = Date.now();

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
    const had = queue.length > 0;
    queue = [];
    if (state && models.length === 0) {
      void loadInfo();
    }
    if (stick && active) {
      void tick().then(() => log?.scrollTo({ top: log.scrollHeight }));
    } else if (had && !stick) {
      unseen = true;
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
        resetAt = Date.now();
        queue = [];
        chat = newChat();
        exited = null;
        error = "";
        stick = true;
        void loadInfo();
      },
      exit: (code) => {
        exited = code;
        // Claude reads no message that waits.
        pending = [];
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
    // A hidden chat has no layout: its scroll events say nothing.
    if (!active || log.clientHeight === 0) {
      return;
    }
    stick = log.scrollHeight - log.scrollTop - log.clientHeight < 40;
    lastTop = log.scrollTop;
    if (stick) {
      unseen = false;
    }
  }

  function jumpToLatest(): void {
    stick = true;
    unseen = false;
    log?.scrollTo({ top: log.scrollHeight, behavior: "smooth" });
  }

  // A chat that shows again gets its own scroll position back, or follows
  // the end if it did.
  $effect(() => {
    if (active) {
      void tick().then(() => {
        if (!log) {
          return;
        }
        if (stick) {
          log.scrollTo({ top: log.scrollHeight });
          unseen = false;
        } else {
          log.scrollTop = lastTop;
        }
      });
    }
  });

  // The session tab shows what the chat does.
  $effect(() => {
    onstate?.({
      busy: chat.busy,
      waiting: chat.items.some((i) => (i.kind === "perm" || i.kind === "elicit") && i.answer === ""),
      ready: chat.version !== "" && !chat.busy && exited === null,
      exited,
      count: chat.items.length,
      settled: Date.now() - resetAt > 2000,
    });
  });

  /** Copies a text of the chat to the clipboard; copied marks the button for a moment. */
  let copied = $state(-1);
  let copyTimer = 0;
  async function copyText(t: string, at: number): Promise<void> {
    try {
      await navigator.clipboard.writeText(t);
      copied = at;
      clearTimeout(copyTimer);
      copyTimer = window.setTimeout(() => (copied = -1), 1500);
    } catch (e) {
      error = `Copy: ${e instanceof Error ? e.message : String(e)}`;
    }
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
    // A /btw, or a message in a side tab, is a side question.
    const q = btwQuestion(t) ?? (sideNow ? t : null);
    if (q !== null) {
      if (q === "") {
        error = "Write the side question after /btw.";
        return;
      }
      if (files.length > 0) {
        error = "A side question takes no files.";
        return;
      }
      const before = chat.side.length;
      if (await cmd({ op: "btw", text: q })) {
        sideWant = before + 1;
        text = "";
        void tick().then(grow);
      }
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
    const after = userCount(chat.items);
    const ok = await cmd({
      op: "send",
      text: t,
      ...(sent.length > 0
        ? { files: sent.map((f) => ({ name: f.name, media_type: f.mediaType, data: toBase64(f.bytes) })) }
        : {}),
    });
    if (ok) {
      pending = [...pending, { text: t, after }];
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

  /** Answers the elicitation request of an MCP server. */
  async function answerElicit(
    e: ElicitItem,
    action: "accept" | "decline" | "cancel",
    content?: Record<string, unknown>,
  ): Promise<boolean> {
    if (await cmd({ op: "elicit", request: e.request, action, ...(content ? { content } : {}) })) {
      e.answer = action;
      return true;
    }
    return false;
  }

  // The MCP panel; an OAuth sign-in opens it, as it needs the redirect URL.
  let mcpOpen = $state(false);
  let mcpList = $derived(chat.mcp ?? []);
  let mcpUp = $derived(mcpList.filter((s) => s.status === "connected").length);
  $effect(() => {
    if (chat.mcpAuth) {
      mcpOpen = true;
    }
  });

  // The plugin offer: "Never for this repo" stays in localStorage, "Not now" for this view.
  const neverKey = $derived(`jad.pluginNever.${repo}`);
  let never = $state<string[]>([]);
  let notNow = $state<string[]>([]);
  $effect(() => {
    try {
      const v: unknown = JSON.parse(localStorage.getItem(neverKey) ?? "[]");
      never = Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : [];
    } catch {
      never = [];
    }
  });
  let offer = $derived(chat.pluginOffers.find((o) => !never.includes(o.name) && !notNow.includes(o.name)) ?? null);

  function dismissOffer(name: string, forever: boolean): void {
    notNow = [...notNow, name];
    if (forever) {
      never = [...never, name];
      localStorage.setItem(neverKey, JSON.stringify(never));
    }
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

  // The conversation.

  let rows = $derived(chatRows(chat.items));
  let head = $derived(headerParts(chat, model));
  let headTitle = $derived(
    [
      `Session ${session}`,
      chat.cwd ? `Working directory: ${chat.cwd}` : "",
      chat.model ? `Model id: ${chat.model}` : "",
      `Mode: ${modeInfo[chat.mode]?.name ?? chat.mode}`,
    ]
      .filter((l) => l !== "")
      .join("\n"),
  );
  let onfile = $derived(onOpenFile ? (f: FileRef) => onOpenFile(f.path, f.line, f.col) : undefined);

  /** True when row r is the first row of a turn of Claude: it gets the mark of Claude. */
  function startsTurn(r: number): boolean {
    const it = chat.items[rows[r]?.at ?? -1];
    if (!it || it.kind === "user" || it.kind === "note") {
      return false;
    }
    for (let k = r - 1; k >= 0; k--) {
      const p = chat.items[rows[k]?.at ?? -1];
      if (p?.kind === "user" || (p?.kind === "note" && p.usage)) {
        return true;
      }
      if (p?.kind !== "note") {
        return false;
      }
    }
    return true;
  }

  /** Cuts the working directory off the paths in a tool summary. */
  function shortPath(t: string): string {
    const root = chat.cwd.replace(/\/+$/, "");
    return root ? t.split(`${root}/`).join("") : t;
  }

  function groupItems(ats: number[]): ToolItem[] {
    return ats.map((a) => chat.items[a]).filter((i): i is ToolItem => i?.kind === "tool");
  }

  function groupMs(list: ToolItem[]): number | undefined {
    return list.every((t) => t.ms !== undefined) ? list.reduce((n, t) => n + (t.ms ?? 0), 0) : undefined;
  }

  function permText(p: PermItem): string {
    return p.answer === "allow" ? "Allowed" : p.answer === "deny" ? "Denied" : "No longer asked";
  }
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
  {#if sideTabs.length > 0}
    <div class="sidetabs" role="tablist" aria-label="Chat and side questions">
      <button role="tab" aria-selected={sideNow === null} class:on={sideNow === null} onclick={() => (sideTab = 0)}>Chat</button>
      {#each sideTabs as s (s.id)}
        <span class="stab" class:on={sideNow?.id === s.id}>
          <button role="tab" aria-selected={sideNow?.id === s.id} title="Side question: {s.question}" onclick={() => (sideTab = s.id)}>
            {#if s.state === "running"}<span class="pulse" aria-hidden="true"></span>{/if}
            <span class="sq">btw: {s.question}</span>
          </button>
          <button class="x" aria-label="Close the side question" title="Close" onclick={() => closeSide(s.id)}><X size={12} /></button>
        </span>
      {/each}
    </div>
  {/if}
  {#if sideNow}
    {@const s = sideNow}
    <div class="log side" role="tabpanel" aria-label="Side question">
      <div class="user"><div class="utext">{s.question}</div></div>
      {#if s.state === "running"}
        <div class="working"><span class="pulse"></span>Claude reads the conversation…</div>
      {:else if s.state === "failed"}
        <p class="note bad">The side question failed: {s.error}</p>
      {:else}
        <div class="text"><Markdown text={s.answer} cwd={chat.cwd} {onfile} /></div>
      {/if}
      <p class="note">
        A side question goes to a copy of the conversation, with no tools. The answer does not go into the chat, and the tab closes with ×.
        {#if s.cost > 0}Cost ${s.cost.toFixed(4)}.{/if}
      </p>
    </div>
  {/if}
  <div class="log" class:hidden={sideNow !== null} bind:this={log} onscroll={onScroll} role="log" aria-live="polite">
    <header class="head" title={headTitle}>
      <span class="logo" aria-hidden="true"><Asterisk size={18} /></span>
      <span class="hlines">
        <span class="l1"><strong>Claude Code</strong>{#if chat.version}<span class="meta">v{chat.version}</span>{/if}</span>
        <span class="l2 meta">
          {#if head.model}<span>{head.model}</span>{/if}
          {#if head.effort}<span>{head.effort} effort</span>{/if}
          {#if head.plan}<span>{head.plan}</span>{/if}
          {#if !head.model && !head.plan}<span>Starting…</span>{/if}
        </span>
      </span>
      <span class="hchips">
      {#if chat.agents.length > 0}
        <button
          class="mcpchip"
          class:live={running > 0}
          aria-expanded={agentsShown}
          title="The agent map: {running} running, {chat.agents.length} in this chat"
          onclick={toggleAgents}
        ><span class:pulse={running > 0}><PixelIcon name="agent" /></span>Agents<span>{running > 0 ? `${running} running` : chat.agents.length}</span></button>
      {/if}
      <button
        class="mcpchip"
        aria-expanded={skillsOpen}
        title={(chat.skills === null
          ? `${skills.length} skills loaded`
          : `${skills.length} of ${chat.skills.length} skills loaded`) +
          (activeSkills.length > 0 ? `, ${activeSkills.length} in use` : "")}
        onclick={() => (skillsOpen = !skillsOpen)}
      ><span class:pulse={activeSkills.length > 0}><PixelIcon name="skill" /></span>Skills<span>{chat.skills === null ? skills.length : `${skills.length}/${chat.skills.length}`}</span></button>
      <button
        class="mcpchip {mcpList.length > 0 ? mcpLevel(mcpList) : 'none'}"
        title="MCP servers: {mcpList.length === 0 ? 'none' : `${mcpUp} of ${mcpList.length} connected`}"
        onclick={() => (mcpOpen = true)}
      >
        <PixelIcon name="mcp" />MCP{#if mcpList.length > 0}<span>{mcpUp}/{mcpList.length}</span>{/if}
      </button>
      </span>
      {#if activeSkills.length > 0 || running > 0}
        <div class="activelist" role="status" aria-label="Skills and agents in use">
          {#each activeSkills as k (k)}
            <span class="activepill" title="Skill {k}: in use in this turn"><span class="pulse"><PixelIcon name="skill" /></span>{k}</span>
          {/each}
          {#each runningAgents as a, i (a.toolUse || a.taskId || i)}
            <span class="activepill" title="Agent {a.agentType || 'agent'}: running{a.description ? `, ${a.description}` : ''}"
              ><span class="pulse"><PixelIcon name="subagent" /></span>{a.agentType || a.description || "agent"}</span>
          {/each}
        </div>
      {/if}
      {#if skillsOpen}
        <div class="skilllist" role="region" aria-label="Loaded skills">
          {#if skills.length === 0}
            <span class="meta">No skill loaded in this chat yet. Claude loads a skill when a task needs it.</span>
          {/if}
          {#each skillRows as k (k)}<code class:on={skills.includes(k)}>{k}</code>{/each}
        </div>
      {/if}
    </header>
    {#if offer}
      {@const o = offer}
      <PluginOffer
        offer={o}
        status={chat.plugin?.name === o.name ? chat.plugin.status : ""}
        error={chat.plugin?.name === o.name ? chat.plugin.error : ""}
        oninstall={() => void cmd({ op: "plugin_install", plugin: o.name })}
        ondismiss={(forever) => dismissOffer(o.name, forever)}
      />
    {/if}
    {#if chat.plugin?.status === "installed"}
      <p class="meta plugin-done">Plugin {chat.plugin.name} is installed.</p>
    {/if}
    {#if chat.items.length === 0}
      <p class="meta empty">Write a message below.</p>
    {/if}
    {#each rows as row, r (`${row.kind}-${row.at}`)}
      {@const it = chat.items[row.at]}
      {@const start = startsTurn(r)}
      {#if row.kind === "group"}
        {@const list = groupItems(row.ats)}
        {@const ms = groupMs(list)}
        <div class="a" class:start>
          {#if start}<span class="mark" aria-hidden="true"><Asterisk size={14} /></span>{/if}
          <details class="group">
            <summary>
              {#if row.name === "Bash"}
                <span class="gcount">{list.length} commands</span>
              {:else}
                <span class="gname">{toolLabel(row.name)}</span>
                <span class="gcount">{list.length} calls</span>
              {/if}
              <span class="gsum">{list.map((t) => shortPath(toolSummary(t.name, t.input))).join(" · ")}</span>
              {#if ms !== undefined}<span class="meta">{msText(ms)}</span>{/if}
              <span class="chev" aria-hidden="true"><ChevronRight size={12} /></span>
            </summary>
            <div class="gbody">
              {#each list as t (t.id)}<ToolRow item={t} cwd={chat.cwd} {onfile} />{/each}
            </div>
          </details>
        </div>
      {:else if !it}
        <!-- gone -->
      {:else if it.kind === "user"}
        <div class="user">
          {#if it.text}
            <button class="icon cbtn" title={copied === row.at ? "Copied" : "Copy the message"} aria-label="Copy the message" onclick={() => copyText(it.text, row.at)}>
              {#if copied === row.at}<Check size={13} />{:else}<Copy size={13} />{/if}
            </button>
            <div class="utext">{it.text}</div>
          {/if}
          {#if it.files}
            <div class="chips">
              {#each it.files as f, j (j)}
                <span class="chip" title="{f.name} ({f.mediaType})">
                  {#if f.kind === "image"}<ImageIcon size={12} />{:else}<FileText size={12} />{/if}
                  <span class="cname">{f.name}</span>
                  {#if f.size > 0}<span class="meta">{kb(f.size)}</span>{/if}
                </span>
              {/each}
            </div>
          {/if}
        </div>
      {:else if it.kind === "note" && it.usage}
        {@const st = turnStats(it.usage)}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="stats" title={turnTitle(it.usage)} tabindex="0" aria-label={turnTitle(it.usage)}>
          <span><Clock size={11} />{st.secs}</span>
          {#if st.up}<span><ArrowUp size={11} />{st.up}</span>{/if}
          {#if st.down}<span><ArrowDown size={11} />{st.down}</span>{/if}
          {#if !st.up && it.usage.cost !== undefined}<span>${it.usage.cost.toFixed(4)}</span>{/if}
        </div>
      {:else if it.kind === "note"}
        <div class="note" class:bad={it.error} role={it.error ? "alert" : undefined}>{it.text}</div>
      {:else}
        <div class="a" class:start>
          {#if start}<span class="mark" aria-hidden="true"><Asterisk size={14} /></span>{/if}
          {#if it.kind === "text"}
            <div class="text" class:live={it.live}><Markdown text={it.text} cwd={chat.cwd} {onfile} /></div>
            {#if !it.live}
              <button class="icon cbtn" title={copied === row.at ? "Copied" : "Copy the text as Markdown"} aria-label="Copy the text" onclick={() => copyText(it.text, row.at)}>
                {#if copied === row.at}<Check size={13} />{:else}<Copy size={13} />{/if}
              </button>
            {/if}
          {:else if it.kind === "tool" && it.name === "AskUserQuestion"}
            <QuestionCard item={null} input={it.input} result={it.result} />
          {:else if it.kind === "tool"}
            <ToolRow item={it} cwd={chat.cwd} {onfile} />
          {:else if it.kind === "elicit"}
            <ElicitCard item={it} onanswer={(a, c) => answerElicit(it, a, c)} />
          {:else if it.kind === "perm" && it.name === "ExitPlanMode"}
            <section class="perm plan" class:open={it.answer === ""}>
              <div class="ph">
                <span class="pico"><MapIcon size={14} /></span>
                <strong>Plan</strong>
                <span class="meta">Claude asks to leave plan mode and start the work.</span>
              </div>
              <div class="plantext"><Markdown text={planOf(it.input)} cwd={chat.cwd} {onfile} /></div>
              <div class="row">
                {#if it.answer === ""}
                  <button class="allow" onclick={() => answer(it, true)}>Approve plan</button>
                  <button onclick={() => answer(it, false, "The user wants to keep planning.")}>Keep planning</button>
                {:else}
                  <span class="meta">{it.answer === "allow" ? "Approved" : it.answer === "deny" ? "Kept planning" : "Answered"}</span>
                {/if}
                <span class="spacer"></span>
                <button onclick={() => previewPlan(it)} title="Show the plan rendered as Markdown">Open preview</button>
              </div>
            </section>
          {:else if it.kind === "perm" && it.name === "AskUserQuestion"}
            <QuestionCard
              item={it}
              input={it.input}
              result={toolOf(chat.items, it.toolUse)?.result ?? null}
              onanswer={(a) => answerQuestions(it, a)}
              onskip={() =>
                answer(
                  it,
                  false,
                  "The user skipped the questions. Ask in the chat or go on with your best judgment, and say which choice you made.",
                )}
            />
          {:else if it.kind === "perm" && it.answer === ""}
            <section class="perm open" aria-label="Permission request">
              <div class="ph">
                <span class="pico"><ShieldQuestion size={14} /></span>
                <strong>{it.tool}</strong>
                <span class="meta">asks for permission</span>
              </div>
              {#if it.description}<div class="pdesc">{it.description}</div>{/if}
              <pre class="pcmd">{json(it.input)}</pre>
              <div class="row">
                <button class="allow" onclick={() => answer(it, true)}>Allow</button>
                <button onclick={() => answer(it, false)}>Deny</button>
              </div>
            </section>
          {:else if it.kind === "perm"}
            <details class="perm done">
              <summary>
                <span class="pico"><ShieldQuestion size={13} /></span>
                <span class="gname">{permText(it)}</span>
                <span class="gsum">{it.tool}: {toolSummary(it.name, it.input)}</span>
                <span class="chev" aria-hidden="true"><ChevronRight size={12} /></span>
              </summary>
              <div class="gbody">
                {#if it.description}<div class="pdesc">{it.description}</div>{/if}
                <pre class="pcmd">{json(it.input)}</pre>
              </div>
            </details>
          {/if}
        </div>
      {/if}
    {/each}
    {#each pending as p, j (j)}
      <div class="user waiting" title="The guest took the message. Claude reads it when the current step ends.">
        <div class="utext">{p.text || "Files"}</div>
        <div class="wait">Waiting for Claude. Press Esc to stop the current turn.</div>
      </div>
    {/each}
    {#if chat.busy && !chat.live}<div class="working" title="Claude is working"><span class="pulse"></span>{verb}…</div>{/if}
    {#if unseen && !stick}
      <button class="jump" onclick={jumpToLatest} title="Scroll to the newest output"><ArrowDownToLine size={13} />Jump to latest</button>
    {/if}
  </div>
  {#if exited !== null}
    <div class="banner" class:bad={exited !== 0} role={exited !== 0 ? "alert" : undefined}>
      <p>{exitText(exited, chat.stderr)}</p>
      {#if chat.stderr.length > 0}<pre class="stderr">{chat.stderr.join("\n")}</pre>{/if}
    </div>
  {/if}
  {#if mcpOpen}
    <McpPanel servers={chat.mcp} auth={chat.mcpAuth} {guestOld} {cmd} onclose={() => (mcpOpen = false)} />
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
  {#if agentsShown}
    <section class="agents" aria-label="Agents">
      <div class="ahead">
        <strong>Agents</strong>
        <span class="muted">{running} running · {chat.agents.length} in this chat</span>
        {#if !agentsOpen && chat.agents.length > running}<button class="link" title="List all agents of this chat" onclick={() => (agentsOpen = true)}>Show all</button>{/if}
        {#if agentsOpen && running > 0}<button class="link" title="List only the running agents" onclick={() => { agentsOpen = false; agentsHidden = false; }}>Running only</button>{/if}
        <span class="spacer"></span>
        <button class="icon" aria-label="Hide the agent map" title="Hide" onclick={hideAgents}><X size={12} /></button>
      </div>
      <ul>
        {#each agentRows as a, i (i)}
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
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="box" class:off={exited !== null} onclick={(e) => { if (e.target === e.currentTarget) input?.focus(); }}>
      {#if files.length > 0}
        <div class="chips attached">
          {#each files as f, j (j)}
            <span class="chip" title="{f.name} ({f.mediaType})">
              {#if f.mediaType.startsWith("image/")}<ImageIcon size={12} />{:else}<FileText size={12} />{/if}
              <span class="cname">{f.name}</span>
              <span class="meta">{kb(f.bytes.length)}</span>
              <button class="x" aria-label="Remove {f.name}" title="Remove {f.name}" onclick={() => files.splice(j, 1)}><X size={12} /></button>
            </span>
          {/each}
        </div>
      {/if}
      <textarea
        bind:this={input}
        bind:value={text}
        onkeydown={onKey}
        oninput={grow}
        onpaste={onPaste}
        rows="1"
        placeholder={exited !== null ? "The chat has ended." : sideNow ? "Ask another side question…" : "Message Claude… (/btw asks a side question)"}
        title="Enter sends · Shift+Enter adds a line · Shift+Tab switches the mode · Alt+P switches Plan and Auto · Esc stops Claude"
        aria-label="Message to Claude"
        disabled={exited !== null}
      ></textarea>
      <div class="bar">
        <button class="icon tool" title="Attach files: images, PDF and text, 512 KB in total" aria-label="Attach files" disabled={exited !== null} onclick={() => picker.click()}><PixelIcon name="attachment" /></button>
        <input bind:this={picker} type="file" multiple hidden onchange={onPick} />
        <span class="pop">
          <button
            bind:this={modeButton}
            class="pick"
            class:warn={warnMode}
            aria-haspopup="menu"
            aria-expanded={menu === "mode"}
            title="Permission mode, effort and Ultracode (Shift+Tab switches the mode, Alt+P switches Plan and Auto)"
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
        {#if !noEffort && effortAt >= 0}
          <button class="pick effortpick" title="Effort: {effortNames[chat.effort]}. Change it in the mode menu." aria-label="Effort {effortNames[chat.effort]}" disabled={exited !== null} onclick={() => openMenu("mode")}><PixelIcon name="effort" />{effortNames[chat.effort]}</button>
        {/if}
        {#if chat.ultracode}
          <button class="badge" title="Ultracode is on: it uses many more tokens" onclick={() => openMenu("mode")}>Ultracode</button>
        {/if}
        {#if chat.agents.length > 0}
          <button
            class="pick"
            class:live={running > 0}
            aria-expanded={agentsShown}
            title="The agent map: the agents of this chat and their models"
            onclick={toggleAgents}
          ><PixelIcon name="agent" />{running > 0 ? `${running} running` : chat.agents.length === 1 ? "1 agent" : `${chat.agents.length} agents`}</button>
        {/if}
        <span class="spacer"></span>
        {#if cache.kind !== "unknown" && exited === null}
          <span class="cache" class:cold={cache.kind === "cold"} title={cacheText(cache)}>
            {cache.kind === "warm" ? `Cache ${cache.minutesLeft} min` : "Cache cold"}
          </span>
        {/if}
        {#if onHistory}
          <button class="icon tool" title="Past chats" aria-label="Past chats" onclick={onHistory}><PixelIcon name="history" /></button>
        {/if}
        {#if chat.busy && exited === null}
          <button class="stop" onclick={() => cmd({ op: "interrupt" })} title="Stop Claude (Esc)" aria-label="Stop Claude"><span class="stopico"><PixelIcon name="chat-stop" /></span>Stop</button>
        {/if}
        <button class="send" onclick={submit} title="Send (Enter)" aria-label="Send" disabled={exited !== null || (text.trim() === "" && files.length === 0)}><PixelIcon name="send" /></button>
      </div>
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
    position: sticky;
    top: -4px;
    z-index: 1;
    display: flex;
    align-items: center;
    gap: 8px;
    background: var(--chrome);
  }
  .ahead .link {
    border: 0;
    padding: 0;
    background: none;
    color: var(--text-secondary);
    font: inherit;
    text-decoration: underline;
    cursor: pointer;
  }
  .ahead .link:hover {
    color: var(--text-primary);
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
    /* The chat uses the semantic tokens of the Noir chat (app.css). */
    --border: var(--chat-border);
    position: relative;
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--chat-bg);
    color: var(--text-primary);
  }
  .hidden {
    display: none;
  }
  .log {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 12px 16px 8px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 14px;
    line-height: 1.6;
    overflow-anchor: none;
    scrollbar-gutter: stable;
  }
  .meta {
    font-size: 11px;
    color: var(--text-secondary);
  }
  /* The header stays at the top of the log while the output scrolls. The
     negative top covers the padding of the log. */
  .head {
    position: sticky;
    top: -12px;
    z-index: 2;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin: -12px -16px 8px;
    padding: 8px 16px;
    line-height: 1.35;
    cursor: default;
    background: var(--chat-bg);
    border-bottom: 1px solid var(--border);
  }
  .hchips {
    margin-left: auto;
    display: inline-flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .mcpchip.live {
    color: var(--accent);
    border-color: var(--accent);
  }
  .skilllist {
    flex-basis: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    font-size: 12px;
  }
  .skilllist code {
    padding: 0 6px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .activelist {
    flex-basis: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    font-size: 12px;
  }
  .activepill {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 0 6px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    font-family: var(--font-code, monospace);
  }
  .pulse {
    display: inline-flex;
    color: var(--success);
    animation: icon-pulse 1.8s ease-in-out infinite;
  }
  @keyframes icon-pulse {
    0%,
    100% {
      opacity: 0.6;
    }
    50% {
      opacity: 1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pulse {
      animation: none;
    }
  }
  .skilllist code.on {
    color: var(--accent);
    border-color: var(--accent);
  }
  .logo {
    display: inline-flex;
    color: var(--claude);
  }
  .mcpchip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font: inherit;
    font-size: 12px;
    color: var(--fg-muted);
    background: none;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 1px 6px;
    cursor: pointer;
  }
  .mcpchip:hover {
    color: var(--fg);
  }
  .mcpchip.warn {
    color: var(--attention);
    border-color: var(--attention);
  }
  .mcpchip.bad {
    color: var(--error);
    border-color: var(--error);
  }
  .plugin-done {
    margin: 0 0 10px;
  }
  .hlines {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .l1 {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: 13px;
  }
  .l1 strong {
    color: var(--fg-bright);
    font-weight: 600;
  }
  .l2 {
    display: flex;
    flex-wrap: wrap;
    gap: 0 6px;
  }
  .l2 span + span::before {
    content: "·";
    margin-right: 6px;
  }
  .sidetabs {
    display: flex;
    gap: 2px;
    padding: 4px 8px 0;
    border-bottom: 1px solid var(--border);
    overflow-x: auto;
    flex: none;
  }
  .sidetabs button {
    border: 0;
    background: none;
    color: var(--text-secondary);
    font: inherit;
    font-size: 12px;
    padding: 4px 8px;
    cursor: pointer;
  }
  .sidetabs > button.on,
  .stab.on {
    color: var(--text-primary);
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .stab {
    display: flex;
    align-items: center;
    max-width: 260px;
  }
  .stab > button:first-child {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .stab.on > button {
    color: var(--text-primary);
  }
  .sq {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .stab .x {
    padding: 4px;
  }
  .side .note {
    margin-top: 12px;
    font-size: 12px;
    color: var(--text-secondary);
  }
  .side .note.bad {
    color: var(--error);
  }
  .user.waiting {
    opacity: 0.6;
    box-shadow: inset 2px 0 0 var(--text-secondary);
  }
  .wait {
    font-size: 12px;
    color: var(--text-secondary);
  }
  .user {
    position: relative;
    margin-top: 20px;
    padding: 8px 12px;
    border-radius: 4px;
    background: var(--user-message-bg);
    box-shadow: inset 2px 0 0 var(--accent);
  }
  .utext {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--fg-bright);
  }
  /* A row of Claude: text, a tool, a card. The first row of a turn gets the mark. */
  .a {
    position: relative;
    padding-left: 24px;
    min-width: 0;
  }
  .a.start {
    margin-top: 16px;
  }
  /* Rows with a chevron start their text at the start of the prose. */
  .a > :global(details) {
    margin-left: -6px;
  }
  .mark {
    position: absolute;
    left: 0;
    top: 4px;
    display: inline-flex;
    color: var(--claude);
  }
  .text {
    padding: 0 2px;
  }
  .a:has(> .text) {
    padding-right: 28px;
  }
  /* 6px of gap between tool rows, 12px between a tool row and text. */
  .a:has(> .text) + .a,
  .a + .a:has(> .text) {
    margin-top: 6px;
  }
  .live :global(.md > :last-child)::after {
    content: "";
    display: inline-block;
    width: 6px;
    height: 1em;
    margin-left: 2px;
    vertical-align: text-bottom;
    background: var(--claude);
    opacity: 0.7;
  }
  .group summary,
  .perm.done summary {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 24px;
    padding: 0 6px 0 8px;
    border-radius: var(--radius);
    font-size: 12px;
    color: var(--text-secondary);
    cursor: pointer;
    list-style: none;
    user-select: none;
  }
  .group summary::-webkit-details-marker,
  .perm.done summary::-webkit-details-marker {
    display: none;
  }
  .group summary:hover,
  .perm.done summary:hover,
  .group[open],
  .perm.done[open] {
    background: var(--tool-bg);
    border-radius: var(--radius);
  }
  .chev {
    display: inline-flex;
    flex: none;
    margin-left: auto;
    opacity: 0.4;
    transition:
      transform var(--ease),
      opacity var(--ease);
  }
  summary:hover > .chev,
  summary:focus-visible > .chev,
  details[open] > summary .chev {
    opacity: 0.9;
  }
  details[open] > summary .chev {
    transform: rotate(90deg);
  }
  .gname {
    flex: none;
  }
  .gcount {
    flex: none;
  }
  .gsum {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font: 12px var(--font-code);
  }
  .gbody {
    padding: 0 0 4px 12px;
  }
  .perm.done .gbody {
    padding: 2px 8px 8px;
  }
  .perm.open,
  .perm.plan {
    padding: 8px 12px;
    border-radius: var(--radius);
    background: var(--tool-bg);
  }
  .perm.open {
    box-shadow: inset 2px 0 0 var(--attention);
  }
  .ph {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
  }
  .ph strong {
    color: var(--fg-bright);
    font-weight: 600;
  }
  .pico {
    display: inline-flex;
    flex: none;
  }
  .perm.open .pico {
    color: var(--attention);
  }
  .pdesc {
    margin-bottom: 6px;
    font-size: 13px;
  }
  .pcmd {
    margin: 0 0 8px;
    padding: 6px 8px;
    max-height: 320px;
    overflow: auto;
    background: var(--chat-bg);
    border-radius: 4px;
    font: 12px / 1.5 var(--font-code);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .plantext {
    margin-bottom: 8px;
    padding: 8px 10px;
    max-height: 420px;
    overflow: auto;
    background: var(--chat-bg);
    border-radius: 4px;
  }
  .stats {
    display: flex;
    gap: 12px;
    align-self: flex-start;
    margin: 6px 0 0 24px;
    font-size: 11px;
    line-height: 1.4;
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
    cursor: default;
  }
  .stats span {
    display: inline-flex;
    align-items: center;
    gap: 3px;
  }
  .note {
    padding-left: 24px;
    font-size: 12px;
    color: var(--text-secondary);
  }
  .working {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 8px;
    padding-left: 24px;
    font-size: 12px;
    color: var(--attention);
  }
  .working .pulse {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--attention);
    animation: pulse 1.4s ease-in-out infinite;
  }
  @keyframes pulse {
    50% {
      opacity: 0.3;
    }
  }
  .empty {
    margin: auto;
  }
  .pane.dragging {
    outline: 2px dashed var(--claude);
    outline-offset: -4px;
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
    padding: 8px 10px 0;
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
  .row {
    display: flex;
    gap: var(--space-1);
  }
  .allow {
    border-color: var(--accent);
    color: var(--fg-bright);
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
    flex: none;
    padding: 4px 12px 12px;
    background: var(--chat-bg);
    container-type: inline-size;
  }
  /* The send controls stay; in a narrow panel the details give way first. */
  .bar > :global(*) {
    flex: none;
  }
  .bar > .pop {
    flex: 0 1 auto;
    min-width: 0;
  }
  .bar > .pop > .pick {
    max-width: 100%;
  }
  /* The mode stays readable: the model name gives way first. */
  .bar > .pop:first-of-type {
    flex-shrink: 0;
  }
  @container (max-width: 520px) {
    .bar > .cache,
    .bar > .effortpick {
      display: none;
    }
  }
  @container (max-width: 340px) {
    .bar > .tool[aria-label="Past chats"] {
      display: none;
    }
  }
  /* The message box and its toolbar are one control. */
  .box {
    display: flex;
    flex-direction: column;
    background: var(--interactive-bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    transition: border-color var(--ease);
    cursor: text;
  }
  .box:focus-within {
    border-color: color-mix(in srgb, var(--accent) 55%, var(--border));
  }
  .box.off {
    opacity: 0.7;
  }
  textarea {
    display: block;
    width: 100%;
    box-sizing: border-box;
    resize: none;
    min-height: 44px;
    overflow-y: auto;
    font: 14px / 1.5 var(--font-ui);
    color: var(--text-primary);
    background: none;
    border: 0;
    padding: 10px 12px 4px;
  }
  textarea:focus-visible {
    outline: none;
  }
  textarea::placeholder {
    color: var(--text-secondary);
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 4px 6px 6px;
    cursor: default;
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
    max-width: 200px;
    min-height: 26px;
    padding: 0 6px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    border: 0;
    background: none;
    font-size: 12px;
    color: var(--text-secondary);
  }
  .pick:hover:not(:disabled),
  .pick[aria-expanded="true"] {
    background: var(--hover);
    color: var(--fg-bright);
  }
  .tool {
    min-width: 26px;
    min-height: 26px;
  }
  .send {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    min-height: 0;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: var(--accent);
    color: #fff;
  }
  .send:hover:not(:disabled) {
    background: var(--accent-soft);
  }
  .send:disabled {
    background: var(--hover);
    color: var(--text-secondary);
    opacity: 0.6;
  }
  .stop {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    min-height: 0;
    padding: 0 10px;
    border: 1px solid var(--fg-muted);
    border-radius: 6px;
    background: var(--chrome);
    color: var(--fg-bright);
    font-size: 12px;
  }
  .stop:hover {
    border-color: var(--fg-bright);
    background: var(--hover);
  }
  /* Sticks to the bottom of the log while newer output is below the view. */
  .jump {
    position: sticky;
    bottom: 4px;
    z-index: 5;
    align-self: center;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-top: -26px;
    min-height: 26px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 13px;
    background: var(--chrome);
    color: var(--fg-bright);
    font-size: 12px;
    box-shadow: 0 4px 14px rgb(0 0 0 / 45%);
  }
  .jump:hover {
    background: var(--hover);
  }
  /* The copy button of a message shows on hover and on keyboard focus. */
  .cbtn {
    position: absolute;
    top: 0;
    right: 0;
    min-width: 24px;
    min-height: 24px;
    opacity: 0;
    background: var(--chat-bg);
    transition: opacity var(--ease);
  }
  .user .cbtn {
    top: 4px;
    right: 4px;
    background: var(--user-message-bg);
  }
  .a:hover > .cbtn,
  .user:hover > .cbtn,
  .cbtn:focus-visible {
    opacity: 1;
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
  .stopico {
    display: inline-flex;
    color: var(--claude);
  }
</style>
