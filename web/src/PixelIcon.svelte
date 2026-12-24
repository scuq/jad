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
