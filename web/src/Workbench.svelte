<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import AddRepo from "./AddRepo.svelte";
  import Confirm from "./Confirm.svelte";
  import { errorText, send } from "./lib/auth";
  import { filterItems } from "./lib/repofilter";
  import { endText } from "./lib/egress";
  import { currentEntry, daemonVersion, newBuild, versionLabel } from "./lib/update";
  import ShareRepo from "./ShareRepo.svelte";
  import TestStart from "./TestStart.svelte";
  import FlaskConical from "@lucide/svelte/icons/flask-conical";
  import PixelIcon from "./PixelIcon.svelte";
  import { Realtime } from "./lib/realtime";
  import { TermSocket } from "./lib/term";
  import { type EgressRequest, type Kind, kinds, type Repo, type SecretRequest, type SessionInfo } from "./lib/types";
  import NetworkPanel from "./NetworkPanel.svelte";
  import HostDrawer from "./HostDrawer.svelte";
  import { type Layout, type Preset, clamp, parseLayout, presetOf, presets } from "./lib/layout";
  import {
    type ChatActivity,
    claudeActive,
    parseNames,
    sessionColor,
    sessionKind,
    sessionLabel,
    tabState,
    tabStateText,
  } from "./lib/sessions";
  import Asterisk from "@lucide/svelte/icons/asterisk";
  import Braces from "@lucide/svelte/icons/braces";
  import ChevronLeft from "@lucide/svelte/icons/chevron-left";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ChevronsLeft from "@lucide/svelte/icons/chevrons-left";
  import ChevronsRight from "@lucide/svelte/icons/chevrons-right";
  import Columns2 from "@lucide/svelte/icons/columns-2";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import FolderGit2 from "@lucide/svelte/icons/folder-git-2";
  import LogOut from "@lucide/svelte/icons/log-out";
  import Maximize2 from "@lucide/svelte/icons/maximize-2";
  import Minimize2 from "@lucide/svelte/icons/minimize-2";
  import PanelLeft from "@lucide/svelte/icons/panel-left";
  import PanelRight from "@lucide/svelte/icons/panel-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Search from "@lucide/svelte/icons/search";
  import ShieldIcon from "@lucide/svelte/icons/shield";
  import ShieldAlert from "@lucide/svelte/icons/shield-alert";
  import SquareTerminal from "@lucide/svelte/icons/square-terminal";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import X from "@lucide/svelte/icons/x";
  import Editor from "./Editor.svelte";
  import Palette, { type Item } from "./Palette.svelte";
  import SearchDialog from "./SearchDialog.svelte";
  import FoldersPanel from "./FoldersPanel.svelte";
  import PortsPanel from "./PortsPanel.svelte";
  import RepoSettings from "./RepoSettings.svelte";
  import ViewPrefs from "./ViewPrefs.svelte";
  import { prefs } from "./lib/prefs.svelte";
  import SecretsPanel from "./SecretsPanel.svelte";
  import HousekeepingPanel from "./HousekeepingPanel.svelte";
  import ChatView from "./ChatView.svelte";
  import PastChats from "./PastChats.svelte";
  import type { ChatPast } from "./lib/chat";
  import Clock from "@lucide/svelte/icons/clock";
  import TermView from "./TermView.svelte";

  interface Props {
    user: string;
    onlogout: () => void;
    onexpired: () => void;
  }
  let { user, onlogout, onexpired }: Props = $props();

  let repos = $state<Repo[]>([]);
  let sessions = $state<Record<string, SessionInfo[]>>({});
  let selected = $state(localStorage.getItem("jad.repo") ?? "");
  let activeSession = $state<Record<string, number>>({});
  // The terminals that exist. A terminal stays when its tab or repo is not
  // shown, so a switch keeps its screen and its scrollback.
  let opened = $state<{ repo: string; session: number }[]>([]);
  let eventsUp = $state(false);
  let termUp = $state(false);
  let notice = $state("");
  let busy = $state("");
  let confirmStop = $state<Repo | null>(null);
  let sharing = $state<Repo | null>(null);
  let testing = $state<Repo | null>(null);
  let confirmRemove = $state<Repo | null>(null);
  let removeVolumes = $state(false);
  let adding = $state(false);
  let requests = $state<EgressRequest[]>([]);
  let secretRequests = $state<SecretRequest[]>([]);
  const views = ["workspace", "terminals", "editor", "network", "secrets", "folders", "ports", "settings", "housekeeping"] as const;
  const viewLabel = (v: string) => `${v[0]?.toUpperCase()}${v.slice(1)}`;
  type View = (typeof views)[number];
  const savedView = localStorage.getItem("jad.view");
  let view = $state<View>(views.find((v) => v === savedView) ?? "workspace");
  $effect(() => {
    localStorage.setItem("jad.view", view);
  });
  // The workspace view shows the editor and, at its right, the sessions.
  let withEditor = $derived(view === "editor" || view === "workspace");
  let withSessions = $derived(view === "terminals" || view === "workspace");
  let mainEl = $state<HTMLDivElement>();

  // Each repo has its own layout, kept in localStorage.
  let layouts = $state<Record<string, Layout>>({});
  let lay = $derived(layouts[selected] ?? parseLayout(localStorage.getItem(`jad.layout.${selected}`)));
  function setLayout(patch: Partial<Layout>, keep = true): void {
    const next = { ...lay, ...patch };
    layouts[selected] = next;
    if (keep) {
      localStorage.setItem(`jad.layout.${selected}`, JSON.stringify(next));
    }
  }
  function usePreset(p: Preset): void {
    if (view !== "workspace") {
      view = "workspace";
    }
    setLayout({ ...presets[p] });
  }
  let editorShown = $derived(withEditor && !(view === "workspace" && lay.max === "agents"));
  let sessionsShown = $derived(withSessions && !(view === "workspace" && lay.max === "editor"));

  // The splitter keeps the agent panel between 20 % and 80 % of the width.
  function drag(e: PointerEvent): void {
    const bar = e.currentTarget as HTMLElement;
    bar.setPointerCapture(e.pointerId);
    const move = (m: PointerEvent): void => {
      const box = mainEl?.getBoundingClientRect();
      if (box && box.width > 0) {
        setLayout({ side: Math.min(Math.max((box.right - m.clientX) / box.width, 0.2), 0.8) }, false);
      }
    };
    const up = (): void => {
      bar.removeEventListener("pointermove", move);
      bar.removeEventListener("pointerup", up);
      setLayout({});
    };
    bar.addEventListener("pointermove", move);
    bar.addEventListener("pointerup", up);
  }

  // An app window of the browser (jad open, or the installed app without
  // Window Controls Overlay) shows the icon and the name in its own title
  // bar. There the header does not show them a second time.
  const overlay = matchMedia("(display-mode: window-controls-overlay)");
  let inOverlay = $state(overlay.matches);
  overlay.addEventListener("change", (e) => {
    inOverlay = e.matches;
  });
  const appWindow = !window.toolbar.visible || matchMedia("(display-mode: standalone)").matches;
  let brandShown = $derived(!appWindow || inOverlay);

  let railMin = $state(localStorage.getItem("jad.rail") === "min");
  // The filter of the repo list. A repo that waits for an answer stays in
  // the list with each filter.
  let repoFilter = $state("");
  const waits = (id: string): boolean =>
    requests.some((q) => q.repo === id) || secretRequests.some((q) => q.repo === id);
  let shownRepos = $derived(
    railMin
      ? repos
      : filterItems(
          repos,
          repoFilter,
          (r) => `${r.name} ${r.path} ${stateOf(r).text}${r.host ? " host" : ""}`,
          (r) => waits(r.id),
        ),
  );
  function toggleRail(): void {
    railMin = !railMin;
    localStorage.setItem("jad.rail", railMin ? "min" : "full");
  }

  // The splitter keeps the repo list between 180 px and 480 px wide.
  let railWidth = $state(clamp(Number.parseInt(localStorage.getItem("jad.railWidth") ?? "", 10), 180, 480, 232));
  function dragRail(e: PointerEvent): void {
    const bar = e.currentTarget as HTMLElement;
    bar.setPointerCapture(e.pointerId);
    const move = (m: PointerEvent): void => {
      railWidth = Math.round(Math.min(Math.max(m.clientX, 180), 480));
    };
    const up = (): void => {
      bar.removeEventListener("pointermove", move);
      bar.removeEventListener("pointerup", up);
      localStorage.setItem("jad.railWidth", String(railWidth));
    };
    bar.addEventListener("pointermove", move);
    bar.addEventListener("pointerup", up);
  }

  // The host control drawer opens when a new request comes, and takes no focus.
  let drawer = $state(false);
  let lastPending = 0;

  // The names that the user gave to sessions, as "REPO/SESSION": name.
  let names = $state(parseNames(localStorage.getItem("jad.names")));

  // What + claude starts: the chat of ADR-010 or the terminal UI.
  let claudeChat = $state(localStorage.getItem("jad.claudeView") === "chat");
  function setClaudeChat(on: boolean): void {
    claudeChat = on;
    localStorage.setItem("jad.claudeView", on ? "chat" : "tui");
  }
  // What a click on + starts. A long press or a right click opens the menu.
  let plusKind = $state<Kind>(kinds.find((k) => k === localStorage.getItem("jad.plusKind")) ?? "claude");
  function setPlusKind(k: Kind): void {
    plusKind = k;
    localStorage.setItem("jad.plusKind", k);
  }
  function kindLabel(k: Kind): string {
    return `${k} ${k === "claude" && claudeChat ? "chat" : "session"}`;
  }
  let pressTimer: ReturnType<typeof setTimeout> | undefined;
  let pressLong = false;
  function plusDown(e: PointerEvent): void {
    if (e.button !== 0) return;
    pressLong = false;
    pressTimer = setTimeout(() => {
      pressLong = true;
      plusOpen = true;
    }, 450);
  }
  function plusUp(): void {
    clearTimeout(pressTimer);
  }
  function plusClick(): void {
    if (pressLong) {
      pressLong = false;
      return;
    }
    if (plusOpen) {
      plusOpen = false;
      return;
    }
    void newSession(plusKind);
  }
  let renaming = $state<number | null>(null);
  let renameText = $state("");
  function startRename(id: number): void {
    const s = list.find((x) => x.id === id);
    if (!s) {
      return;
    }
    renaming = id;
    renameText = sessionLabel(list, s, names, selected);
  }
  function endRename(save: boolean): void {
    if (renaming !== null && save) {
      const key = `${selected}/${renaming}`;
      const t = renameText.trim().slice(0, 64);
      if (t) {
        names[key] = t;
      } else {
        delete names[key];
      }
      localStorage.setItem("jad.names", JSON.stringify(names));
    }
    renaming = null;
  }
  function focusFirst(el: HTMLElement): void {
    el.focus();
  }
  function focusInput(el: HTMLInputElement): void {
    el.focus();
    el.select();
  }

  // What each open chat reports, and the sessions with output that the user did not see.
  let activity = $state<Record<string, ChatActivity>>({});
  let unread = $state<Record<string, boolean>>({});
  let compactTabs = $state(localStorage.getItem("jad.tabs") === "compact");
  function setCompactTabs(on: boolean): void {
    compactTabs = on;
    localStorage.setItem("jad.tabs", on ? "compact" : "full");
  }
  // The strip of session tabs scrolls with the < and > buttons and the wheel, without a scrollbar.
  let strip = $state<HTMLDivElement>();
  let canLeft = $state(false);
  let canRight = $state(false);
  function measureStrip(): void {
    if (!strip) return;
    canLeft = strip.scrollLeft > 0;
    canRight = strip.scrollLeft + strip.clientWidth < strip.scrollWidth - 1;
  }
  function scrollStrip(dir: -1 | 1): void {
    strip?.scrollBy({ left: dir * strip.clientWidth * 0.8, behavior: "smooth" });
  }
  function wheelStrip(e: WheelEvent): void {
    if (!strip || e.deltaY === 0 || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
    e.preventDefault();
    strip.scrollLeft += e.deltaY;
  }
  $effect(() => {
    const el = strip;
    if (!el) return;
    const ro = new ResizeObserver(measureStrip);
    ro.observe(el);
    const mo = new MutationObserver(measureStrip);
    mo.observe(el, { childList: true, subtree: true, characterData: true });
    measureStrip();
    return () => {
      ro.disconnect();
      mo.disconnect();
    };
  });
  $effect(() => {
    const id = current;
    const el = strip;
    if (!el || id === undefined) return;
    void tick().then(() => {
      el.querySelector<HTMLElement>(`[data-sid="${id}"]`)?.scrollIntoView({ inline: "nearest", block: "nearest" });
      measureStrip();
    });
  });
  function isShown(repoId: string, id: number): boolean {
    return sessionsShown && repoId === selected && (id === current || id === second);
  }
  function onChatState(repoId: string, id: number, a: ChatActivity): void {
    untrack(() => {
      const key = `${repoId}/${id}`;
      const prev = activity[key];
      activity[key] = a;
      if (prev && a.settled && a.count > prev.count && !isShown(repoId, id) && !unread[key]) {
        unread[key] = true;
      }
    });
  }
  function onTermActivity(repoId: string, id: number): void {
    untrack(() => {
      const key = `${repoId}/${id}`;
      if (!unread[key] && !isShown(repoId, id)) {
        unread[key] = true;
      }
    });
  }
  // A session that shows has no unread output.
  $effect(() => {
    for (const id of [current, second]) {
      const key = `${selected}/${id}`;
      if (id !== undefined && sessionsShown && untrack(() => unread[key])) {
        delete unread[key];
      }
    }
  });

  // The context menu of a session tab.
  let tabMenu = $state<{ id: number; x: number; y: number } | null>(null);
  function openTabMenu(e: MouseEvent, id: number): void {
    e.preventDefault();
    tabMenu = { id, x: e.clientX, y: e.clientY };
  }

  // A session to close that still runs: Confirm asks first.
  let confirmClose = $state<{ repo: string; id: number; label: string } | null>(null);

  /** Closes a session tab. A session that still runs asks first. With quick,
   * as for a middle click, only a session where Claude Code is active asks. */
  function askClose(id: number, quick = false): void {
    const s = list.find((x) => x.id === id);
    if (!s) {
      return;
    }
    const ask = quick
      ? claudeActive(s, tabState(s, repo?.guest.connected ?? false, s.kind === "chat" ? activity[`${selected}/${s.id}`] : undefined))
      : s.running;
    if (ask) {
      confirmClose = { repo: selected, id, label: sessionLabel(list, s, names, selected) };
    } else {
      void closeSession(selected, id);
    }
  }

  async function closeSession(repoID: string, id: number): Promise<void> {
    confirmClose = null;
    if (repoID === selected && id === current) {
      // The next tab to the right shows, else the one to the left.
      const i = list.findIndex((s) => s.id === id);
      const others = list.filter((s) => s.id !== id && s.id !== second);
      const next = others.find((s) => list.indexOf(s) > i) ?? others.at(-1);
      if (next) {
        activeSession[repoID] = next.id;
      }
    }
    if (splits[repoID] === id) {
      delete splits[repoID];
    }
    await act("Close the session", `/api/v1/repos/${repoID}/sessions/${id}`, undefined, "DELETE");
  }

  /** Shows the agent panel and puts the keyboard in the session that shows. */
  async function focusAgent(): Promise<void> {
    showSessions();
    await tick();
    const el = document.querySelector<HTMLElement>(
      ".side .slot:not(.hidden) textarea, .side .slot:not(.hidden) .xterm-helper-textarea",
    );
    el?.focus();
  }

  let plusOpen = $state(false);
  /** The repo whose past chats the dialog lists, or null. */
  let pastOf = $state<string | null>(null);
  // The second session of a split, for each repo, and the half that a tab click fills.
  let splits = $state<Record<string, number>>({});
  let slot = $state(0);

  function detach(id: number | undefined = current): void {
    if (id !== undefined) {
      window.open(`/#detach=${selected}/${id}`, `jad-${selected}-${id}`, "popup,width=960,height=640");
    }
  }
  // The repos with an editor. An editor stays while its repo runs, so its
  // tabs keep their text and their changes across switches.
  let editors = $state<string[]>([]);
  let editorRefs = $state<Record<string, Editor>>({});
  let palette = $state<{ title: string; placeholder: string; items: Item[]; pick: (i: Item) => void } | null>(null);
  let searching = $state(false);

  // The daemon of a new jad version serves a new client. A window that
  // stays open keeps the old one, so the status bar offers a reload.
  const entry = currentEntry();
  let stale = $state(false);
  // The version of the daemon. After an upgrade, it is newer than the client
  // until the reload.
  let version = $state("");
  async function loadVersion(): Promise<void> {
    version = await daemonVersion();
  }
  void loadVersion();
  async function checkBuild(): Promise<void> {
    if (!stale && (await newBuild(entry))) {
      stale = true;
    }
  }

  const rt = new Realtime(`wss://${location.host}/ws`, (up) => {
    eventsUp = up;
    if (!up) {
      void recheck();
    } else {
      // A new connection follows a restart of the daemon.
      void checkBuild();
      void loadVersion();
    }
  });
  const ts = new TermSocket(`wss://${location.host}/ws/term`, (up) => {
    termUp = up;
  });
  const sessionSubs = new Map<string, () => void>();

  async function recheck(): Promise<void> {
    const r = await fetch("/api/me");
    if (r.status === 401) {
      onexpired();
    }
  }

  // Each running repo has a subscription to its sessions.
  function syncSessionSubs(list: Repo[]): void {
    const running = new Set(
      list.filter((r) => r.state === "running").map((r) => r.id),
    );
    for (const [id, off] of sessionSubs) {
      if (!running.has(id)) {
        off();
        sessionSubs.delete(id);
        delete sessions[id];
        opened = opened.filter((o) => o.repo !== id);
      }
    }
    for (const id of running) {
      if (!sessionSubs.has(id)) {
        sessionSubs.set(
          id,
          rt.subscribe(`sessions/${id}`, (data) => {
            const list = (data as SessionInfo[]) ?? [];
            sessions[id] = list;
            const ids = new Set(list.map((s) => s.id));
            opened = opened.filter((o) => o.repo !== id || ids.has(o.session));
          }),
        );
      }
    }
  }

  onMount(() => {
    rt.subscribe("repos", (data) => {
      repos = (data as Repo[]) ?? [];
      syncSessionSubs(repos);
      if (!repos.some((r) => r.id === selected) && repos.length > 0) {
        select(repos[0]?.id ?? "");
      }
    });
    rt.subscribe("egress.requests", (data) => {
      requests = (data as EgressRequest[]) ?? [];
    });
    rt.subscribe("secrets.requests", (data) => {
      secretRequests = (data as SecretRequest[]) ?? [];
    });
    rt.connect();
    ts.connect();
    return () => {
      rt.close();
      ts.close();
    };
  });

  // An editor opens for the selected repo when it runs, and closes when its
  // container stops.
  $effect(() => {
    const ready = new Set(repos.filter((r) => r.state === "running" && r.guest.connected).map((r) => r.id));
    const keep = untrack(() => editors).filter((id) => ready.has(id));
    if (withEditor && ready.has(selected) && !keep.includes(selected)) {
      keep.push(selected);
    }
    if (keep.length !== untrack(() => editors).length || keep.some((id, i) => untrack(() => editors)[i] !== id)) {
      editors = keep;
    }
  });

  function select(id: string): void {
    selected = id;
    localStorage.setItem("jad.repo", id);
  }

  // Only opens the terminal: the active session stays. A new session is not in
  // the list until the topic sends it, and the fallback tab must not replace it.
  function show(repo: string, session: number): void {
    if (!opened.some((o) => o.repo === repo && o.session === session)) {
      opened.push({ repo, session });
    }
  }

  let repo = $derived(repos.find((r) => r.id === selected));
  let list = $derived(sessions[selected] ?? []);
  let current = $derived(
    list.some((s) => s.id === activeSession[selected])
      ? activeSession[selected]
      : list.at(-1)?.id,
  );

  let second = $derived.by(() => {
    const id = splits[selected];
    return id !== undefined && id !== current && list.some((s) => s.id === id) ? id : undefined;
  });

  // The tabs that show are terminals: make sure that they exist.
  $effect(() => {
    const repoID = selected;
    const id = current;
    const two = second;
    if (repoID && id !== undefined) {
      untrack(() => show(repoID, id));
    }
    if (repoID && two !== undefined) {
      untrack(() => show(repoID, two));
    }
  });

  function pick(id: number): void {
    if (second !== undefined && slot === 1) {
      if (id === current) {
        activeSession[selected] = second;
      }
      splits[selected] = id;
    } else {
      if (id === second && current !== undefined) {
        splits[selected] = current;
      }
      activeSession[selected] = id;
    }
  }

  function toggleSplit(): void {
    if (second !== undefined) {
      delete splits[selected];
      slot = 0;
      return;
    }
    const other = list.filter((s) => s.id !== current).at(-1);
    if (!other) {
      notice = "Open a second session to split the panel.";
      return;
    }
    splits[selected] = other.id;
  }

  $effect(() => {
    const n = requests.length + secretRequests.length;
    if (n > lastPending) {
      drawer = true;
    }
    lastPending = n;
  });

  // The egress rules of the selected repo, for the status bar.
  let ruleCount = $state<number | null>(null);
  $effect(() => {
    const id = selected;
    ruleCount = null;
    if (!id) {
      return;
    }
    return rt.subscribe(`egress.rules/${id}`, (d) => {
      ruleCount = ((d as unknown[]) ?? []).length;
    });
  });

  async function act(
    label: string,
    path: string,
    body?: unknown,
    method = "POST",
  ): Promise<Response | null> {
    busy = label;
    notice = "";
    try {
      const r = await send(path, method, body);
      if (!r.ok) {
        notice = `${label}: ${await errorText(r)}`;
        return null;
      }
      return r;
    } finally {
      busy = "";
    }
  }

  async function start(r: Repo): Promise<void> {
    await act(`Start ${r.name}`, `/api/v1/repos/${r.id}/start`);
  }

  async function stop(r: Repo): Promise<void> {
    confirmStop = null;
    await act(`Stop ${r.name}`, `/api/v1/repos/${r.id}/stop`);
  }

  async function remove(r: Repo, volumes: boolean): Promise<void> {
    confirmRemove = null;
    removeVolumes = false;
    await act(`Remove ${r.name}`, `/api/v1/repos/${r.id}${volumes ? "?volumes=true" : ""}`, undefined, "DELETE");
  }

  function added(id: string): void {
    adding = false;
    select(id);
  }

  async function newSession(k: Kind): Promise<void> {
    const r = repo;
    if (!r) {
      return;
    }
    plusOpen = false;
    showSessions();
    const resp = await act(`New ${k} session`, `/api/v1/repos/${r.id}/sessions`, {
      kind: sessionKind(k, claudeChat),
      cols: 100,
      rows: 30,
    });
    if (resp) {
      const info = (await resp.json()) as SessionInfo;
      activeSession[r.id] = info.id;
    }
  }

  /** Makes the session tabs show. */
  function showSessions(): void {
    if (!withSessions) {
      view = "terminals";
    } else if (view === "workspace" && lay.max === "editor") {
      setLayout({ max: "" });
    }
  }

  /** Shows a past chat: its session when it runs, else a new chat session
   * that resumes it (ADR-011). Returns an error text, or "". */
  async function resumeChat(repoId: string, p: ChatPast): Promise<string> {
    if (p.open) {
      pastOf = null;
      if (repoId === selected) {
        showSessions();
        pick(p.open);
      } else {
        activeSession[repoId] = p.open;
      }
      return "";
    }
    try {
      const r = await send(`/api/v1/repos/${repoId}/sessions`, "POST", {
        kind: "chat",
        cols: 100,
        rows: 30,
        resume: p.id,
      });
      if (!r.ok) {
        return await errorText(r);
      }
      const info = (await r.json()) as SessionInfo;
      pastOf = null;
      showSessions();
      activeSession[repoId] = info.id;
      return "";
    } catch (e) {
      return e instanceof Error ? e.message : String(e);
    }
  }

  // A login run opens in the agent panel, where the user follows its steps.
  function showLogin(repoId: string, session: number): void {
    view = "workspace";
    if (lay.max === "editor") {
      setLayout({ max: "" });
    }
    activeSession[repoId] = session;
  }

  let ready = $derived(repo?.state === "running" && repo.guest.connected);
  let pending = $derived(requests.length + secretRequests.length);

  /** The count of sessions of a repo whose process runs. */
  function agents(id: string): number {
    return (sessions[id] ?? []).filter((s) => s.running).length;
  }

  /** Opens a file of the selected repo in the editor, at a line if given. */
  async function openInEditor(path: string, line?: number, col?: number): Promise<void> {
    if (!withEditor) {
      view = "editor";
    } else if (view === "workspace" && lay.max === "agents") {
      setLayout({ max: "" });
    }
    // The editor of the repo mounts after the view switch.
    for (let i = 0; i < 3 && !editorRefs[selected]; i++) {
      await tick();
    }
    await editorRefs[selected]?.openAt(path, line, col);
  }

  /** Opens a file that a chat names, in the editor of the repo of the chat. */
  function openChatFile(repoId: string, path: string, line?: number, col?: number): void {
    if (repoId !== selected) {
      select(repoId);
    }
    void openInEditor(path, line, col);
  }

  async function quickOpen(): Promise<void> {
    const r = repo;
    if (!r || !ready) {
      return;
    }
    const resp = await fetch(`/api/v1/repos/${r.id}/files/all`);
    if (!resp.ok) {
      notice = `Quick open: ${await errorText(resp)}`;
      return;
    }
    const list = (await resp.json()) as { paths: string[] };
    palette = {
      title: `Open a file of ${r.name}`,
      placeholder: "File name",
      items: list.paths.map((p) => ({ id: p, label: p })),
      pick: (i) => {
        palette = null;
        void openInEditor(i.id);
      },
    };
  }

  function commandList(): (Item & { run: () => void })[] {
    const out: (Item & { run: () => void })[] = [];
    const add = (id: string, label: string, run: () => void, detail?: string) => out.push({ id, label, detail, run });
    for (const v of views) {
      add(`view.${v}`, `View: ${v[0]?.toUpperCase()}${v.slice(1)}`, () => (view = v));
    }
    add("layout.balanced", "Layout: Balanced", () => usePreset("balanced"), "Editor and agents side by side");
    add("layout.agents", "Layout: Agent focus", () => usePreset("agents"), "A large agent panel");
    add("layout.editor", "Layout: Editor focus", () => usePreset("editor"), "A large editor");
    add("host", "Host control: Show or hide", () => (drawer = !drawer), "Requests and grants");
    add("session.compact", compactTabs ? "Session tabs: Show names" : "Session tabs: Compact", () => setCompactTabs(!compactTabs), "Icons with their state, for many sessions");
    add("session.focus", "Session: Focus the agent", () => void focusAgent());
    add("rail", "Repos: Collapse or expand the list", toggleRail);
    for (const r of repos) {
      if (r.id !== selected) {
        add(`repo.${r.id}`, `Repo: ${r.name}`, () => select(r.id), r.path);
      }
    }
    const cur = repo;
    if (cur && ready) {
      add("file.open", "File: Quick open", () => void quickOpen(), "Ctrl-P in the editor");
      add("file.search", "File: Search in files", () => (searching = true), "Ctrl-Shift-F in the editor");
      for (const k of kinds) {
        add(`session.${k}`, `Session: New ${k}`, () => void newSession(k));
      }
      add("session.resume", "Session: Resume a past chat", () => (pastOf = cur.id));
      add("session.claudeView", claudeChat ? "Session: Claude opens as the terminal UI" : "Session: Claude opens as a chat", () => setClaudeChat(!claudeChat));
    }
    if (cur?.state === "running") {
      add("repo.stop", `Container: Stop ${cur.name}`, () => (confirmStop = cur));
    } else if (cur) {
      add("repo.start", `Container: Start ${cur.name}`, () => void start(cur));
      add("repo.remove", `Repo: Remove ${cur.name}`, () => (confirmRemove = cur));
    }
    add("repo.add", "Repo: Add repo", () => (adding = true));
    add("logout", "Log out", onlogout);
    return out;
  }

  function commands(): void {
    const list = commandList();
    palette = {
      title: "Commands",
      placeholder: "Command",
      items: list,
      pick: (i) => {
        palette = null;
        list.find((c) => c.id === i.id)?.run();
      },
    };
  }

  // Ctrl-Shift-P works in each view. Ctrl-P and Ctrl-Shift-F work in the
  // editor only: in a terminal they belong to the shell.
  function inEditor(e: KeyboardEvent): boolean {
    return withEditor && !(e.target instanceof Element && e.target.closest(".side"));
  }
  function onKey(e: KeyboardEvent): void {
    if (e.key === "Escape" && plusOpen) {
      plusOpen = false;
      return;
    }
    if (!(e.ctrlKey || e.metaKey) || e.altKey || palette || searching) {
      return;
    }
    const k = e.key.toLowerCase();
    if (e.shiftKey && k === "p") {
      e.preventDefault();
      e.stopPropagation();
      commands();
    } else if (inEditor(e) && !e.shiftKey && k === "p") {
      e.preventDefault();
      e.stopPropagation();
      void quickOpen();
    } else if (inEditor(e) && e.shiftKey && k === "f" && ready) {
      e.preventDefault();
      e.stopPropagation();
      searching = true;
    }
  }

  function stateOf(r: Repo): { text: string; cls: string } {
    if (r.state !== "running") {
      return { text: r.state, cls: "muted" };
    }
    return r.guest.connected
      ? { text: "running", cls: "ok" }
      : { text: "starting", cls: "warn" };
  }
</script>

<div class="shell" class:railmin={railMin} style:--rail-width="{railWidth}px">
  <header class="top">
    {#if brandShown}
      <img class="logo" src="/favicon.svg" alt="" width="22" height="22" />
      <strong class="brand">jad</strong>
      <span class="muted sub">Workbench</span>
    {/if}
    <span class="spacer"></span>
    <button class="find" onclick={commands}>
      <Search size={16} />
      <span>Search commands, repos, and layouts</span>
      <span class="spacer"></span>
      <kbd>Ctrl</kbd><kbd>Shift</kbd><kbd>P</kbd>
    </button>
    <span class="spacer"></span>
    <button
      class="hostbtn"
      class:pending={pending > 0}
      class:on={drawer}
      aria-pressed={drawer}
      title="Host control: requests and grants"
      onclick={() => (drawer = !drawer)}
    >
      {#if pending > 0}
        <ShieldAlert size={16} /> {pending} pending {pending === 1 ? "request" : "requests"}
      {:else}
        <ShieldIcon size={16} /> No pending request
      {/if}
    </button>
  </header>

  <nav class="rail" aria-label="Repos">
    <div class="railhead">
      {#if !railMin}<span>REPOS</span>{/if}
      <span class="spacer"></span>
      {#if !railMin}<button class="icon" title="Add repo" aria-label="Add repo" onclick={() => (adding = true)}><Plus size={16} /></button>{/if}
      <button class="icon" title={railMin ? "Expand the repo list" : "Collapse the repo list"} aria-label={railMin ? "Expand the repo list" : "Collapse the repo list"} onclick={toggleRail}>
        {#if railMin}<ChevronsRight size={16} />{:else}<ChevronsLeft size={16} />{/if}
      </button>
    </div>
    {#if !railMin && repos.length > 1}
      <div class="railfilter">
        <input
          type="search"
          placeholder="Filter repos"
          aria-label="Filter the repo list by name, path, or state"
          autocomplete="off"
          spellcheck="false"
          bind:value={repoFilter}
          onkeydown={(e) => {
            if (e.key === "Escape" && repoFilter !== "") {
              e.stopPropagation();
              repoFilter = "";
            }
          }}
        />
        {#if repoFilter.trim() !== ""}
          <span class="count" aria-live="polite">{shownRepos.length} of {repos.length}</span>
        {/if}
      </div>
    {/if}
    {#each shownRepos as r (r.id)}
      {@const st = stateOf(r)}
      {@const n = agents(r.id)}
      {@const asks = waits(r.id)}
      <div class="rrow" class:selected={r.id === selected}>
      <button class="repo" class:selected={r.id === selected} onclick={() => select(r.id)} title="{r.name}: {st.text}. {r.path}">
        <span class="ricon">
          {#if railMin}<span class="initial">{(r.name.match(/[\p{L}\p{N}]/u)?.[0] ?? "?").toUpperCase()}</span>{:else}<FolderGit2 size={16} />{/if}
          <span class="dot {st.cls}" aria-hidden="true"></span>
        </span>
        {#if !railMin}
          <span class="rtext">
            <span class="name">{r.name}</span>
            <span class="state">
              <span class={st.cls === "ok" ? "muted" : st.cls}>{st.text}</span>
              {#if r.host}<span class="hostmark" role="img" title="Host execution: runs on the host, without a container sandbox" aria-label="Host execution, no container sandbox"><PixelIcon name="host" /></span>{/if}
              {#if r.test_of}<span class="chip" title="A test container of {repos.find((x) => x.id === r.test_of)?.name ?? 'a removed repo'}: only that repo reaches it, with ssh {r.name}. {endText({ until: r.until }, Date.now())}.">test</span>{/if}
              {#if r.state === "running" && n > 0}<span class="chip">{n} {n === 1 ? "session" : "sessions"}</span>{/if}
              {#if asks}<span class="asks">waits for you</span>{/if}
            </span>
          </span>
        {/if}
      </button>
      {#if !railMin}
        <span class="racts">
          {#if repos.length > 1}
            <button class="icon px" data-action="share" title="Share the code of {r.name} with other containers, read-only and for a time" aria-label="Share {r.name}" onclick={() => (sharing = r)}><PixelIcon name="share" /></button>
          {/if}
          {#if r.state === "running" && !r.host && !r.test_of}
            <button class="icon" title="Start a test container of {r.name}: a second container with sshd that only {r.name} reaches" aria-label="Start a test container of {r.name}" onclick={() => (testing = r)}><FlaskConical size={14} /></button>
          {/if}
          {#if r.state === "running"}
            <button class="icon px" data-action="stop" disabled={busy !== ""} aria-busy={busy === `Stop ${r.name}`} title={r.host ? `Stop ${r.name} on the host` : `Stop the container of ${r.name}`} aria-label="Stop {r.name}" onclick={() => (confirmStop = r)}><PixelIcon name="stop" /></button>
          {:else}
            <button class="icon px" data-action="start" disabled={busy !== ""} aria-busy={busy === `Start ${r.name}`} title={r.host ? `Start ${r.name} on the host, without a sandbox` : `Start the container of ${r.name}`} aria-label="Start {r.name}" onclick={() => start(r)}><PixelIcon name="start" /></button>
            <button class="icon danger" disabled={busy !== ""} title="Remove {r.name} from jad" aria-label="Remove {r.name}" onclick={() => (confirmRemove = r)}><Trash2 size={14} /></button>
          {/if}
        </span>
      {/if}
      </div>
    {:else}
      {#if !railMin}
        {#if repos.length === 0}
          <p class="muted pad">No repo is registered.</p>
        {:else}
          <p class="muted pad">No repo matches the filter. <button class="link" onclick={() => (repoFilter = "")}>Clear</button></p>
        {/if}
      {/if}
    {/each}
    {#if railMin}
      <button class="icon addmin" title="Add repo" aria-label="Add repo" onclick={() => (adding = true)}><Plus size={16} /></button>
    {/if}
  </nav>
  {#if !railMin}
    <div class="railsplit" role="separator" aria-orientation="vertical" aria-label="Width of the repo list" title="Drag to resize, double-click for the default width" onpointerdown={dragRail} ondblclick={() => { railWidth = 232; localStorage.removeItem("jad.railWidth"); }}></div>
  {/if}

  <section class="work">
    {#if repo}
      <div class="bar">
        <strong class="rname">{repo.name}</strong>
        <span class="muted path">{repo.path}</span>
        {#if repo.host}
          <span class="hosttag" role="status" title="Host execution: agents, builds, git hooks and language servers in this repo run as your user, with your files and network. No sandbox.">
            <PixelIcon name="host" /> Host · no sandbox
          </span>
        {:else}
          <span class="sandtag" title="Sandboxed execution: agents and tools run in the container of the repo, with the network rules and folder grants of jad.">
            <ShieldIcon size={13} aria-hidden="true" /> Container
          </span>
        {/if}
        <span class="spacer"></span>
        {#if view === "workspace"}
          {@const pr = lay.max === "" ? presetOf(lay) : ""}
          <div class="presets" role="group" aria-label="Layout">
            <button class="icon" class:on={pr === "balanced"} title="Balanced: editor and agents side by side" aria-label="Balanced layout" onclick={() => usePreset("balanced")}><Columns2 size={16} /></button>
            <button class="icon" class:on={pr === "agents"} title="Agent focus: a large agent panel" aria-label="Agent focus layout" onclick={() => usePreset("agents")}><PanelRight size={16} /></button>
            <button class="icon" class:on={pr === "editor"} title="Editor focus: a large editor" aria-label="Editor focus layout" onclick={() => usePreset("editor")}><PanelLeft size={16} /></button>
          </div>
        {/if}
        <div class="views" role="tablist" aria-label="View">
          {#each views as v (v)}
            <button role="tab" aria-selected={view === v} class:on={view === v} aria-label={viewLabel(v)} title={viewLabel(v)} onclick={() => (view = v)}><PixelIcon name={v} />{#if prefs.tabLabels}<span>{viewLabel(v)}</span>{/if}</button>
          {/each}
        </div>
      </div>
    {/if}

    <div class="main" bind:this={mainEl}>
      {#each editors as id (id)}
        {@const er = repos.find((x) => x.id === id)}
        {#if er}
          {@const el = layouts[id] ?? parseLayout(localStorage.getItem(`jad.layout.${id}`))}
          <div class="network" class:hidden={!editorShown || id !== selected}>
            <Editor
              bind:this={editorRefs[id]}
              {rt}
              repo={er}
              active={editorShown && id === selected}
              explorerOpen={el.explorerOpen}
              explorerWidth={el.explorer}
              maximized={view === "workspace" && el.max === "editor"}
              onexplorer={(open, width) => setLayout(width === undefined ? { explorerOpen: open } : { explorerOpen: open, explorer: width }, width === undefined)}
              onmaximize={() => (view === "workspace" ? setLayout({ max: lay.max === "editor" ? "" : "editor" }) : (view = "workspace"))}
              onsearch={() => (searching = true)}
              onquickopen={() => void quickOpen()}
              onfocusagent={() => void focusAgent()}
            />
          </div>
        {/if}
      {/each}
      {#if repo && editorShown && !(repo.state === "running" && repo.guest.connected)}
        <p class="muted pad">{repo.host ? "The editor reads the files through the guest on the host. Start the repo to edit." : "The editor reads the files through the container. Start the container to edit."}</p>
      {/if}
      {#if repo?.host && (view === "network" || view === "folders" || view === "ports")}
        <div class="network">
          <div class="hostnote">
            <h3><PixelIcon name="host" /> Host repo: no sandbox</h3>
            <p>{repo.name} runs on the host as your user, not in a container (ADR-014).</p>
            {#if view === "network"}
              <p>Its processes have the full network of the host. Network rules and requests do not apply.</p>
            {:else if view === "folders"}
              <p>Its processes reach all your files. Folder grants do not apply.</p>
            {:else}
              <p>Its processes listen on the host. Open a dev server at <code>http://127.0.0.1:PORT</code> without a forward.</p>
            {/if}
          </div>
        </div>
      {:else if repo && view === "network"}
        <div class="network"><NetworkPanel {rt} {repo} /></div>
      {/if}
      {#if repo && view === "secrets"}
        <div class="network"><SecretsPanel {rt} {repo} {repos} onlogin={showLogin} /></div>
      {/if}
      {#if repo && !repo.host && view === "folders"}
        <div class="network"><FoldersPanel {rt} {repo} /></div>
      {/if}
      {#if repo && !repo.host && view === "ports"}
        <div class="network"><PortsPanel {rt} {repo} /></div>
      {/if}
      {#if view === "settings"}
        <div class="network setview">
          <ViewPrefs {claudeChat} onclaudechat={setClaudeChat} {plusKind} onpluskind={setPlusKind} {kindLabel} />
          {#if repo && !repo.host}
            <RepoSettings {repo} {repos} />
          {:else if repo}
            <h2 class="sethead">Settings of {repo.name}</h2>
            <div class="hostnote">
              <h3><PixelIcon name="host" /> Host repo: no sandbox</h3>
              <p>{repo.name} runs on the host as your user, not in a container (ADR-014).</p>
              <p>The git mode, the host skills mount, the logins of jad and the home volume do not apply. The agents use your own logins and settings on the host.</p>
            </div>
          {/if}
        </div>
      {/if}
      {#if view === "housekeeping"}
        <div class="network"><HousekeepingPanel /></div>
      {/if}
      {#if view === "workspace" && lay.max === ""}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="split" title="Drag to resize" onpointerdown={drag}></div>
      {/if}
      <div
        class="side"
        class:hidden={!sessionsShown}
        class:full={view === "terminals" || lay.max === "agents"}
        style:width={view === "workspace" && lay.max === "" ? `${lay.side * 100}%` : undefined}
        aria-label="Agent sessions"
      >
        {#if repo?.state === "running"}
          <div class="atabs">
            {#if canLeft || canRight}
              <button class="icon tscroll" title="Scroll the tabs to the left" aria-label="Scroll the tabs to the left" disabled={!canLeft} onclick={() => scrollStrip(-1)}><ChevronLeft size={16} /></button>
            {/if}
            <div class="tstrip" role="tablist" bind:this={strip} onscroll={measureStrip} onwheel={wheelStrip}>
            {#each list as s (s.id)}
              {@const label = sessionLabel(list, s, names, selected)}
              {@const tint = sessionColor(s.color)}
              {#if renaming === s.id}
                <input
                  class="rename"
                  aria-label="Name of the session"
                  maxlength="64"
                  bind:value={renameText}
                  use:focusInput
                  onkeydown={(e) => {
                    if (e.key === "Enter") endRename(true);
                    if (e.key === "Escape") endRename(false);
                  }}
                  onblur={() => endRename(true)}
                />
              {:else}
                {@const key = `${selected}/${s.id}`}
                {@const st = tabState(s, repo.guest.connected, s.kind === "chat" ? activity[key] : undefined)}
                <button
                  role="tab"
                  data-sid={s.id}
                  aria-selected={s.id === current || s.id === second}
                  class="atab k-{s.kind}"
                  class:selected={s.id === current || s.id === second}
                  class:tinted={tint !== null}
                  class:compact={compactTabs}
                  class:unread={unread[key]}
                  style:--tab-color={tint}
                  title="{label} ({tabStateText[st]}{unread[key] ? ', new output' : ''}): {s.argv.join(' ')}. Double-click or right-click to rename, middle-click to close."
                  aria-label="{label}, {tabStateText[st]}{unread[key] ? ', new output' : ''}"
                  onclick={() => pick(s.id)}
                  ondblclick={() => startRename(s.id)}
                  oncontextmenu={(e) => openTabMenu(e, s.id)}
                  onmousedown={(e) => {
                    if (e.button === 1) e.preventDefault();
                  }}
                  onauxclick={(e) => {
                    if (e.button !== 1) return;
                    e.preventDefault();
                    askClose(s.id, true);
                  }}
                >
                  {#if s.kind === "claude" || s.kind === "chat" || s.kind === "login-claude"}<Asterisk size={14} />{:else if s.kind === "codex" || s.kind === "login-codex"}<Braces size={14} />{:else}<SquareTerminal size={14} />{/if}
                  {#if !compactTabs}<span class="tlabel">{label}</span>{/if}
                  {#if st !== "running"}<span class="sdot st-{st}" aria-hidden="true"></span>{/if}
                  {#if !s.running && !compactTabs}<span class="muted">exit {s.exit_code}</span>{/if}
                  {#if unread[key]}<span class="udot" aria-hidden="true"></span>{/if}
                </button>
              {/if}
            {/each}
            </div>
            {#if canLeft || canRight}
              <button class="icon tscroll" title="Scroll the tabs to the right" aria-label="Scroll the tabs to the right" disabled={!canRight} onclick={() => scrollStrip(1)}><ChevronRight size={16} /></button>
            {/if}
            <div class="plus">
              <button
                class="icon plusbtn"
                title="New {kindLabel(plusKind)}. Hold or right-click for more."
                aria-label="New {kindLabel(plusKind)}"
                aria-haspopup="menu"
                aria-expanded={plusOpen}
                disabled={busy !== "" || !repo.guest.connected}
                onpointerdown={plusDown}
                onpointerup={plusUp}
                onpointerleave={plusUp}
                onpointercancel={plusUp}
                onclick={plusClick}
                oncontextmenu={(e) => {
                  e.preventDefault();
                  clearTimeout(pressTimer);
                  plusOpen = true;
                }}><Plus size={16} /></button>
              {#if plusOpen}
                <div class="menu" role="menu">
                  {#each kinds as k (k)}
                    <button role="menuitem" onclick={() => newSession(k)}>
                      {#if k === "claude"}<Asterisk size={14} />{:else if k === "codex"}<Braces size={14} />{:else}<SquareTerminal size={14} />{/if}
                      New {kindLabel(k)}
                    </button>
                  {/each}
                  <span class="mhead">A click on + starts</span>
                  {#each kinds as k (k)}
                    <button role="menuitemradio" aria-checked={plusKind === k} onclick={() => { setPlusKind(k); plusOpen = false; }} title="A click on + starts a new {kindLabel(k)}">
                      <span class="check">{plusKind === k ? "✓" : ""}</span>
                      {k.charAt(0).toUpperCase() + k.slice(1)}
                    </button>
                  {/each}
                  <button role="menuitem" class="sep" onclick={() => { plusOpen = false; pastOf = repo.id; }} title="Continue a past Claude chat of this repo in a new chat session">
                    <Clock size={14} />
                    Resume a past chat…
                  </button>
                  <button role="menuitemcheckbox" aria-checked={claudeChat} onclick={() => setClaudeChat(!claudeChat)} title="Claude as a chat with messages, tool cards and permission prompts, or as its terminal UI">
                    <span class="check">{claudeChat ? "✓" : ""}</span>
                    Claude as a chat
                  </button>
                  <button role="menuitemcheckbox" aria-checked={compactTabs} onclick={() => setCompactTabs(!compactTabs)} title="Show the session tabs as icons with their state, for many sessions">
                    <span class="check">{compactTabs ? "✓" : ""}</span>
                    Compact tabs
                  </button>
                </div>
              {/if}
            </div>
            <span class="spacer"></span>
            <button class="icon" class:on={second !== undefined} title={second !== undefined ? "Show one session" : "Split: show two sessions side by side"} aria-label="Split" disabled={list.length < 2} onclick={toggleSplit}><Columns2 size={16} /></button>
            <button class="icon" title="Rename the session" aria-label="Rename the session" disabled={current === undefined} onclick={() => current !== undefined && startRename(current)}><Pencil size={16} /></button>
            <button class="icon" title="Open the session in a new window" aria-label="Detach the session" disabled={current === undefined} onclick={() => detach()}><ExternalLink size={16} /></button>
            {#if view === "workspace"}
              <button class="icon" title={lay.max === "agents" ? "Restore the layout" : "Maximize the agent panel"} aria-label={lay.max === "agents" ? "Restore the layout" : "Maximize the agent panel"} onclick={() => setLayout({ max: lay.max === "agents" ? "" : "agents" })}>
                {#if lay.max === "agents"}<Minimize2 size={16} />{:else}<Maximize2 size={16} />{/if}
              </button>
            {/if}
          </div>
        {/if}
        <div class="panes" class:two={second !== undefined}>
          {#each opened as o (`${o.repo}/${o.session}`)}
            {@const shown = sessionsShown && o.repo === selected && (o.session === current || o.session === second)}
            {@const half = o.session === second ? 1 : 0}
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div class="slot" class:hidden={!shown} class:focused={second !== undefined && slot === half} style:order={half} onfocusin={() => (slot = half)}>
              {#if sessions[o.repo]?.find((x) => x.id === o.session)?.kind === "chat"}
                <ChatView sock={ts} repo={o.repo} session={o.session} guestOld={repos.find((r) => r.id === o.repo)?.guest_old ?? false} active={shown} focus={half === slot || second === undefined} onHistory={() => (pastOf = o.repo)} onOpenFile={(p, l, c) => openChatFile(o.repo, p, l, c)} onstate={(a) => onChatState(o.repo, o.session, a)} />
              {:else}
                <TermView sock={ts} repo={o.repo} session={o.session} active={shown} focus={half === slot || second === undefined} onactivity={() => onTermActivity(o.repo, o.session)} />
              {/if}
            </div>
          {/each}
          {#if !repo}
            <p class="muted pad">Select a repo.</p>
          {:else if repo.state !== "running"}
            <p class="muted pad">The container is stopped. Start it to open a session.</p>
          {:else if !repo.guest.connected}
            <p class="warn pad">The container runs, and its guest is not connected yet.</p>
          {:else if list.length === 0}
            <p class="muted pad">No session runs. Click + to start Claude, Codex, or a shell.</p>
          {/if}
        </div>
      </div>
    </div>
    {#if drawer}
      <HostDrawer {rt} {repo} {repos} {requests} {secretRequests} onclose={() => (drawer = false)} />
    {/if}
  </section>

  <footer class="status">
    {#if repo}
      <span class="brandname">◆ {repo.name}</span>
      <span class="muted">{stateOf(repo).text}</span>
      {#if repo.run_git_mode || repo.git_mode}<span class="muted">git {repo.run_git_mode || repo.git_mode}</span>{/if}
      {#if repo.guest_old}<span class="warn" title="An older build of jad started the guest of this repo. Stop and start the repo to use the new guest.">older guest: restart the repo</span>{/if}
      <span class="muted" title="Unknown hosts wait for your answer">egress: ask{ruleCount !== null ? `, ${ruleCount} ${ruleCount === 1 ? "rule" : "rules"}` : ""}</span>
    {/if}
    <span class="spacer"></span>
    <span class="muted">{repos.filter((r) => r.state === "running").length} running repos</span>
    <span class="muted">{Object.keys(sessions).reduce((n, id) => n + agents(id), 0)} sessions</span>
    {#if pending > 0}<span class="warn">{pending} pending</span>{/if}
    <span class="spacer"></span>
    {#if stale}
      <button class="update" title="This window runs the client of an older jad. Save your files, then reload." onclick={() => location.reload()}>
        <RefreshCw size={13} /> New version of jad: Reload
      </button>
    {/if}
    {#if busy}<span class="muted">{busy}</span>{/if}
    {#if notice}<span class="error" role="alert">{notice}</span>{/if}
    {#if eventsUp && termUp}
      <span class="muted">connected</span>
    {:else}
      {#if !eventsUp}<span class="warn">events reconnecting</span>{/if}
      {#if !termUp}<span class="warn">terminals reconnecting</span>{/if}
    {/if}
    {#if version}<span class="muted" title="The version of the jad daemon">jad {versionLabel(version)}</span>{/if}
    <span class="muted">{user}</span>
    <button class="icon" title="Log out" aria-label="Log out" onclick={onlogout}><LogOut size={14} /></button>
  </footer>
</div>

{#if sharing}
  <ShareRepo repo={sharing} {repos} onclose={() => (sharing = null)} />
{/if}
{#if testing}
  <TestStart repo={testing} onclose={() => (testing = null)} />
{/if}
{#if confirmStop}
  {@const r = confirmStop}
  <Confirm
    title="Stop the container of {r.name}?"
    text="Each session in the container ends, with its processes and its output. Editor tabs of the repo close, also with changes that are not saved. The home volume and the scratch directory stay."
    action="Stop container"
    onconfirm={() => stop(r)}
    oncancel={() => (confirmStop = null)}
  />
{/if}

{#if confirmClose}
  {@const cc = confirmClose}
  <Confirm
    title="End {cc.label}?"
    text="The session still runs. Its process ends, and its output goes."
    action="End session"
    onconfirm={() => closeSession(cc.repo, cc.id)}
    oncancel={() => (confirmClose = null)}
  />
{/if}

{#if confirmRemove}
  {@const r = confirmRemove}
  <Confirm
    title="Remove {r.name} from jad?"
    text="The directory {r.path} and its files stay. jad forgets the repo, its egress rules, its secret grants, and its agent logins."
    action={removeVolumes ? "Remove and delete data" : "Remove repo"}
    onconfirm={() => remove(r, removeVolumes)}
    oncancel={() => {
      confirmRemove = null;
      removeVolumes = false;
    }}
  >
    <label class="check">
      <input type="checkbox" bind:checked={removeVolumes} />
      Also delete the home volume jad-home-{r.id} (the agent logins, shell history, and caches) and the scratch directory.
    </label>
  </Confirm>
{/if}

<svelte:window
  onkeydowncapture={onKey}
  onfocus={() => void checkBuild()}
  onclick={(e) => {
    if (plusOpen && !(e.target instanceof Element && e.target.closest(".plus"))) {
      plusOpen = false;
    }
    if (tabMenu && !(e.target instanceof Element && e.target.closest(".tabmenu"))) {
      tabMenu = null;
    }
  }}
/>

{#if tabMenu}
  {@const tm = tabMenu}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div
    class="menu tabmenu"
    role="menu"
    tabindex="-1"
    style:left="{tm.x}px"
    style:top="{tm.y}px"
    onkeydown={(e) => {
      if (e.key === "Escape") tabMenu = null;
    }}
  >
    <button role="menuitem" use:focusFirst onclick={() => { tabMenu = null; startRename(tm.id); }}><Pencil size={14} />Rename…</button>
    <button role="menuitem" onclick={() => { tabMenu = null; detach(tm.id); }}><ExternalLink size={14} />Open in a new window</button>
    {#if view === "workspace"}
      <button role="menuitem" onclick={() => { tabMenu = null; pick(tm.id); setLayout({ max: lay.max === "agents" ? "" : "agents" }); }}>
        {#if lay.max === "agents"}<Minimize2 size={14} />Restore the layout{:else}<Maximize2 size={14} />Maximize the agent panel{/if}
      </button>
    {/if}
    <button role="menuitem" onclick={() => { tabMenu = null; askClose(tm.id); }}><X size={14} />Close</button>
    <button role="menuitemcheckbox" aria-checked={compactTabs} class="sep" onclick={() => { tabMenu = null; setCompactTabs(!compactTabs); }}>
      <span class="check">{compactTabs ? "✓" : ""}</span>Compact tabs
    </button>
  </div>
{/if}

{#if palette}
  {@const pl = palette}
  <Palette title={pl.title} placeholder={pl.placeholder} items={pl.items} onpick={pl.pick} onclose={() => (palette = null)} />
{/if}

{#if searching && repo}
  <SearchDialog
    {repo}
    onpick={(m) => {
      searching = false;
      void openInEditor(m.path, m.line, m.col);
    }}
    onclose={() => (searching = false)}
  />
{/if}

{#if pastOf}
  {@const id = pastOf}
  <PastChats repo={id} onresume={(p) => resumeChat(id, p)} onclose={() => (pastOf = null)} />
{/if}

{#if adding}
  <AddRepo onadded={added} onclose={() => (adding = false)} />
{/if}

<style>
  .shell {
    display: grid;
    grid-template: "top top" auto "rail work" 1fr "status status" auto / var(--rail-width, 232px) 1fr;
    height: 100dvh;
  }
  .shell.railmin {
    grid-template-columns: 48px 1fr;
  }
  .top {
    grid-area: top;
    display: flex;
    align-items: center;
    gap: var(--space-2);
    height: 40px;
    padding: 0 var(--space-2) 0 calc(var(--space-2) * 2);
    background: var(--chrome);
    border-bottom: 1px solid var(--border);
  }
  /* Installed app with Window Controls Overlay: the header is the title bar.
     It leaves the area of the window buttons free, and drags the window. */
  @media (display-mode: window-controls-overlay) {
    .top {
      height: max(40px, env(titlebar-area-height, 40px));
      padding-left: calc(env(titlebar-area-x, 0px) + var(--space-2) * 2);
      padding-right: calc(100vw - env(titlebar-area-x, 0px) - env(titlebar-area-width, 100vw) + var(--space-2));
      -webkit-app-region: drag;
    }
    .top button {
      -webkit-app-region: no-drag;
    }
  }
  .logo {
    width: 22px;
    height: 22px;
    image-rendering: pixelated;
  }
  .brand {
    color: var(--fg-bright);
    font-size: 16px;
    font-weight: 600;
    letter-spacing: 0.01em;
  }
  .sub {
    padding-left: var(--space-1);
  }
  .find {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: min(440px, 40vw);
    height: 28px;
    background: var(--bg);
    color: var(--fg-muted);
  }
  .find:hover {
    color: var(--fg);
  }
  .hostbtn {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    background: none;
    border-color: transparent;
    color: var(--fg-muted);
  }
  .hostbtn.pending {
    color: var(--attention);
    border-color: var(--attention);
  }
  .hostbtn.on {
    background: var(--hover);
  }
  /* The splitter lies over the right edge of the repo list. */
  .railsplit {
    grid-area: rail;
    justify-self: end;
    z-index: 1;
    width: 4px;
    margin-right: -2px;
    cursor: col-resize;
    transition: background-color var(--ease);
  }
  .railsplit:hover {
    background: var(--accent);
  }
  .rail {
    grid-area: rail;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
    background: var(--surface);
    border-right: 1px solid var(--border);
  }
  .railhead {
    display: flex;
    align-items: center;
    gap: 2px;
    height: 34px;
    flex: none;
    padding: 0 var(--space-1) 0 var(--space-2);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.08em;
    color: var(--fg-muted);
  }
  .update {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 0 6px;
    border: 1px solid var(--attention);
    border-radius: 4px;
    background: none;
    color: var(--attention);
    font: inherit;
    cursor: pointer;
  }
  .railfilter {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    flex: none;
    padding: 0 var(--space-2) var(--space-1);
  }
  .railfilter input {
    flex: 1;
    min-width: 0;
    height: 24px;
    padding: 0 6px;
    font: inherit;
    font-size: 12px;
    color: var(--fg);
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .railfilter .count {
    flex: none;
    font-size: 11px;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    cursor: pointer;
    text-decoration: underline;
  }
  .railmin .railhead {
    justify-content: center;
    padding: 0;
  }
  .repo {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    min-height: 46px;
    flex: none;
    padding: var(--space-1) var(--space-2);
    border: 0;
    border-left: 2px solid transparent;
    border-radius: 0;
    background: none;
    color: var(--fg);
    text-align: left;
  }
  .rrow {
    position: relative;
    flex: none;
  }
  /* The actions of a row show on the selected row, on hover, and on
     keyboard focus, so the list stays calm. */
  .racts {
    position: absolute;
    top: 50%;
    right: var(--space-1);
    display: flex;
    gap: 2px;
    transform: translateY(-50%);
    opacity: 0;
    transition: opacity var(--ease);
  }
  .rrow.selected .racts,
  .rrow:hover .racts,
  .rrow:focus-within .racts {
    opacity: 1;
  }
  .rrow:hover .repo {
    background: var(--hover);
  }
  .rrow.selected .repo {
    background: var(--selection);
  }
  .rrow.selected .repo,
  .rrow:hover .repo,
  .rrow:focus-within .repo {
    padding-right: 92px;
  }
  .racts .icon {
    width: 26px;
    height: 26px;
    background: var(--chrome);
  }
  .racts .danger:not(:disabled):hover {
    color: var(--error);
  }
  /* The collapsed rail has no row actions, so no row reserves room for
     them; the selector outranks the padding rules of the rows above. */
  .railmin .rrow .repo {
    justify-content: center;
    padding: 0;
  }
  /* The collapsed rail shows the first letter of the repo name, so the
     rows differ without a hover. */
  .initial {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    border: 1px solid var(--border);
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    line-height: 1;
  }
  .repo.selected .initial {
    border-color: var(--accent);
  }
  .rrow.selected .ricon .dot {
    border-color: var(--selection);
  }
  .repo:hover {
    background: var(--hover);
  }
  .repo.selected {
    background: var(--selection);
    border-left-color: var(--accent);
  }
  .ricon {
    position: relative;
    display: inline-flex;
    color: var(--fg-muted);
  }
  .repo.selected .ricon {
    color: var(--fg-bright);
  }
  .ricon .dot {
    position: absolute;
    right: -3px;
    bottom: -2px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--fg-muted);
    border: 1px solid var(--surface);
  }
  .ricon .dot.ok {
    background: var(--success);
  }
  .ricon .dot.warn {
    background: var(--attention);
  }
  .rtext {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .name {
    color: var(--fg-bright);
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* In a narrow rail, a whole chip moves to the next line; its text
     never breaks. */
  .state {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 6px;
    align-items: center;
    font-size: 12px;
  }
  .state > * {
    white-space: nowrap;
  }
  .chip {
    padding: 0 5px;
    border: 1px solid var(--border);
    border-radius: 4px;
    color: var(--fg-muted);
    font-size: 11px;
    white-space: nowrap;
  }
  .asks {
    color: var(--attention);
  }
  /* A host repo has no sandbox: a steady caution, not an alarm. */
  .hostmark {
    display: inline-flex;
    color: var(--host);
  }
  .hosttag,
  .sandtag {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin-left: var(--space-1);
    padding: 0 6px;
    border: 1px solid var(--host);
    border-radius: 4px;
    color: var(--host);
    font-size: 12px;
    font-weight: 500;
    white-space: nowrap;
  }
  /* Sandboxed execution: a quiet neutral mark, so that the host warning stands out. */
  .sandtag {
    border-color: var(--border);
    color: var(--fg-muted);
    font-weight: 400;
  }
  .hostnote {
    max-width: 640px;
    padding: var(--space-2);
  }
  .hostnote h3 {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 0 var(--space-1);
    font-size: 14px;
    color: var(--host);
  }
  .hostnote p {
    margin: 0 0 var(--space-1);
  }
  .addmin {
    align-self: center;
    margin-top: var(--space-1);
  }
  .check {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
  }
  .work {
    grid-area: work;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-height: 36px;
    padding: 0 var(--space-2);
    background: var(--chrome);
    border-bottom: 1px solid var(--border);
  }
  .rname {
    color: var(--fg-bright);
    font-weight: 500;
  }
  .path {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .presets .icon.on {
    background: var(--hover);
    color: var(--fg-bright);
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .presets {
    display: flex;
    gap: 2px;
    padding-right: var(--space-2);
    border-right: 1px solid var(--border);
  }
  .views {
    display: flex;
    align-self: stretch;
  }
  .views button {
    border: 0;
    border-bottom: 2px solid transparent;
    border-radius: 0;
    background: none;
    color: var(--fg-muted);
    padding: 0 calc(var(--space-2) * 1.5);
  }
  .views button {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    white-space: nowrap;
  }
  .views button:hover {
    color: var(--fg);
  }
  .views button.on :global(.pixel) {
    color: var(--claude);
  }
  .views button.on {
    border-bottom-color: var(--accent);
    color: var(--fg-bright);
    font-weight: 500;
  }
  .network {
    flex: 1;
    min-height: 0;
  }
  .hidden {
    display: none;
  }
  .main {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .main > :global(*) {
    min-width: 0;
  }
  .main > .pad {
    flex: 1;
  }
  .side {
    display: flex;
    flex-direction: column;
    flex: none;
    min-height: 0;
    background: var(--terminal-bg);
  }
  .side.full {
    flex: 1;
  }
  .side.hidden {
    display: none;
  }
  .split {
    flex: none;
    width: 4px;
    cursor: col-resize;
    background: var(--border);
    transition: background-color var(--ease);
  }
  .split:hover {
    background: var(--accent);
  }
  .atabs {
    display: flex;
    align-items: stretch;
    flex: none;
    min-height: 34px;
    padding-right: var(--space-1);
    background: var(--chrome);
    border-bottom: 1px solid var(--border);
  }
  .atabs > .icon,
  .atabs > .plus {
    align-self: center;
  }
  .tstrip {
    display: flex;
    align-items: stretch;
    flex: 0 1 auto;
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .tstrip::-webkit-scrollbar {
    display: none;
  }
  .atabs > .tscroll {
    flex: none;
    width: 20px;
    padding: 0;
  }
  .atab {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 0 12px;
    border: 0;
    border-right: 1px solid var(--border);
    border-bottom: 2px solid transparent;
    border-radius: 0;
    background: none;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .atab:hover {
    background: var(--hover);
    color: var(--fg);
  }
  .atab.selected {
    background: var(--terminal-bg);
    border-bottom-color: var(--fg-muted);
    color: var(--fg-bright);
    font-weight: 500;
  }
  .atab.k-claude :global(svg),
  .atab.k-chat :global(svg) {
    color: color-mix(in srgb, var(--claude) 80%, var(--fg-muted));
  }
  .atab {
    position: relative;
  }
  .atab.compact {
    gap: 4px;
    padding: 0 8px;
  }
  .tlabel {
    max-width: 180px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .atab.unread .tlabel {
    color: var(--fg-bright);
  }
  /* The state of a session: only states that the daemon or the chat stream report. */
  .sdot {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .st-ready {
    background: color-mix(in srgb, var(--success) 80%, var(--fg-muted));
  }
  .st-working {
    background: var(--attention);
    animation: tabpulse 1.4s ease-in-out infinite;
  }
  .st-waiting {
    background: transparent;
    box-shadow: 0 0 0 2px var(--attention);
    width: 6px;
    height: 6px;
  }
  .st-failed {
    background: var(--error);
  }
  .st-ended {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--fg-muted);
  }
  .st-offline {
    background: var(--line-number);
  }
  @keyframes tabpulse {
    50% {
      opacity: 0.35;
    }
  }
  /* New output in a session that does not show. */
  .udot {
    position: absolute;
    top: 6px;
    right: 4px;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--fg-bright);
  }
  .atab.k-claude.selected,
  .atab.k-chat.selected {
    border-bottom-color: var(--claude);
  }
  /* The /color of the Claude session in the tab. */
  .atab.tinted {
    border-bottom-color: color-mix(in srgb, var(--tab-color) 55%, transparent);
  }
  .atab.tinted :global(svg) {
    color: var(--tab-color);
  }
  .atab.tinted.selected {
    border-bottom-color: var(--tab-color);
  }
  .rename {
    align-self: center;
    width: 140px;
    margin: 0 var(--space-1);
  }
  .plus {
    position: relative;
  }
  .menu {
    position: fixed;
    z-index: 20;
    display: flex;
    flex-direction: column;
    min-width: 180px;
    margin-top: 4px;
    padding: var(--space-1);
    background: var(--chrome);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 6px 18px rgb(0 0 0 / 40%);
  }
  .menu button {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    border: 0;
    background: none;
    text-align: left;
    height: 28px;
  }
  .menu button:hover {
    background: var(--hover);
  }
  .mhead {
    padding: var(--space-1) var(--space-2) 0;
    border-top: 1px solid var(--border);
    color: var(--fg-muted);
    font-size: 0.85em;
  }
  .plusbtn {
    user-select: none;
    -webkit-touch-callout: none;
  }
  .menu [role="menuitemcheckbox"],
  .menu .sep {
    border-top: 1px solid var(--border);
    border-radius: 0;
  }
  .check {
    width: 14px;
    text-align: center;
    color: var(--claude);
  }
  .panes {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }
  .slot {
    flex: 1;
    min-width: 0;
    min-height: 0;
  }
  .panes.two .slot[style*="order: 1"] {
    border-left: 1px solid var(--border);
  }
  .slot.focused {
    box-shadow: inset 0 2px var(--fg-muted);
  }
  .status {
    grid-area: status;
    display: flex;
    align-items: center;
    gap: calc(var(--space-2) * 1.5);
    height: 26px;
    padding: 0 var(--space-1) 0 var(--space-2);
    background: var(--chrome);
    border-top: 1px solid var(--border);
    font-size: 12px;
  }
  .status > span + span:not(.spacer)::before {
    content: "";
    display: inline-block;
    width: 1px;
    height: 10px;
    margin-right: calc(var(--space-2) * 1.5);
    background: var(--border);
    vertical-align: middle;
  }
  .status .icon {
    min-width: 22px;
    min-height: 22px;
  }
  .brandname {
    color: var(--accent);
    font-weight: 500;
  }
  .spacer {
    flex: 1;
  }
  .pad {
    padding: var(--space-2);
  }
  .muted {
    color: var(--fg-muted);
  }
  .ok {
    color: var(--success);
  }
  .warn {
    color: var(--attention);
  }
  .error {
    color: var(--error);
  }
  /* The pixel icons of the repo actions (jad pixel icons): muted at rest,
     the color of the effect on hover and focus, as the running state is
     a text label of its own. */
  .icon.px[data-action="start"]:is(:hover, :focus-visible):not(:disabled) {
    color: var(--success);
  }
  .icon.px[data-action="stop"]:is(:hover, :focus-visible):not(:disabled),
  .icon.px[data-action="share"]:is(:hover, :focus-visible):not(:disabled) {
    color: var(--claude);
  }
  .icon.px[aria-busy="true"] {
    color: var(--attention);
    cursor: progress;
  }
  .setview {
    overflow-y: auto;
    padding: var(--space-2);
  }
  .setview .hostnote {
    padding: 0;
  }
  .sethead {
    margin: 0 0 4px;
    font-size: 14px;
    color: var(--fg-bright);
  }
</style>
