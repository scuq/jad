<script lang="ts">
  import { FitAddon } from "@xterm/addon-fit";
  import { WebglAddon } from "@xterm/addon-webgl";
  import { Terminal } from "@xterm/xterm";
  import "@xterm/xterm/css/xterm.css";
  import { onMount } from "svelte";
  import { binaryString, type TermSocket } from "./lib/term";

  interface Props {
    sock: TermSocket;
    repo: string;
    session: number;
    active: boolean;
    /** Takes the keyboard when the terminal shows. A split shows two terminals and focuses one. */
    focus?: boolean;
    /** Called on new output after the replay of the buffer, for the unread mark of the tab. */
    onactivity?: () => void;
  }
  let { sock, repo, session, active, focus = true, onactivity }: Props = $props();
  // The daemon replays its buffer after each reset: that is not new output.
  let resetAt = Date.now();

  let el: HTMLDivElement;
  let exited = $state<number | null>(null);
  let error = $state("");
  let term: Terminal | null = null;
  let fit: FitAddon | null = null;

  function token(name: string): string {
    return getComputedStyle(document.documentElement)
      .getPropertyValue(name)
      .trim();
  }

  // A hidden terminal has no size: fit only a visible one.
  function refit(): void {
    if (term && fit && el.offsetParent !== null) {
      fit.fit();
    }
  }

  onMount(() => {
    const t = new Terminal({
      fontFamily: token("--font-code"),
      fontSize: Number.parseInt(token("--font-size-code"), 10) || 14,
      scrollback: 10_000,
      cursorBlink: true,
      theme: {
        background: token("--terminal-bg"),
        foreground: token("--fg"),
        cursor: token("--attention"),
        cursorAccent: token("--terminal-bg"),
        selectionBackground: token("--selection-strong"),
        black: token("--ansi-black"),
        red: token("--ansi-red"),
        green: token("--ansi-green"),
        yellow: token("--ansi-yellow"),
        blue: token("--ansi-blue"),
        magenta: token("--ansi-magenta"),
        cyan: token("--ansi-cyan"),
        white: token("--ansi-white"),
        brightBlack: token("--ansi-bright-black"),
        brightRed: token("--ansi-bright-red"),
        brightGreen: token("--ansi-bright-green"),
        brightYellow: token("--ansi-bright-yellow"),
        brightBlue: token("--ansi-bright-blue"),
        brightMagenta: token("--ansi-bright-magenta"),
        brightCyan: token("--ansi-bright-cyan"),
        brightWhite: token("--ansi-bright-white"),
      },
    });
    const f = new FitAddon();
    t.loadAddon(f);
    t.open(el);
    try {
      const gl = new WebglAddon();
      gl.onContextLoss(() => gl.dispose());
      t.loadAddon(gl);
    } catch {
      // Without WebGL, xterm.js draws with the DOM.
    }
    term = t;
    fit = f;
    refit();

    const chan = sock.open(
      repo,
      session,
      {
        data: (b) => {
          t.write(b);
          if (!active && Date.now() - resetAt > 2000) {
            onactivity?.();
          }
        },
        reset: () => {
          resetAt = Date.now();
          t.reset();
          exited = null;
          error = "";
          t.options.disableStdin = false;
        },
        exit: (code) => {
          exited = code;
          t.options.disableStdin = true;
        },
        error: (text) => {
          // Keys typed in the moment before an exit reach a closed channel.
          if (exited === null) {
            error = text;
          }
        },
      },
      t.cols,
      t.rows,
    );
    const subs = [
      t.onData((d) => chan.input(d)),
      t.onBinary((d) => chan.input(binaryString(d))),
      t.onResize(({ cols, rows }) => chan.resize(cols, rows)),
    ];
    const ro = new ResizeObserver(() => refit());
    ro.observe(el);
    return () => {
      ro.disconnect();
      for (const s of subs) {
        s.dispose();
      }
      chan.close();
      t.dispose();
      term = null;
    };
  });

  $effect(() => {
    if (active) {
      const f = focus;
      requestAnimationFrame(() => {
        refit();
        if (f) {
          term?.focus();
        }
      });
    }
  });
</script>

<div class="pane" class:hidden={!active}>
  <div class="pad"><div class="screen" bind:this={el}></div></div>
  {#if exited !== null}
    <p class="banner">The process ended with exit code {exited}. The output stays until the container stops.</p>
  {/if}
  {#if error}
    <p class="banner error" role="alert">{error}</p>
  {/if}
</div>

<style>
  .pane {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--terminal-bg);
  }
  .hidden {
    display: none;
  }
  /* The padding is on a wrapper: the fit addon measures the element that holds the terminal. */
  .pad {
    flex: 1;
    min-height: 0;
    display: flex;
    padding: 10px 6px 6px 12px;
  }
  .screen {
    flex: 1;
    min-width: 0;
    min-height: 0;
  }
  .banner {
    margin: 0;
    padding: var(--space-1) var(--space-2);
    background: var(--chrome);
    border-top: 1px solid var(--border);
    color: var(--fg-muted);
  }
  .error {
    color: var(--error);
  }
</style>
