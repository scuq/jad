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
  } as const;

  export type PixelName = keyof typeof pixelPaths;
</script>

<script lang="ts">
  interface Props {
    name: PixelName;
    /** 16 or 32: other sizes blur the pixel grid. */
    size?: 16 | 32;
  }
  let { name, size = 16 }: Props = $props();
</script>

<svg class="pixel" width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" focusable="false">
  <path fill="currentColor" d={pixelPaths[name]} />
</svg>

<style>
  .pixel {
    display: inline-block;
    flex: 0 0 auto;
    vertical-align: middle;
    shape-rendering: crispEdges;
  }
</style>
