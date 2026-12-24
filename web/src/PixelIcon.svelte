<script lang="ts" module>
  /**
   * The pixel icons of jad: one path on a 16 x 16 grid each, in currentColor,
   * so the state of a button sets the color. They show sharp at 16 px and
   * 32 px. The paths are inline: the CSP of the page loads no SVG file.
   */
  export const pixelPaths = {
    skill: "M2 2h8v1h-8zM2 3h9v1h-9zM9 4h3v1h-3zM10 5h3v1h-3zM6 6h2v1h-2zM5 7h4v1h-4zM6 8h2v1h-2zM5 10h5v1h-5zM2 4h2v8h-2zM11 6h2v6h-2zM2 12h11v2h-11z",
    agent:
      "M7 1h2v2h-2zM4 3h8v1h-8zM3 4h10v1h-10zM2 5h12v1h-12zM2 6h3v2h-3zM7 6h2v2h-2zM11 6h3v2h-3zM2 8h12v1h-12zM3 9h3v1h-3zM10 9h3v1h-3zM4 10h8v1h-8zM5 11h2v1h-2zM9 11h2v1h-2zM4 12h3v1h-3zM9 12h3v1h-3z",
    mcp: "M4 1h2v3h-2zM8 1h2v3h-2zM2 4h10v2h-10zM2 6h2v2h-2zM10 6h2v2h-2zM5 7h4v1h-4zM3 8h8v1h-8zM5 9h4v1h-4zM6 10h2v1h-2zM6 11h5v1h-5zM9 12h2v2h-2z",
    share:
      "M11 1h3v1h-3zM10 2h5v1h-5zM10 3h2v1h-2zM13 3h2v1h-2zM8 4h7v1h-7zM7 5h2v1h-2zM11 5h3v1h-3zM2 6h3v1h-3zM6 6h2v1h-2zM1 7h6v1h-6zM1 8h2v1h-2zM4 8h2v1h-2zM1 9h6v1h-6zM2 10h3v1h-3zM6 10h2v1h-2zM11 10h3v1h-3zM7 11h2v1h-2zM10 11h5v1h-5zM8 12h4v1h-4zM13 12h2v1h-2zM10 13h5v1h-5zM11 14h3v1h-3z",
    start: "M4 2h2v2h3v2h3v1h1v2h-1v1h-3v2h-3v2H4z",
    stop: "M4 3h8v1h-8zM3 4h10v8h-10zM4 12h8v1h-8z",
    "agent-focus": "M1 1h4v1H2v3H1zM11 1h4v4h-1V2h-3zM1 11h1v3h3v1H1zM14 11h1v4h-4v-1h3zM7 3h2v2h-2zM5 5h6v1h-6zM4 6h8v1h-8zM4 7h1v2h-1zM7 7h2v2h-2zM11 7h1v2h-1zM4 9h8v1h-8zM5 10h6v1h-6z",
    subagent: "M1 2h2v7h3v2H1zM9 3h2v2h-2zM7 5h6v1h-6zM6 6h8v1h-8zM6 7h1v2h-1zM9 7h2v2h-2zM13 7h1v2h-1zM6 9h8v2h-8zM7 11h6v1h-6zM8 12h2v2h-2zM11 12h2v2h-2z",
    "chat-stop": "M4 3h8v1h-8zM3 4h10v8h-10zM4 12h8v1h-8z",
    plugin: "M7 1h2v1h-2zM6 2h4v2H6zM3 4h10v3H3zM5 7h9v1H5zM6 8h9v2H6zM5 10h9v1H5zM3 11h10v1H3zM3 12h3v2H3zM9 12h4v2H9z",
    host: "M2 1h12v1H2zM1 2h14v1H1zM1 3h2v7H1zM13 3h2v7h-2zM1 10h14v1H1zM2 11h12v1H2zM7 12h2v2H7zM5 14h6v1H5zM4 4h1v1H4zM5 5h1v1H5zM6 6h1v1H6zM5 7h1v1H5zM4 8h1v1H4zM8 8h4v1H8z",
    workspace: "M1 2h14v2H1zM1 4h1v9H1zM14 4h1v9h-1zM1 13h14v1H1zM6 4h1v9H6zM3 6h2v1H3zM3 8h2v1H3zM9 6h4v2H9zM9 10h4v1H9z",
    terminals: "M1 3h14v1H1zM1 4h1v8H1zM14 4h1v8h-1zM1 12h14v1H1zM4 5h1v1H4zM5 6h1v1H5zM6 7h1v1H6zM5 8h1v1H5zM4 9h1v1H4zM8 9h4v1H8z",
    editor: "M2 7h2v2H2zM4 5h2v2H4zM4 9h2v2H4zM10 5h2v2h-2zM12 7h2v2h-2zM10 9h2v2h-2zM8 3h2v3H8zM7 6h2v4H7zM6 10h2v3H6z",
    network: "M5 1h6v1H5zM5 2h1v2H5zM10 2h1v2h-1zM5 4h6v1H5zM7 5h2v3H7zM3 8h10v1H3zM3 9h1v2H3zM12 9h1v2h-1zM1 11h6v1H1zM1 12h1v2H1zM6 12h1v2H6zM1 14h6v1H1zM9 11h6v1H9zM9 12h1v2H9zM14 12h1v2h-1zM9 14h6v1H9z",
    secrets: "M5 1h6v1H5zM4 2h2v4H4zM10 2h2v4h-2zM2 6h12v2H2zM2 8h5v2H2zM9 8h5v2H9zM2 10h6v2H2zM9 10h5v2H9zM2 12h12v2H2z",
    folders: "M2 2h5v1H2zM1 3h7v1H1zM1 4h14v2H1zM1 6h2v6H1zM13 6h2v6h-2zM1 12h14v2H1z",
    settings: "M7 1h2v1h-2zM2 2h2v1h-2zM7 2h2v1h-2zM12 2h2v1h-2zM2 3h3v1h-3zM6 3h4v1h-4zM11 3h3v1h-3zM3 4h10v1h-10zM4 5h8v1h-8zM2 6h5v1h-5zM9 6h5v1h-5zM1 7h5v1h-5zM10 7h5v1h-5zM1 8h5v1h-5zM10 8h5v1h-5zM2 9h5v1h-5zM9 9h5v1h-5zM4 10h8v1h-8zM3 11h10v1h-10zM2 12h3v1h-3zM6 12h4v1h-4zM11 12h3v1h-3zM2 13h2v1h-2zM7 13h2v1h-2zM12 13h2v1h-2zM7 14h2v1h-2z",
    housekeeping: "M13 1h2v1h-2zM12 2h3v1h-3zM11 3h3v1h-3zM10 4h3v1h-3zM9 5h3v1h-3zM8 6h3v1h-3zM7 7h3v1h-3zM6 8h3v1h-3zM5 9h4v1h-4zM4 10h5v1h-5zM3 11h6v1h-6zM2 12h2v1h-2zM5 12h2v1h-2zM8 12h2v1h-2zM1 13h2v1h-2zM4 13h2v1h-2zM7 13h2v1h-2zM2 14h3v1h-3zM6 14h2v1h-2z",
    ports: "M1 2h14v2H1zM1 4h2v6H1zM13 4h2v6h-2zM1 10h5v2H1zM10 10h5v2h-5zM4 12h2v2H4zM10 12h2v2h-2zM4 14h8v1H4zM4 4h1v3H4zM6 4h1v3H6zM9 4h1v3H9zM11 4h1v3h-1z",
    search: "M4 1h5v1h-5zM2 2h9v1h-9zM2 3h2v1h-2zM9 3h2v1h-2zM1 4h2v1h-2zM10 4h2v1h-2zM1 5h2v1h-2zM10 5h2v1h-2zM1 6h2v1h-2zM10 6h2v1h-2zM2 7h2v1h-2zM9 7h2v1h-2zM2 8h9v1h-9zM4 9h6v1h-6zM9 10h3v1h-3zM10 11h3v1h-3zM11 12h3v1h-3zM12 13h2v1h-2z",
    refresh: "M5 1h6v1h-6zM3 2h10v1h-10zM2 3h3v1h-3zM11 3h3v1h-3zM1 4h3v1h-3zM12 4h3v1h-3zM1 5h2v1h-2zM10 5h5v1h-5zM1 6h2v1h-2zM11 6h3v1h-3zM12 7h1v1h-1zM3 8h1v1h-1zM2 9h3v1h-3zM13 9h2v1h-2zM1 10h5v1h-5zM13 10h2v1h-2zM1 11h3v1h-3zM12 11h3v1h-3zM2 12h3v1h-3zM11 12h3v1h-3zM3 13h10v1h-10zM5 14h6v1h-6z",
    "collapse-all": "M3 1h2v2h-2zM5 3h2v2h-2zM9 3h2v2h-2zM11 1h2v2h-2zM7 5h2v2h-2zM7 9h2v2h-2zM5 11h2v2h-2zM9 11h2v2h-2zM3 13h2v2h-2zM11 13h2v2h-2z",
    "sidebar-toggle": "M1 2h14v1H1zM1 3h1v10H1zM14 3h1v10h-1zM1 13h14v1H1zM5 3h1v10h-1zM9 5h2v1h-2zM8 6h2v1h-2zM7 7h6v2h-6zM8 9h2v1h-2zM9 10h2v1h-2z",
    "panel-expand": "M9 1h6v1h-6zM9 2h6v1h-6zM12 3h3v1h-3zM11 4h4v1h-4zM10 5h2v1h-2zM13 5h2v1h-2zM9 6h2v1h-2zM13 6h2v1h-2zM8 7h2v1h-2zM6 8h2v1h-2zM1 9h2v1h-2zM5 9h2v1h-2zM1 10h2v1h-2zM4 10h2v1h-2zM1 11h4v1h-4zM1 12h3v1h-3zM1 13h6v1h-6zM1 14h6v1h-6z",
    "panel-restore": "M9 2h1v1h-1zM9 3h1v1h-1zM13 3h2v1h-2zM9 4h1v1h-1zM12 4h2v1h-2zM9 5h1v1h-1zM11 5h2v1h-2zM9 6h3v1h-3zM9 7h6v1h-6zM1 8h6v1h-6zM4 9h3v1h-3zM3 10h2v1h-2zM6 10h1v1h-1zM2 11h2v1h-2zM6 11h1v1h-1zM1 12h2v1h-2zM6 12h1v1h-1zM6 13h1v1h-1z",
    "layout-left": "M1 2h14v1H1zM1 3h1v10H1zM14 3h1v10h-1zM1 13h14v1H1zM3 4h7v8h-7zM11 4h2v8h-2z",
    "layout-balanced": "M1 2h14v1H1zM1 3h1v10H1zM14 3h1v10h-1zM1 13h14v1H1zM3 4h4v8h-4zM9 4h4v8h-4z",
    "layout-right": "M1 2h14v1H1zM1 3h1v10H1zM14 3h1v10h-1zM1 13h14v1H1zM3 4h2v8h-2zM6 4h7v8h-7z",
    tool: "M10 1h2v1h-2zM9 2h3v1h-3zM13 2h2v1h-2zM8 3h3v1h-3zM13 3h2v1h-2zM8 4h3v1h-3zM12 4h3v1h-3zM8 5h6v1h-6zM7 6h6v1h-6zM6 7h3v1h-3zM5 8h3v1h-3zM4 9h3v1h-3zM3 10h3v1h-3zM2 11h3v1h-3zM1 12h3v1h-3zM1 13h2v1h-2z",
    command: "M2 3h2v2h-2zM4 5h2v2h-2zM6 7h2v2h-2zM4 9h2v2h-2zM2 11h2v2h-2zM9 11h5v2h-5z",
    attachment: "M7 1h4v1h-4zM6 2h2v1h-2zM10 2h2v1h-2zM6 3h1v1h-1zM11 3h1v1h-1zM4 4h1v1h-1zM6 4h1v1h-1zM11 4h1v1h-1zM4 5h1v1h-1zM6 5h1v1h-1zM8 5h2v1h-2zM11 5h1v1h-1zM4 6h1v1h-1zM6 6h1v1h-1zM8 6h1v1h-1zM11 6h1v1h-1zM4 7h1v1h-1zM6 7h1v1h-1zM8 7h1v1h-1zM11 7h1v1h-1zM4 8h1v1h-1zM6 8h1v1h-1zM8 8h1v1h-1zM11 8h1v1h-1zM4 9h1v1h-1zM6 9h1v1h-1zM8 9h1v1h-1zM11 9h1v1h-1zM4 10h1v1h-1zM6 10h1v1h-1zM8 10h1v1h-1zM11 10h1v1h-1zM4 11h1v1h-1zM6 11h3v1h-3zM11 11h1v1h-1zM4 12h1v1h-1zM11 12h1v1h-1zM4 13h2v1h-2zM10 13h2v1h-2zM5 14h6v1h-6z",
    effort: "M5 2h6v1h-6zM3 3h4v1h-4zM9 3h4v1h-4zM2 4h2v1h-2zM12 4h2v1h-2zM1 5h2v1h-2zM10 5h2v1h-2zM13 5h2v1h-2zM1 6h2v1h-2zM9 6h2v1h-2zM13 6h2v1h-2zM1 7h2v1h-2zM8 7h2v1h-2zM13 7h2v1h-2zM1 8h2v1h-2zM7 8h2v1h-2zM13 8h2v1h-2zM1 9h2v1h-2zM6 9h3v1h-3zM13 9h2v1h-2zM1 10h2v1h-2zM6 10h3v1h-3zM13 10h2v1h-2zM2 11h12v1h-12z",
    "cache-timer": "M5 1h6v1h-6zM3 2h10v1h-10zM2 3h2v1h-2zM12 3h2v1h-2zM1 4h2v1h-2zM7 4h2v1h-2zM13 4h2v1h-2zM1 5h2v1h-2zM7 5h2v1h-2zM13 5h2v1h-2zM1 6h2v1h-2zM7 6h2v1h-2zM13 6h2v1h-2zM1 7h2v1h-2zM7 7h5v1h-5zM13 7h2v1h-2zM1 8h2v1h-2zM7 8h5v1h-5zM13 8h2v1h-2zM1 9h2v1h-2zM13 9h2v1h-2zM1 10h2v1h-2zM13 10h2v1h-2zM2 11h2v1h-2zM12 11h2v1h-2zM3 12h10v1h-10zM5 13h6v1h-6z",
    send: "M7 2h2v2h-2zM5 4h6v2h-6zM3 6h4v2h-4zM9 6h4v2h-4zM7 6h2v8h-2z",
    logout: "M1 2h9v2h-9zM1 4h2v8h-2zM1 12h9v2h-9zM8 4h2v2h-2zM8 10h2v2h-2zM5 7h9v2h-9zM11 4h2v2h-2zM13 6h2v4h-2zM11 10h2v2h-2z",
    history: "M5 1h6v1h-6zM3 2h10v1h-10zM2 3h2v1h-2zM12 3h2v1h-2zM1 4h2v1h-2zM7 4h2v1h-2zM13 4h2v1h-2zM1 5h2v1h-2zM7 5h2v1h-2zM13 5h2v1h-2zM1 6h2v1h-2zM7 6h2v1h-2zM13 6h2v1h-2zM1 7h2v1h-2zM7 7h5v1h-5zM13 7h2v1h-2zM1 8h2v1h-2zM7 8h5v1h-5zM13 8h2v1h-2zM1 9h2v1h-2zM13 9h2v1h-2zM1 10h2v1h-2zM13 10h2v1h-2zM2 11h2v1h-2zM12 11h2v1h-2zM3 12h10v1h-10zM5 13h6v1h-6z",
    file: "M3 1h7v1H3zM3 2h1v12H3zM3 14h10v1H3zM12 5h1v9h-1zM10 2h1v1h-1zM11 3h1v1h-1zM12 4h1v1h-1zM9 2h1v3h3v1H9zM5 8h6v1H5zM5 10h6v1H5zM5 12h4v1H5z",
    "folder-open": "M2 2h5v1H2zM1 3h7v1H1zM1 4h12v1H1zM1 5h2v8H1zM11 5h2v2h-2zM4 7h11v2H4zM3 9h2v2H3zM13 9h2v1h-2zM12 10h2v1h-2zM2 11h2v1H2zM11 11h2v1h-2zM1 12h11v2H1z",
  } as const;

  export type PixelName = keyof typeof pixelPaths;
</script>

<script lang="ts">
  interface Props {
    name: PixelName;
    /** 16 or 32: other sizes blur the pixel grid. */
    size?: 16 | 32;
    /** Mirrors the icon, for the reverse direction of an arrow. */
    flip?: boolean;
  }
  let { name, size = 16, flip = false }: Props = $props();
</script>

<svg class="pixel" class:flip width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" focusable="false">
  <path fill="currentColor" d={pixelPaths[name]} />
</svg>

<style>
  .pixel {
    display: inline-block;
    flex: 0 0 auto;
    vertical-align: middle;
    shape-rendering: crispEdges;
  }
  .flip {
    transform: scaleX(-1);
  }
</style>
